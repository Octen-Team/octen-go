//go:build go1.27

package octen

import "net/http"

// Go 1.27 no longer resends after a peer PROTOCOL_ERROR, so its safe HTTP/2 retries are left alone.
const replayGuardNeeded = false

func plaintextHTTP2(*http.Client) bool { return false }
