package octen

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
)

var errNoResend = errors.New("octen: not resending a request already sent over HTTP/2; it may have taken effect")

// guardReplay stops net/http from resending req once its headers went out over HTTP/2: Go 1.22–1.26
// resend after a peer PROTOCOL_ERROR (golang/go#47635). A request without a body gets an empty one,
// since net/http resends those without asking GetBody. HTTP/1.1 resends only unsent requests.
func guardReplay(req *http.Request, body []byte, plaintextH2 bool) *http.Request {
	var h2, wroteHeaders atomic.Bool
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = func() (io.ReadCloser, error) {
		if h2.Load() && wroteHeaders.Load() {
			return nil, errNoResend
		}
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			if c, ok := info.Conn.(interface{ ConnectionState() tls.ConnectionState }); ok {
				h2.Store(c.ConnectionState().NegotiatedProtocol == "h2")
			} else {
				h2.Store(plaintextH2)
			}
		},
		WroteHeaders: func() { wroteHeaders.Store(true) },
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
}
