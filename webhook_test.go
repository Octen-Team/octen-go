package octen

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Test data from the Monitor Webhooks docs ("Test Data"); the body has no trailing newline.
type webhookVector struct {
	Secret    string `json:"secret"`
	Timestamp string `json:"timestamp"`
	Signature string `json:"signature"`
	Body      string `json:"body"`
}

func loadWebhookVector(t *testing.T) webhookVector {
	t.Helper()
	b, err := os.ReadFile("testdata/webhook_vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var v webhookVector
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func vectorHeader(v webhookVector) http.Header {
	h := http.Header{}
	h.Set("X-Octen-Signature", v.Signature)
	h.Set("X-Octen-Timestamp", v.Timestamp)
	return h
}

func at(v webhookVector, offset time.Duration) WebhookOption {
	secs, _ := strconv.ParseInt(v.Timestamp, 10, 64)
	return WithWebhookNow(func() time.Time { return time.Unix(secs, 0).Add(offset) })
}

func wantRejected(t *testing.T, v webhookVector, err error, contains string) {
	t.Helper()
	if !errors.Is(err, ErrWebhookVerification) {
		t.Fatalf("err = %v, want ErrWebhookVerification", err)
	}
	if contains != "" && !strings.Contains(strings.ToLower(err.Error()), contains) {
		t.Fatalf("err = %q, want it to mention %q", err, contains)
	}
	// W8: the secret never appears in the error.
	if strings.Contains(err.Error(), v.Secret[len("octen_whsec_"):][:20]) {
		t.Fatalf("err leaks the secret: %q", err)
	}
}

func TestVerifyWebhook(t *testing.T) {
	v := loadWebhookVector(t)
	body := []byte(v.Body)

	t.Run("W1 docs vector passes", func(t *testing.T) {
		if err := VerifyWebhook(body, vectorHeader(v), v.Secret, at(v, 0)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("W2 changed body", func(t *testing.T) {
		changed := []byte(strings.Replace(v.Body, "849", "848", 1))
		wantRejected(t, v, VerifyWebhook(changed, vectorHeader(v), v.Secret, at(v, 0)), "signature")
	})
	t.Run("W3 timestamp too old or too new", func(t *testing.T) {
		for _, off := range []time.Duration{301 * time.Second, -301 * time.Second} {
			wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), v.Secret, at(v, off)), "timestamp")
		}
	})
	t.Run("W3 tolerance is adjustable", func(t *testing.T) {
		if err := VerifyWebhook(body, vectorHeader(v), v.Secret, at(v, 301*time.Second), WithWebhookTolerance(600*time.Second)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("W4 signature without sha256=", func(t *testing.T) {
		h := vectorHeader(v)
		h.Set("X-Octen-Signature", strings.TrimPrefix(v.Signature, "sha256="))
		wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), "signature")
	})
	t.Run("W5 wrong secret prefix", func(t *testing.T) {
		wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), strings.Replace(v.Secret, "octen_whsec_", "whsec_", 1), at(v, 0)), "secret")
		// The bare key would verify if the prefix were not required.
		wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), strings.TrimPrefix(v.Secret, "octen_whsec_"), at(v, 0)), "secret")
	})
	t.Run("W6 malformed secret", func(t *testing.T) {
		for _, s := range []string{
			"octen_whsec_" + strings.Repeat("W", 52),
			"octen_whsec_" + strings.Repeat("0", 51),
			"octen_whsec_" + strings.ToLower(v.Secret[len("octen_whsec_"):]),
		} {
			wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), s, at(v, 0)), "secret")
		}
	})
	t.Run("W7 header names in any case", func(t *testing.T) {
		lower := http.Header{"x-octen-signature": {v.Signature}, "x-octen-timestamp": {v.Timestamp}}
		if err := VerifyWebhook(body, lower, v.Secret, at(v, 0)); err != nil {
			t.Fatalf("lower-case map keys: %v", err)
		}
	})
	t.Run("W7 missing headers", func(t *testing.T) {
		for _, name := range []string{"X-Octen-Signature", "X-Octen-Timestamp"} {
			h := vectorHeader(v)
			h.Del(name)
			wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), strings.ToLower(name))
		}
		wantRejected(t, v, VerifyWebhook(body, nil, v.Secret, at(v, 0)), "")
	})
	t.Run("bad timestamps", func(t *testing.T) {
		for _, ts := range []string{"soon", "١٧٩٤٨٧٣٦٠٠", strings.Repeat("9", 400), "-1794873600", " 1794873600"} {
			h := vectorHeader(v)
			h.Set("X-Octen-Timestamp", ts)
			wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), "timestamp")
		}
	})
	// A far-future timestamp must not overflow the age computation into a pass.
	t.Run("far-future timestamp with a valid signature", func(t *testing.T) {
		key, err := webhookKey(v.Secret)
		if err != nil {
			t.Fatal(err)
		}
		ts := "999999999999"
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(ts + "." + v.Body))
		h := vectorHeader(v)
		h.Set("X-Octen-Timestamp", ts)
		h.Set("X-Octen-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), "timestamp")
	})
	t.Run("non-ASCII signature", func(t *testing.T) {
		h := vectorHeader(v)
		h.Set("X-Octen-Signature", "sha256=é")
		wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), "signature")
	})
	t.Run("upper-case hex is not the documented form", func(t *testing.T) {
		h := vectorHeader(v)
		h.Set("X-Octen-Signature", "sha256="+strings.ToUpper(strings.TrimPrefix(v.Signature, "sha256=")))
		wantRejected(t, v, VerifyWebhook(body, h, v.Secret, at(v, 0)), "signature")
	})
	t.Run("negative tolerance", func(t *testing.T) {
		wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), v.Secret, at(v, 0), WithWebhookTolerance(-time.Second)), "tolerance")
	})
	t.Run("default clock rejects the 2026 vector as too old", func(t *testing.T) {
		wantRejected(t, v, VerifyWebhook(body, vectorHeader(v), v.Secret), "timestamp")
	})
}

// The payload type decodes the docs body.
func TestMonitorWebhookPayloadDecodes(t *testing.T) {
	v := loadWebhookVector(t)
	var p MonitorWebhookPayload
	if err := json.Unmarshal([]byte(v.Body), &p); err != nil || p.MonitorID == "" || p.RunID == "" || len(p.Items) == 0 {
		t.Fatalf("payload = %+v, %v", p, err)
	}
}
