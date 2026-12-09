package octen

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// errSDKTimeout is the cause of an attempt context expired by the SDK timeout, telling it
// apart from the caller's deadline. Newer net/http returns the cause itself, so it still
// matches context.DeadlineExceeded like on older Go versions.
var errSDKTimeout error = sdkTimeout{}

type sdkTimeout struct{}

func (sdkTimeout) Error() string        { return "octen: sdk timeout" }
func (sdkTimeout) Timeout() bool        { return true }
func (sdkTimeout) Is(target error) bool { return target == context.DeadlineExceeded }

type transport struct {
	baseURL    string
	apiKey     string
	headers    http.Header
	client     *http.Client
	maxRetries int
	sleep      func(context.Context, time.Duration) error
	rnd        func() float64
}

// newTransport works on a copy of client so the caller's CheckRedirect stays untouched;
// its Timeout and Transport are kept as they are.
func newTransport(baseURL, apiKey string, headers http.Header, client *http.Client, maxRetries int) *transport {
	c := &http.Client{}
	if client != nil {
		copied := *client
		c = &copied
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &transport{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		headers:    headers,
		client:     c,
		maxRetries: maxRetries,
		sleep:      sleepCtx,
		rnd:        rand.Float64,
	}
}

// attemptResult is either a response (err == nil) or a classified error.
type attemptResult struct {
	status    int
	header    http.Header
	body      []byte
	err       error
	retryable bool
}

// postResponse sends body as JSON and returns the response of a successful envelope.
func (t *transport) postResponse(ctx context.Context, path string, body []byte, timeout time.Duration, extra http.Header) (*attemptResult, error) {
	return t.send(ctx, http.MethodPost, path, nil, body, false, timeout, extra)
}

// send makes the request, with no body when body is nil. A nonIdempotent request may already
// have taken effect after any status or a lost response, so it is retried only on 429 and on
// network errors before sending.
func (t *transport) send(ctx context.Context, method, path string, query url.Values, body []byte, nonIdempotent bool, timeout time.Duration, extra http.Header) (*attemptResult, error) {
	target := t.baseURL + "/" + strings.TrimLeft(path, "/")
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	header := t.buildHeaders(extra, body != nil)
	if nonIdempotent {
		// net/http replays a request with either header on a broken reused connection, outside these rules.
		for _, h := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
			if _, ok := header[h]; ok {
				return nil, &ValidationError{Field: h, Message: h + " can't be sent on this call: the API has no idempotency keys and net/http could resend the request."}
			}
		}
	}

	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("octen: %w", err)
		}
		res := t.attempt(ctx, method, target, header, body, nonIdempotent, timeout)

		var lastErr error
		retryable := res.retryable
		status := 0
		if res.err != nil {
			lastErr = res.err
		} else {
			apiErr, _ := judgeResponse(res.status, res.header, res.body)
			if apiErr == nil {
				return &res, nil
			}
			if res.status >= 300 && res.status < 400 {
				return nil, redirectError(apiErr, res.header)
			}
			lastErr = apiErr
			status = res.status
			retryable = isRetryableStatus(res.status) && (!nonIdempotent || res.status == 429)
		}
		if !retryable || attempt > t.maxRetries {
			return nil, lastErr
		}

		var retryAfter time.Duration
		hasRetryAfter := false
		if status != 0 {
			retryAfter, hasRetryAfter = parseRetryAfter(res.header.Get("Retry-After"), time.Now())
		}
		delay, giveUp := retryDelay(attempt, status, retryAfter, hasRetryAfter, t.rnd)
		if giveUp {
			return nil, lastErr
		}
		if err := t.wait(ctx, delay); err != nil {
			return nil, err
		}
	}
}

// attempt runs one request; the SDK timeout stays armed until the body has been read.
func (t *transport) attempt(ctx context.Context, method, url string, header http.Header, body []byte, nonIdempotent bool, timeout time.Duration) attemptResult {
	attemptCtx, cancel := context.WithTimeoutCause(ctx, timeout, errSDKTimeout)
	defer cancel()

	// bytes.NewReader sets GetBody; guardReplay limits net/http's resends of a nonIdempotent request.
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(attemptCtx, method, url, reader)
	if err != nil {
		return attemptResult{err: &ConnectionError{Err: err}}
	}
	req.Header = header.Clone()
	if nonIdempotent {
		req = guardReplay(req, body)
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return classify(ctx, attemptCtx, timeout, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		// A response arrived, so the request was sent: never retry, whatever the read error looks like.
		res := classify(ctx, attemptCtx, timeout, err)
		res.retryable = false
		return res
	}
	return attemptResult{status: resp.StatusCode, header: resp.Header, body: data}
}

// classify checks the caller's context first: a dial error caused by its cancellation
// would otherwise look like a retryable pre-send failure.
func classify(ctx, attemptCtx context.Context, timeout time.Duration, err error) attemptResult {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return attemptResult{err: fmt.Errorf("octen: %w", ctxErr)}
	}
	if context.Cause(attemptCtx) == errSDKTimeout {
		return attemptResult{err: &TimeoutError{Timeout: timeout, Err: err}}
	}
	return attemptResult{err: &ConnectionError{Err: err}, retryable: isPreSendNetworkError(err)}
}

func (t *transport) buildHeaders(extra http.Header, hasBody bool) http.Header {
	h := http.Header{}
	if hasBody {
		h.Set("Content-Type", "application/json")
	}
	h.Set("Accept", "application/json")
	h.Set("User-Agent", "octen-go-sdk/"+Version)
	for _, src := range []http.Header{t.headers, extra} {
		for k, vs := range src {
			h[http.CanonicalHeaderKey(k)] = append([]string(nil), vs...)
		}
	}
	// Written last so no default or per-call header can replace the key.
	h.Set("X-Api-Key", t.apiKey)
	return h
}

// wait sleeps for the backoff and reports the caller's cancellation if it happened meanwhile.
func (t *transport) wait(ctx context.Context, d time.Duration) error {
	err := t.sleep(ctx, d)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("octen: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("octen: %w", err)
	}
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// redirectError keeps the response details but explains why the redirect was not followed.
func redirectError(e *APIError, h http.Header) *APIError {
	msg := "HTTP " + strconv.Itoa(e.StatusCode) + " redirect"
	if loc := h.Get("Location"); loc != "" {
		msg += " to " + loc
	}
	e.Message = msg + "; redirects are not followed, check baseURL"
	return e
}

var errNoResend = errors.New("octen: not resending a request already sent over HTTP/2; it may have taken effect")

// guardReplay stops net/http from resending req over HTTP/2 once its body was read: Go 1.22–1.26
// resend after a peer PROTOCOL_ERROR (golang/go#47635). A request without a body gets an empty one,
// since net/http resends those without asking GetBody. HTTP/1.1 resends only unsent requests.
func guardReplay(req *http.Request, body []byte) *http.Request {
	var h2, read atomic.Bool
	newBody := func() io.ReadCloser { return &readFlagBody{r: bytes.NewReader(body), read: &read} }
	req.Body = newBody()
	req.GetBody = func() (io.ReadCloser, error) {
		if h2.Load() && read.Load() {
			return nil, errNoResend
		}
		return newBody(), nil
	}
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		if c, ok := info.Conn.(interface{ ConnectionState() tls.ConnectionState }); ok {
			h2.Store(c.ConnectionState().NegotiatedProtocol == "h2")
		}
	}}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
}

// readFlagBody records that net/http started reading the request body.
type readFlagBody struct {
	r    io.Reader
	read *atomic.Bool
}

func (b *readFlagBody) Read(p []byte) (int, error) {
	b.read.Store(true)
	return b.r.Read(p)
}

func (b *readFlagBody) Close() error { return nil }
