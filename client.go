package octen

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultBaseURL    = "https://api.octen.ai"
	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 3
	apiKeyEnv         = "OCTEN_API_KEY"
)

// Client is the entry point of the SDK. It is safe for concurrent use; create it with
// NewClient, because the zero value is not usable.
type Client struct {
	// Search serves the web, Web Search Premier, broad, news, business and Pulse search endpoints.
	Search *SearchService
	// PlaceSearch serves the place search endpoint.
	PlaceSearch *PlaceSearchService
	// ImageSearch serves the image search endpoint.
	ImageSearch *ImageSearchService
	// VideoSearch serves the video search endpoint, an invite-only beta.
	VideoSearch *VideoSearchService
	// DesignSearch serves the design search endpoint.
	DesignSearch *DesignSearchService
	// Extract serves the Extract endpoint, which returns the content of 1 to 20 URLs per call.
	Extract *ExtractService
	// Embedding serves the text Embedding endpoint (1 to 1000 texts per call).
	Embedding *EmbeddingService
	// VLEmbedding serves the VL Embedding endpoint (1 to 20 text, image or video items per call).
	VLEmbedding *VLEmbeddingService
	// Monitors serves the Monitor API: monitors that watch a search topic or web pages on a schedule.
	Monitors *MonitorsService
	// SearchAgent serves the Search Agent API: research tasks that answer a question with cited sources.
	SearchAgent *SearchAgentService
}

// NewClient builds a client from the options. Invalid configuration, or a missing API key,
// is reported as a *ValidationError; the key falls back to the OCTEN_API_KEY environment variable.
func NewClient(opts ...Option) (*Client, error) {
	cfg := &clientConfig{
		baseURL:    defaultBaseURL,
		maxRetries: defaultMaxRetries,
		headers:    http.Header{},
	}
	for _, opt := range opts {
		if err := opt(cfg); err != nil {
			return nil, err
		}
	}
	key := strings.TrimSpace(cfg.apiKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv(apiKeyEnv))
	}
	if key == "" {
		return nil, &ValidationError{Field: "WithAPIKey", Message: "An API key is required: pass WithAPIKey or set the " + apiKeyEnv + " environment variable."}
	}
	if !isFieldValue(key) {
		return nil, &ValidationError{Field: "WithAPIKey", Message: "API key contains characters that are not valid in an HTTP header."}
	}
	c := &core{
		transport: newTransport(cfg.baseURL, key, cfg.headers, cfg.httpClient, cfg.maxRetries),
		timeout:   cfg.timeout,
	}
	return &Client{
		Search:       &SearchService{c: c},
		PlaceSearch:  &PlaceSearchService{c: c},
		ImageSearch:  &ImageSearchService{c: c},
		VideoSearch:  &VideoSearchService{c: c},
		DesignSearch: &DesignSearchService{c: c},
		Extract:      &ExtractService{c: c},
		Embedding:    &EmbeddingService{c: c},
		VLEmbedding:  &VLEmbeddingService{c: c},
		Monitors:     &MonitorsService{c: c},
		SearchAgent:  &SearchAgentService{c: c},
	}, nil
}

// core is what the services share: the transport and the client timeout, 0 when not set.
type core struct {
	transport *transport
	timeout   time.Duration
}

// call validates params, posts them to path and decodes the response into R.
func call[R any](ctx context.Context, c *core, path string, params any, def time.Duration, opts []RequestOption) (*R, []byte, error) {
	if err := validateParams(params); err != nil {
		return nil, nil, err
	}
	return do[R](ctx, c, http.MethodPost, path, nil, params, false, def, opts)
}

// do sends body as JSON (none when body is nil) and decodes the response into R. The attempt
// timeout is the per-request one, else an explicit client one, else def.
func do[R any](ctx context.Context, c *core, method, path string, query url.Values, body any, nonIdempotent bool, def time.Duration, opts []RequestOption) (*R, []byte, error) {
	var rc requestConfig
	for _, opt := range opts {
		if err := opt(&rc); err != nil {
			return nil, nil, err
		}
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = encodeBody(body); err != nil {
			return nil, nil, err
		}
	}
	timeout := def
	switch {
	case rc.timeout > 0:
		timeout = rc.timeout
	case c.timeout > 0:
		timeout = c.timeout
	}

	res, err := c.transport.send(ctx, method, path, query, payload, nonIdempotent, timeout, rc.headers)
	if err != nil {
		return nil, nil, err
	}
	out := new(R)
	if err := json.Unmarshal(stripBOM(res.body), out); err != nil {
		return nil, nil, decodeError(res, err)
	}
	return out, res.body, nil
}

// encodeBody marshals without HTML escaping so the body reads like the params it came from.
func encodeBody(params any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(params); err != nil {
		return nil, &ValidationError{Field: "params", Message: "params cannot be encoded as JSON: " + err.Error()}
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// decodeError reports a 2xx body that was judged successful but does not fit the typed response.
func decodeError(res *attemptResult, cause error) *APIError {
	parsed, _ := decodeJSON(stripBOM(res.body))
	return &APIError{
		StatusCode: res.status,
		Code:       extractCode(parsed),
		Message:    maskSecrets("decode response: " + cause.Error()),
		RequestID:  extractRequestID(res.header, parsed),
		Body:       maskSecretBytes(res.body),
	}
}
