//go:build go1.24 && !go1.27

package octen

import "net/http"

const replayGuardNeeded = true

// plaintextHTTP2 reports whether c speaks HTTP/2 without TLS (h2c), which net/http does only when
// its Transport.Protocols enable unencrypted HTTP/2 and disable HTTP/1.
func plaintextHTTP2(c *http.Client) bool {
	tr, ok := c.Transport.(*http.Transport)
	return ok && tr.Protocols != nil && tr.Protocols.UnencryptedHTTP2() && !tr.Protocols.HTTP1()
}
