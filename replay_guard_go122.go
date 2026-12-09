//go:build !go1.24

package octen

import "net/http"

const replayGuardNeeded = true

// Before Go 1.24 net/http has no built-in HTTP/2 without TLS.
func plaintextHTTP2(*http.Client) bool { return false }
