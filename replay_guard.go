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
// resend after a peer PROTOCOL_ERROR (golang/go#47635). Only TLS can tell HTTP/1.1, which resends
// just unsent requests, from HTTP/2. A request without a body gets an empty one so GetBody is asked.
func guardReplay(req *http.Request, body []byte) *http.Request {
	var http1, wroteHeaders atomic.Bool
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = func() (io.ReadCloser, error) {
		if wroteHeaders.Load() && !http1.Load() {
			return nil, errNoResend
		}
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			c, ok := info.Conn.(interface{ ConnectionState() tls.ConnectionState })
			http1.Store(ok && c.ConnectionState().NegotiatedProtocol != "h2")
		},
		WroteHeaders: func() { wroteHeaders.Store(true) },
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
}
