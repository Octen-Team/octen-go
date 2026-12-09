//go:build go1.24

package octen

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestNonIdempotentRequestNotResentAfterH2CReset(t *testing.T) {
	url, requests := resetHTTP2Server(t, true)
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	c := newTestClient(t, url, WithHTTPClient(&http.Client{Transport: &http.Transport{Protocols: p}}))
	_, err := c.Monitors.Trigger(context.Background(), "mon_1")
	if n := requests.Load(); n != 1 {
		t.Fatalf("the server received %d requests, want 1 (err = %v)", n, err)
	}
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want a *ConnectionError", err)
	}
}
