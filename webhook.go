package octen

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	webhookSecretPrefix     = "octen_whsec_"
	webhookSecretLength     = 52 // base32hex characters for a 32-byte key
	defaultWebhookTolerance = 300 * time.Second
)

var webhookKeyEncoding = base32.HexEncoding.WithPadding(base32.NoPadding)

// WebhookOption adjusts VerifyWebhook.
type WebhookOption func(*webhookConfig)

type webhookConfig struct {
	tolerance time.Duration
	now       func() time.Time
}

// WithWebhookTolerance sets how far X-Octen-Timestamp may be from the current time (default 300 s).
func WithWebhookTolerance(d time.Duration) WebhookOption {
	return func(c *webhookConfig) { c.tolerance = d }
}

// WithWebhookNow sets the clock VerifyWebhook compares the timestamp with, for tests.
func WithWebhookNow(now func() time.Time) WebhookOption {
	return func(c *webhookConfig) { c.now = now }
}

// VerifyWebhook checks that a Monitor webhook delivery was signed with secret: X-Octen-Signature
// must be the HMAC-SHA256 of X-Octen-Timestamp, ".", and the raw body, and the timestamp must be
// within the tolerance. Pass the body exactly as received, before any JSON decoding. A failure
// matches ErrWebhookVerification and never includes the secret.
func VerifyWebhook(body []byte, header http.Header, secret string, opts ...WebhookOption) error {
	cfg := webhookConfig{tolerance: defaultWebhookTolerance, now: time.Now}
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.tolerance < 0 {
		return webhookFailure("the tolerance must not be negative")
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	key, err := webhookKey(secret)
	if err != nil {
		return err
	}
	signature := webhookHeader(header, "X-Octen-Signature")
	if signature == "" {
		return webhookFailure("missing X-Octen-Signature header")
	}
	timestamp := webhookHeader(header, "X-Octen-Timestamp")
	if timestamp == "" {
		return webhookFailure("missing X-Octen-Timestamp header")
	}
	if len(timestamp) > 12 || !isASCIIDigits(timestamp) {
		return webhookFailure("malformed X-Octen-Timestamp header")
	}
	secs, _ := strconv.ParseInt(timestamp, 10, 64)
	// Compare instants: Sub saturates for far-off timestamps and negating the minimum overflows.
	now, sent := cfg.now(), time.Unix(secs, 0)
	if sent.Before(now.Add(-cfg.tolerance)) || sent.After(now.Add(cfg.tolerance)) {
		return webhookFailure("X-Octen-Timestamp is outside the tolerance of " + cfg.tolerance.String())
	}
	hexSig, ok := strings.CutPrefix(signature, "sha256=")
	if !ok || len(hexSig) != sha256.Size*2 || strings.ToLower(hexSig) != hexSig {
		return webhookFailure(`malformed X-Octen-Signature header; expected "sha256=" and 64 lower-case hex digits`)
	}
	given, err := hex.DecodeString(hexSig)
	if err != nil {
		return webhookFailure(`malformed X-Octen-Signature header; expected "sha256=" and 64 lower-case hex digits`)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), given) {
		return webhookFailure("signature does not match")
	}
	return nil
}

// webhookKey decodes the base32hex part of the secret into the 32-byte HMAC key.
func webhookKey(secret string) ([]byte, error) {
	enc, ok := strings.CutPrefix(secret, webhookSecretPrefix)
	if !ok {
		return nil, webhookFailure(`the secret must start with "` + webhookSecretPrefix + `"`)
	}
	if len(enc) != webhookSecretLength || strings.ToUpper(enc) != enc {
		return nil, webhookFailure("the secret is not a valid Octen webhook secret")
	}
	key, err := webhookKeyEncoding.DecodeString(enc)
	if err != nil || len(key) != sha256.Size {
		return nil, webhookFailure("the secret is not a valid Octen webhook secret")
	}
	return key, nil
}

// webhookHeader also finds names that were not canonicalised, such as a map literal with lower-case keys.
func webhookHeader(h http.Header, name string) string {
	if v := h.Get(name); v != "" {
		return v
	}
	for k, vs := range h {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

func webhookFailure(reason string) error {
	return fmt.Errorf("%w: %s", ErrWebhookVerification, reason)
}
