package octen

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func selfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// resetHTTP2Server speaks just enough HTTP/2 (over TLS, or h2c when plaintext) to read whole requests.
// It resets the first one's stream with PROTOCOL_ERROR (or code) and answers later ones, counting them all.
func resetHTTP2Server(t *testing.T, plaintext bool) (url string, requests *atomic.Int32) {
	return resetHTTP2ServerWith(t, plaintext, 0x1)
}

func resetHTTP2ServerWith(t *testing.T, plaintext bool, code byte) (url string, requests *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	scheme := "http://"
	if !plaintext {
		ln, scheme = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{selfSignedCert(t)}, NextProtos: []string{"h2"}}), "https://"
	}
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	closed := false
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		closed = true
		for _, c := range conns {
			c.Close()
		}
	})
	requests = new(atomic.Int32)
	frame := func(typ, flags byte, stream uint32, payload []byte) []byte {
		h := []byte{byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload)), typ, flags, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(h[5:], stream)
		return append(h, payload...)
	}
	serve := func(c net.Conn) {
		defer c.Close()
		if _, err := io.ReadFull(c, make([]byte, len("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"))); err != nil {
			return
		}
		_, _ = c.Write(frame(0x4, 0, 0, nil)) // SETTINGS
		head := make([]byte, 9)
		for {
			if _, err := io.ReadFull(c, head); err != nil {
				return
			}
			payload := make([]byte, int(head[0])<<16|int(head[1])<<8|int(head[2]))
			if _, err := io.ReadFull(c, payload); err != nil {
				return
			}
			typ, flags, stream := head[3], head[4], binary.BigEndian.Uint32(head[5:])&0x7fffffff
			switch {
			case typ == 0x4 && flags&0x1 == 0: // SETTINGS, not an ACK
				_, _ = c.Write(frame(0x4, 0x1, 0, nil))
			case (typ == 0x0 || typ == 0x1) && flags&0x1 != 0: // DATA or HEADERS with END_STREAM
				if requests.Add(1) == 1 {
					_, _ = c.Write(frame(0x3, 0, stream, []byte{0, 0, 0, code})) // RST_STREAM with the given error code
					continue
				}
				// HPACK: indexed ":status: 200", then content-type (static index 31) without indexing.
				block := append([]byte{0x88, 0x0f, 0x10, 0x10}, "application/json"...)
				_, _ = c.Write(frame(0x1, 0x4, stream, block)) // HEADERS, END_HEADERS
				_, _ = c.Write(frame(0x0, 0x1, stream, []byte(`{"task_id":"agent-2","object":"search_agent.task","status":"queued"}`)))
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			if closed {
				c.Close()
			} else {
				conns = append(conns, c)
			}
			mu.Unlock()
			go serve(c)
		}
	}()
	return scheme + ln.Addr().String(), requests
}

func http2TestClient() *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true}}
}

// guardedFailure reports whether err came from the replay guard, or, where the guard is compiled
// out because net/http no longer resends, from net/http itself.
func guardedFailure(err error) bool {
	return !replayGuardNeeded || errors.Is(err, errNoResend)
}

// Go 1.22 to 1.26 resend a request whose stream the server reset with PROTOCOL_ERROR, even after
// the whole request was sent (golang/go#47635); go1.27 does not, so only the older CI job fails without the guard.
func TestNonIdempotentRequestNotResentAfterHTTP2Reset(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(c *Client) error{
		"SearchAgent.Create": func(c *Client) error {
			_, err := c.SearchAgent.Create(ctx, SearchAgentCreateParams{Messages: agentQuestion()})
			return err
		},
		"Monitors.Create": func(c *Client) error {
			_, err := c.Monitors.Create(ctx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q"}})
			return err
		},
		"Monitors.Update": func(c *Client) error {
			_, err := c.Monitors.Update(ctx, "mon_1", MonitorUpdateParams{Status: String("paused")})
			return err
		},
		"Monitors.Delete": func(c *Client) error {
			_, err := c.Monitors.Delete(ctx, "mon_1")
			return err
		},
		"Monitors.Trigger": func(c *Client) error {
			_, err := c.Monitors.Trigger(ctx, "mon_1")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			url, requests := resetHTTP2Server(t, false)
			err := call(newTestClient(t, url, WithHTTPClient(http2TestClient()))) // default retries: the SDK must not resend either
			if n := requests.Load(); n != 1 {
				t.Fatalf("the server received %d requests, want 1 (err = %v)", n, err)
			}
			var ce *ConnectionError
			if !errors.As(err, &ce) || !guardedFailure(err) {
				t.Fatalf("err = %v, want a *ConnectionError from the replay guard", err)
			}
		})
	}
}

// The guard can't see why a stream was reset, so on guarded versions a stream the server refused
// after the headers were sent fails too, though resending it would have been safe.
func TestRefusedStreamAfterHeadersIsNotResent(t *testing.T) {
	url, requests := resetHTTP2ServerWith(t, false, 0x7) // REFUSED_STREAM
	c := newTestClient(t, url, WithHTTPClient(http2TestClient()))
	_, err := c.SearchAgent.Create(context.Background(), SearchAgentCreateParams{Messages: agentQuestion()})
	n := requests.Load()
	if !replayGuardNeeded {
		if n != 2 || err != nil {
			t.Fatalf("net/http resends a refused stream: got %d requests, err = %v", n, err)
		}
		return
	}
	var ce *ConnectionError
	if n != 1 || !errors.As(err, &ce) || !guardedFailure(err) {
		t.Fatalf("got %d requests, err = %v; want 1 and a *ConnectionError from the replay guard", n, err)
	}
}

// The guard must not change what reaches the server: the whole body, or none for Delete and Trigger.
func TestNonIdempotentRequestReachesServerIntact(t *testing.T) {
	ctx := context.Background()
	calls := []struct {
		name, method, body string
		call               func(c *Client) error
	}{
		{"SearchAgent.Create", http.MethodPost, `"Who won the 2025 Nobel Prize in Physics?"`, func(c *Client) error {
			_, err := c.SearchAgent.Create(ctx, SearchAgentCreateParams{Messages: agentQuestion()})
			return err
		}},
		{"Monitors.Delete", http.MethodDelete, "", func(c *Client) error {
			_, err := c.Monitors.Delete(ctx, "mon_1")
			return err
		}},
		{"Monitors.Trigger", http.MethodPost, "", func(c *Client) error {
			_, err := c.Monitors.Trigger(ctx, "mon_1")
			return err
		}},
	}
	for _, h2 := range []bool{false, true} {
		for _, tc := range calls {
			t.Run(fmt.Sprintf("%s/http2=%v", tc.name, h2), func(t *testing.T) {
				type seen struct {
					proto           int
					method, framing string
					body            []byte
				}
				seenc := make(chan seen, 2)
				srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					b, _ := io.ReadAll(r.Body)
					seenc <- seen{r.ProtoMajor, r.Method, fmt.Sprint(r.Header.Values("Content-Length"), r.TransferEncoding), b}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"task_id":"agent-1","object":"search_agent.task","status":"queued"}}`))
				}))
				srv.EnableHTTP2 = h2
				srv.StartTLS()
				t.Cleanup(srv.Close)
				if err := tc.call(newTestClient(t, srv.URL, WithHTTPClient(srv.Client()), WithMaxRetries(0))); err != nil {
					t.Fatalf("call: %v", err)
				}
				if len(seenc) != 1 {
					t.Fatalf("the server received %d requests, want 1", len(seenc))
				}
				got := <-seenc
				wantProto := 1
				if h2 {
					wantProto = 2
				}
				if got.proto != wantProto || got.method != tc.method {
					t.Fatalf("HTTP/%d %s, want HTTP/%d %s", got.proto, got.method, wantProto, tc.method)
				}
				if tc.body == "" && len(got.body) != 0 || tc.body != "" && !bytes.Contains(got.body, []byte(tc.body)) {
					t.Fatalf("body %q, want %q", got.body, tc.body)
				}
				// Trigger's empty guarded body is sent chunked over HTTP/1.1 while the guard is needed.
				if tc.name == "Monitors.Trigger" && !h2 {
					want := "[0] []"
					if replayGuardNeeded {
						want = "[] [chunked]"
					}
					if got.framing != want {
						t.Fatalf("Content-Length and Transfer-Encoding %s, want %s", got.framing, want)
					}
				}
			})
		}
	}
}

type fakeTLSConn struct {
	net.Conn
	proto string
}

func (f fakeTLSConn) ConnectionState() tls.ConnectionState {
	return tls.ConnectionState{NegotiatedProtocol: f.proto}
}

// The guard lets a request be resent only before its headers went out or over TLS-negotiated
// HTTP/1.1, which resends a POST only when no byte reached the connection.
func TestReplayGuard(t *testing.T) {
	cases := []struct {
		name         string
		url, proto   string
		wroteHeaders bool
		allowed      bool
	}{
		{"HTTP/2 after the headers were sent", "https://h/", "h2", true, false},
		{"HTTP/2 before the headers were sent", "https://h/", "h2", false, true},
		{"HTTP/1.1 after the headers were sent", "https://h/", "http/1.1", true, true},
		{"TLS without ALPN after the headers were sent", "https://h/", "", true, true},
		{"no TLS after the headers were sent", "http://h/", "none", true, false},
		{"no TLS before the headers were sent", "http://h/", "none", false, true},
		{"TLS tunnel for an http URL after the headers were sent", "http://h/", "", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"a":1}`)
			req, err := http.NewRequest(http.MethodPost, tc.url, bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req = guardReplay(req, body)
			trace := httptrace.ContextClientTrace(req.Context())
			if trace == nil || trace.GotConn == nil || trace.WroteHeaders == nil {
				t.Fatal("no GotConn or WroteHeaders hook on the request")
			}
			var conn net.Conn = fakeTLSConn{proto: tc.proto}
			if tc.proto == "none" {
				conn = nil
			}
			trace.GotConn(httptrace.GotConnInfo{Conn: conn})
			if tc.wroteHeaders {
				trace.WroteHeaders()
			}
			if b, _ := io.ReadAll(req.Body); !bytes.Equal(b, body) {
				t.Fatalf("body = %s", b)
			}
			rc, err := req.GetBody()
			if (err == nil) != tc.allowed {
				t.Fatalf("GetBody err = %v, want allowed=%v", err, tc.allowed)
			}
			if err == nil {
				if b, _ := io.ReadAll(rc); !bytes.Equal(b, body) {
					t.Fatalf("replayed body = %s", b)
				}
			}
		})
	}
}
