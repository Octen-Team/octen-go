package octen

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

// Production samples recorded 2026-12-08 (testdata/search_agent): {"http_status": N, "body": {...}}.
type agentSample struct {
	HTTPStatus int             `json:"http_status"`
	Body       json.RawMessage `json:"body"`
}

func loadAgentSample(t *testing.T, name string) agentSample {
	t.Helper()
	b, err := os.ReadFile("testdata/search_agent/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var s agentSample
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

type agentSeen struct{ method, uri, body string }

// newAgentStub answers every request with the sample and records what was sent.
func newAgentStub(t *testing.T, name string) (*Client, func() []agentSeen) {
	t.Helper()
	s := loadAgentSample(t, name)
	var mu sync.Mutex
	var seen []agentSeen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, agentSeen{r.Method, r.URL.RequestURI(), string(b)})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.HTTPStatus)
		_, _ = w.Write(s.Body)
	}))
	t.Cleanup(srv.Close)
	return newTestClient(t, srv.URL, WithMaxRetries(0)), func() []agentSeen {
		mu.Lock()
		defer mu.Unlock()
		return append([]agentSeen(nil), seen...)
	}
}

var agentCtx = context.Background()

func agentQuestion() []SearchAgentMessage {
	return []SearchAgentMessage{{Role: "user", Content: "Who won the 2025 Nobel Prize in Physics?"}}
}

func TestSearchAgentCreateSendsOnlyMessagesByDefault(t *testing.T) {
	c, seen := newAgentStub(t, "submit")
	res, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion()})
	if err != nil {
		t.Fatal(err)
	}
	want := agentSeen{"POST", "/v1/agent", `{"messages":[{"role":"user","content":"Who won the 2025 Nobel Prize in Physics?"}]}`}
	if got := seen(); len(got) != 1 || got[0] != want {
		t.Fatalf("sent %+v, want %+v", got, want)
	}
	if res.TaskID != "agent-fc6032b5ab2fe15ba9416fec0647f732" || res.Tier != "low" || res.Status != "queued" || res.CreatedAt != 1796729385 {
		t.Fatalf("response = %+v", res)
	}
	if !strings.Contains(string(res.RawJSON()), `"task_id"`) {
		t.Fatalf("RawJSON = %s", res.RawJSON())
	}
}

func TestSearchAgentCreateSendsEveryFieldThatIsSet(t *testing.T) {
	c, seen := newAgentStub(t, "submit")
	_, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{
		Messages:       []SearchAgentMessage{{Role: "user", Content: []SearchAgentTextContentBlock{{Type: "text", Text: String("hi")}}}},
		Tier:           String("high"),
		ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: map[string]any{"type": "object"}},
		PreviousTaskID: String("agent-1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(seen()[0].body), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"messages":         []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "hi"}}}},
		"tier":             "high",
		"response_format":  map[string]any{"type": "json_schema", "schema": map[string]any{"type": "object"}},
		"previous_task_id": "agent-1",
	}
	if b1, b2 := mustJSON(t, got), mustJSON(t, want); b1 != b2 {
		t.Fatalf("body = %s, want %s", b1, b2)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSearchAgentCreateChecksWhatTheAPIReferenceStates(t *testing.T) {
	cases := []struct {
		name   string
		params SearchAgentCreateParams
		field  string
	}{
		{"no messages", SearchAgentCreateParams{}, "messages"},
		{"unknown role", SearchAgentCreateParams{Messages: []SearchAgentMessage{{Role: "tool", Content: "x"}}}, "messages[0].role"},
		{"no content", SearchAgentCreateParams{Messages: []SearchAgentMessage{{Role: "user"}}}, "messages[0].content"},
		{"content of another type", SearchAgentCreateParams{Messages: []SearchAgentMessage{{Role: "user", Content: 5}}}, "messages[0].content"},
		{"nil block slice", SearchAgentCreateParams{Messages: []SearchAgentMessage{{Role: "user", Content: []SearchAgentTextContentBlock(nil)}}}, "messages[0].content"},
		{"block that is not text", SearchAgentCreateParams{Messages: []SearchAgentMessage{{Role: "user", Content: []SearchAgentTextContentBlock{{Type: "image"}}}}}, "messages[0].content[0].type"},
		{"unknown tier", SearchAgentCreateParams{Messages: agentQuestion(), Tier: String("max")}, "tier"},
		{"json_schema without schema", SearchAgentCreateParams{Messages: agentQuestion(), ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema")}}, "response_format.schema"},
		{"json_schema with an array schema", SearchAgentCreateParams{Messages: agentQuestion(), ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: map[string]any{"type": "array"}}}, "response_format.schema"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, seen := newAgentStub(t, "submit")
			_, err := c.SearchAgent.Create(agentCtx, tc.params)
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Field != tc.field {
				t.Fatalf("err = %v, want ValidationError on %s", err, tc.field)
			}
			if n := len(seen()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
		})
	}
}

func TestSearchAgentGet(t *testing.T) {
	c, seen := newAgentStub(t, "get_running")
	res, err := c.SearchAgent.Get(agentCtx, "agent-fc6032b5ab2fe15ba9416fec0647f732")
	if err != nil {
		t.Fatal(err)
	}
	if got := seen(); len(got) != 1 || got[0] != (agentSeen{"GET", "/v1/agent/agent-fc6032b5ab2fe15ba9416fec0647f732", ""}) {
		t.Fatalf("sent %+v", got)
	}
	if res.Status != "queued" || res.Choices != nil || res.PreviousTaskID != nil || res.StopReason != "" {
		t.Fatalf("task = %+v", res)
	}
}

func TestSearchAgentGetEscapesTheID(t *testing.T) {
	c, seen := newAgentStub(t, "get_running")
	if _, err := c.SearchAgent.Get(agentCtx, "a/b c"); err != nil {
		t.Fatal(err)
	}
	if got := seen()[0].uri; got != "/v1/agent/a%2Fb%20c" {
		t.Fatalf("uri = %s", got)
	}
}

func TestSearchAgentGetRefusesUnusableIDs(t *testing.T) {
	for _, id := range []string{"", "  ", ".", ".."} {
		c, seen := newAgentStub(t, "get_running")
		var ve *ValidationError
		if _, err := c.SearchAgent.Get(agentCtx, id); !errors.As(err, &ve) || ve.Field != "taskID" {
			t.Fatalf("%q: err = %v", id, err)
		}
		if n := len(seen()); n != 0 {
			t.Fatalf("%q: %d requests sent", id, n)
		}
	}
}

func agentService(t *testing.T, h func(w http.ResponseWriter, r *http.Request, n int)) (*SearchAgentService, *fakeServer) {
	t.Helper()
	s := newFakeServer(t, h)
	tr, _ := testTransport(s.URL, nil)
	return &SearchAgentService{c: &core{transport: tr, timeout: 5 * time.Second}}, s
}

func TestSearchAgentCreateNotRetriedOn5xx(t *testing.T) {
	svc, s := agentService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		writeOK(w)
	})
	if _, err := svc.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion()}); !errors.Is(err, ErrServer) {
		t.Fatalf("err = %v, want ErrServer", err)
	}
	if got := s.hits.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestSearchAgentCreateTimeoutNotRetried(t *testing.T) {
	svc, s := agentService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		stallUntilGone(r, time.Second)
		writeOK(w)
	})
	svc.c.timeout = 200 * time.Millisecond
	var te *TimeoutError
	if _, err := svc.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion()}); !errors.As(err, &te) {
		t.Fatalf("err = %v, want *TimeoutError", err)
	}
	if got := s.hits.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestSearchAgentCreateRetriedOn429(t *testing.T) {
	svc, s := agentService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		writeOK(w)
	})
	if _, err := svc.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion()}); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := s.hits.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestSearchAgentGetRetriedOn5xx(t *testing.T) {
	svc, s := agentService(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		writeOK(w)
	})
	if _, err := svc.Get(agentCtx, "agent-1"); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := s.hits.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestSearchAgentSucceededTask(t *testing.T) {
	c, _ := newAgentStub(t, "get_succeeded")
	res, err := c.SearchAgent.Get(agentCtx, "agent-fc6032b5ab2fe15ba9416fec0647f732")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "succeeded" || res.StopReason != "schema_satisfied" || res.PreviousTaskID != nil {
		t.Fatalf("task = %+v", res)
	}
	if m := res.Meta; m == nil || *m != (SearchAgentMeta{Latency: 7682, BilledTier: "low", Cost: 0.05}) {
		t.Fatalf("meta = %+v", res.Meta)
	}
	msg := res.Choices[0].Message
	if !strings.HasPrefix(msg.Content, "**The 2025 Nobel Prize in Physics") {
		t.Fatalf("content = %q", msg.Content)
	}
	cite := msg.Annotations[0]
	want := SearchAgentURLCitation{URL: "https://www.nobelprize.org/prizes/physics/2025/press-release/", Title: "Press release: Nobel Prize in Physics 2025 - NobelPrize.org", StartIndex: 216, EndIndex: 220}
	if cite.Type != "url_citation" || cite.URLCitation == nil || *cite.URLCitation != want {
		t.Fatalf("citation = %+v", cite)
	}
}

func TestSearchAgentJSONAnswerIsTheRawString(t *testing.T) {
	c, _ := newAgentStub(t, "get_json")
	res, err := c.SearchAgent.Get(agentCtx, "agent-0304a34828693eb35d482277f3b814f3")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(loadAgentSample(t, "get_json").Body, &raw); err != nil {
		t.Fatal(err)
	}
	content := res.Choices[0].Message.Content
	if content != raw.Choices[0].Message.Content {
		t.Fatalf("content changed: %q", content)
	}
	var answer struct {
		Laureates []struct{ Name string } `json:"laureates"`
	}
	if err := json.Unmarshal([]byte(content), &answer); err != nil || answer.Laureates[0].Name != "John Clarke" {
		t.Fatalf("answer = %+v, %v", answer, err)
	}
}

func TestSearchAgentUnlistedValuesStillDecode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"request_id":"r","task_id":"agent-1","tier":"ultra","status":"paused","stop_reason":"new_reason","error":{"code":"AGENT_NEW"},"extra":1}`)
	}))
	t.Cleanup(srv.Close)
	res, err := newTestClient(t, srv.URL).SearchAgent.Get(agentCtx, "agent-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "paused" || res.Tier != "ultra" || res.StopReason != "new_reason" || res.Error.Code != "AGENT_NEW" {
		t.Fatalf("task = %+v", res)
	}
}

func TestSearchAgentUnknownTaskIs404(t *testing.T) {
	c, _ := newAgentStub(t, "get_404")
	_, err := c.SearchAgent.Get(agentCtx, "agent-00000000000000000000000000000000")
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != 404 || ae.Message != "Task not found or expired." {
		t.Fatalf("err = %#v", err)
	}
}

type schemaWord string

// The API reads the JSON that is sent, so any Go value that encodes to "object" passes.
func TestSearchAgentSchemaTypeIsCheckedAsJSON(t *testing.T) {
	for name, v := range map[string]any{
		"named string type":  schemaWord("object"),
		"json.RawMessage":    json.RawMessage(`"object"`),
		"escaped RawMessage": json.RawMessage(`"\u006fbject"`),
	} {
		t.Run(name, func(t *testing.T) {
			c, seen := newAgentStub(t, "submit")
			_, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion(),
				ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: map[string]any{"type": v}}})
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if s := seen(); len(s) != 1 || !strings.Contains(s[0].body, `"schema":{"type":`) {
				t.Fatalf("sent %+v", s)
			}
		})
	}
	c, seen := newAgentStub(t, "submit")
	_, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion(),
		ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: map[string]any{"type": schemaWord("array")}}})
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != "response_format.schema" || len(seen()) != 0 {
		t.Fatalf("err = %v, want ValidationError on response_format.schema and nothing sent", err)
	}
}

// A cycle must come back as a ValidationError; before, the finite-number walk recursed until the
// stack overflowed. The small stack limit keeps a regression to a fast crash instead of gigabytes.
func TestCyclicValueIsAValidationError(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 20))
	selfMap := map[string]any{"type": "object"}
	selfMap["properties"] = selfMap
	selfSlice := []any{nil}
	selfSlice[0] = selfSlice
	for name, schema := range map[string]map[string]any{
		"map":   selfMap,
		"slice": {"type": "object", "enum": selfSlice},
	} {
		t.Run(name, func(t *testing.T) {
			c, seen := newAgentStub(t, "submit")
			_, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion(),
				ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: schema}})
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.HasPrefix(ve.Field, "response_format.schema") || len(seen()) != 0 {
				t.Fatalf("err = %v, want a ValidationError under response_format.schema and nothing sent", err)
			}
		})
	}
}

// A value used twice is not a cycle: encoding/json sends it twice.
func TestSharedValueIsNotACycle(t *testing.T) {
	shared := map[string]any{"type": "string"}
	c, seen := newAgentStub(t, "submit")
	_, err := c.SearchAgent.Create(agentCtx, SearchAgentCreateParams{Messages: agentQuestion(),
		ResponseFormat: &SearchAgentResponseFormat{Type: String("json_schema"), Schema: map[string]any{
			"type": "object", "properties": map[string]any{"a": shared, "b": shared}}}})
	if err != nil || len(seen()) != 1 {
		t.Fatalf("err = %v, sent %d", err, len(seen()))
	}
}
