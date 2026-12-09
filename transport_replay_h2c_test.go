//go:build go1.24

package octen

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type wrappedTransport struct{ http.RoundTripper }

// Cleartext HTTP/2 behind a wrapping RoundTripper: the SDK can't see it is HTTP/2, so it must not resend.
func TestNonIdempotentRequestNotResentAfterH2CReset(t *testing.T) {
	url, requests := resetHTTP2Server(t, true)
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	client := &http.Client{Transport: wrappedTransport{&http.Transport{Protocols: p}}}
	_, err := newTestClient(t, url, WithHTTPClient(client)).Monitors.Trigger(context.Background(), "mon_1")
	if n := requests.Load(); n != 1 {
		t.Fatalf("the server received %d requests, want 1 (err = %v)", n, err)
	}
	var ce *ConnectionError
	if !errors.As(err, &ce) || !guardedFailure(err) {
		t.Fatalf("err = %v, want a *ConnectionError from the replay guard", err)
	}
}
