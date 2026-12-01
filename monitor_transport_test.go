package octen

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type monitorRawResponse map[string]any

func doRaw(c *core, method, path string, query url.Values, body any, nonIdempotent bool, timeout time.Duration) error {
	_, _, err := do[monitorRawResponse](context.Background(), c, method, path, query, body, nonIdempotent, timeout, nil)
	return err
}

type writeCall struct {
	name, method, path string
	body               any
}

var monitorWrites = []writeCall{
	{"create", http.MethodPost, "/monitors", map[string]any{"type": "topic"}},
	{"update", http.MethodPatch, "/monitors/mon_1", map[string]any{"status": "paused"}},
	{"delete", http.MethodDelete, "/monitors/mon_1", nil},
	{"trigger", http.MethodPost, "/monitors/mon_1/trigger", nil},
}

// R1: the API has no idempotency key, so a write that may have reached the server is never repeated.
func TestMonitorRetryWritesNotRetriedOn5xx(t *testing.T) {
	for _, w := range monitorWrites {
		w := w
		t.Run(w.name, func(t *testing.T) {
			s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
				if n == 1 {
					rw.WriteHeader(500)
					return
				}
				writeOK(rw)
			})
			tr, rec := testTransport(s.URL, nil)
			err := doRaw(&core{transport: tr}, w.method, w.path, nil, w.body, true, 5*time.Second)
			if !errors.Is(err, ErrServer) {
				t.Fatalf("err = %v, want ErrServer", err)
			}
			if got := s.hits.Load(); got != 1 || len(rec.got()) != 0 {
				t.Fatalf("requests = %d, sleeps = %d; want 1, 0", got, len(rec.got()))
			}
		})
	}
}

// R2
func TestMonitorRetryWriteNotRetriedOn408(t *testing.T) {
	s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			rw.WriteHeader(408)
			return
		}
		writeOK(rw)
	})
	tr, _ := testTransport(s.URL, nil)
	var apiErr *APIError
	if err := doRaw(&core{transport: tr}, http.MethodPost, "/monitors", nil, map[string]any{}, true, 5*time.Second); !errors.As(err, &apiErr) || apiErr.StatusCode != 408 {
		t.Fatalf("err = %v, want *APIError 408", err)
	}
	if got := s.hits.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

// R3
func TestMonitorRetryWriteRetriedOn429(t *testing.T) {
	s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			rw.Header().Set("Retry-After", "0")
			rw.WriteHeader(429)
			return
		}
		writeOK(rw)
	})
	tr, _ := testTransport(s.URL, nil)
	if err := doRaw(&core{transport: tr}, http.MethodPost, "/monitors", nil, map[string]any{}, true, 5*time.Second); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := s.hits.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

// R4: a refused dial means nothing was sent, so even a write is safe to retry.
func TestMonitorRetryWriteRetriedBeforeSend(t *testing.T) {
	s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) { writeOK(rw) })
	var dials atomic.Int32
	d := &net.Dialer{}
	rt := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if dials.Add(1) == 1 {
			return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
		}
		return d.DialContext(ctx, network, addr)
	}}
	defer rt.CloseIdleConnections()
	tr, _ := testTransport(s.URL, &http.Client{Transport: rt})
	if err := doRaw(&core{transport: tr}, http.MethodPost, "/monitors", nil, map[string]any{}, true, 5*time.Second); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := dials.Load(); got != 2 {
		t.Fatalf("dials = %d, want 2", got)
	}
	if got := s.hits.Load(); got != 1 {
		t.Fatalf("requests reaching the server = %d, want 1", got)
	}
}

// R5
func TestMonitorRetryWriteTimeoutNotRetried(t *testing.T) {
	s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
		stallUntilGone(r, time.Second)
		writeOK(rw)
	})
	tr, _ := testTransport(s.URL, nil)
	var te *TimeoutError
	if err := doRaw(&core{transport: tr}, http.MethodPost, "/monitors", nil, map[string]any{}, true, 200*time.Millisecond); !errors.As(err, &te) {
		t.Fatalf("err = %v, want *TimeoutError", err)
	}
	if got := s.hits.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

// R6: reads keep the usual rules.
func TestMonitorRetryReadRetriedOn5xx(t *testing.T) {
	s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			rw.WriteHeader(500)
			return
		}
		writeOK(rw)
	})
	tr, _ := testTransport(s.URL, nil)
	if err := doRaw(&core{transport: tr}, http.MethodGet, "/monitors/mon_1", nil, nil, false, 5*time.Second); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := s.hits.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestMonitorRequestShapes(t *testing.T) {
	type seen struct {
		method, uri, body, contentType string
		contentLength                  int64
	}
	cases := []struct {
		name, method, path string
		query              url.Values
		body               any
		want               seen
	}{
		{"get with query", http.MethodGet, "/monitors", url.Values{"limit": {"5"}, "status": {"active"}}, nil,
			seen{http.MethodGet, "/monitors?limit=5&status=active", "", "", 0}},
		{"delete", http.MethodDelete, "/monitors/mon_1", nil, nil, seen{http.MethodDelete, "/monitors/mon_1", "", "", 0}},
		{"post without body", http.MethodPost, "/monitors/mon_1/trigger", nil, nil,
			seen{http.MethodPost, "/monitors/mon_1/trigger", "", "", 0}},
		{"patch", http.MethodPatch, "/monitors/mon_1", nil, map[string]any{"name": "a<b"},
			seen{http.MethodPatch, "/monitors/mon_1", `{"name":"a<b"}`, "application/json", 14}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := make(chan seen, 1)
			s := newFakeServer(t, func(rw http.ResponseWriter, r *http.Request, n int) {
				got <- seen{r.Method, r.URL.RequestURI(), "", r.Header.Get("Content-Type"), r.ContentLength}
				writeOK(rw)
			})
			bodies := make(chan string, 1)
			tr, _ := testTransport(s.URL, &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				b := ""
				if r.Body != nil {
					raw, _ := io.ReadAll(r.Body)
					b = string(raw)
					r.Body = io.NopCloser(strings.NewReader(b))
				}
				bodies <- b
				return http.DefaultTransport.RoundTrip(r)
			})})
			if err := doRaw(&core{transport: tr}, tc.method, tc.path, tc.query, tc.body, false, 5*time.Second); err != nil {
				t.Fatalf("err = %v", err)
			}
			r := <-got
			r.body = <-bodies
			if r != tc.want {
				t.Fatalf("request = %+v, want %+v", r, tc.want)
			}
		})
	}
}
