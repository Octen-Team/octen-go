package octen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Responses are trimmed production samples (testdata/monitors/README.md).
func monitorFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/monitors/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type monitorSeen struct{ method, uri, body, contentType string }

type monitorStub struct {
	mu   sync.Mutex
	seen []monitorSeen
}

func (s *monitorStub) requests() []monitorSeen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]monitorSeen(nil), s.seen...)
}

func newMonitorStub(t *testing.T, status int, body string) (*Client, *monitorStub) {
	t.Helper()
	stub := &monitorStub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		stub.mu.Lock()
		stub.seen = append(stub.seen, monitorSeen{r.Method, r.URL.RequestURI(), string(b), r.Header.Get("Content-Type")})
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return newTestClient(t, srv.URL, WithMaxRetries(0)), stub
}

var monCtx = context.Background()

func TestMonitorRequests(t *testing.T) {
	cases := []struct {
		name, fixture string
		call          func(*Client) error
		want          monitorSeen
		check         func(t *testing.T, c *Client)
	}{
		{"M1 create", "create_topic", func(c *Client) error {
			_, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "solid-state battery"}, Name: String("n")})
			return err
		}, monitorSeen{"POST", "/monitors", `{"type":"topic","topic":{"query":"solid-state battery"},"name":"n"}`, "application/json"}, nil},
		// url.Values.Encode sorts the keys.
		{"M2 list", "list", func(c *Client) error {
			_, err := c.Monitors.List(monCtx, MonitorListParams{Status: String("active"), Limit: Int(5), Name: String("bat")})
			return err
		}, monitorSeen{"GET", "/monitors?limit=5&name=bat&status=active", "", ""}, nil},
		{"M3 get", "get", func(c *Client) error {
			_, err := c.Monitors.Get(monCtx, "mon_1")
			return err
		}, monitorSeen{"GET", "/monitors/mon_1", "", ""}, nil},
		{"M4 update", "update_pause", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("paused")})
			return err
		}, monitorSeen{"PATCH", "/monitors/mon_1", `{"status":"paused"}`, "application/json"}, nil},
		{"M5 delete", "delete", func(c *Client) error {
			r, err := c.Monitors.Delete(monCtx, "mon_1")
			if err == nil && (r.Data == nil || r.Data.MonitorID == "" || r.Data.Status != "deleted") {
				return fmt.Errorf("data = %+v", r.Data)
			}
			return err
		}, monitorSeen{"DELETE", "/monitors/mon_1", "", ""}, nil},
		{"M6 trigger", "trigger", func(c *Client) error {
			r, err := c.Monitors.Trigger(monCtx, "mon_1")
			if err == nil && (r.Data == nil || r.Data.RunID == "") {
				return fmt.Errorf("data = %+v", r.Data)
			}
			return err
		}, monitorSeen{"POST", "/monitors/mon_1/trigger", "", ""}, nil},
		{"M7 list runs", "list_runs", func(c *Client) error {
			_, err := c.Monitors.ListRuns(monCtx, "mon_1", MonitorListRunsParams{Status: String("completed"), OrderBy: String("time_asc"), OnlyChanged: Bool(true), OnlyNotified: Bool(false), Limit: Int(10), Cursor: String("c")})
			return err
		}, monitorSeen{"GET", "/monitors/mon_1/runs?cursor=c&limit=10&only_changed=true&only_notified=false&order_by=time_asc&status=completed", "", ""}, nil},
		{"M8 get run", "get_run", func(c *Client) error {
			_, err := c.Monitors.GetRun(monCtx, "mon_1", "run_9")
			return err
		}, monitorSeen{"GET", "/monitors/mon_1/runs/run_9", "", ""}, nil},
		{"M9 list events", "list_events", func(c *Client) error {
			_, err := c.Monitors.ListEvents(monCtx, "mon_1", MonitorListEventsParams{RunID: String("run_9"), Limit: Int(20)})
			return err
		}, monitorSeen{"GET", "/monitors/mon_1/events?limit=20&run_id=run_9", "", ""}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, tc.fixture))
			if err := tc.call(c); err != nil {
				t.Fatalf("call: %v", err)
			}
			got := stub.requests()
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("requests = %+v, want [%+v]", got, tc.want)
			}
		})
	}
}

func TestMonitorResponsesDecode(t *testing.T) {
	c, _ := newMonitorStub(t, 200, monitorFixture(t, "get_run"))
	run, err := c.Monitors.GetRun(monCtx, "mon_1", "run_9")
	if err != nil || run.Data == nil || run.Data.RunID == "" || run.RequestID == "" || len(run.RawJSON()) == 0 {
		t.Fatalf("GetRun = %+v, %v", run, err)
	}
	c, _ = newMonitorStub(t, 200, monitorFixture(t, "list"))
	list, err := c.Monitors.List(monCtx, MonitorListParams{})
	if err != nil || list.Data == nil || len(list.Data.Monitors) == 0 || list.Data.Monitors[0].MonitorID == "" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	c, _ = newMonitorStub(t, 200, monitorFixture(t, "create_page"))
	created, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{"https://example.com/"}}})
	if err != nil || created.Data == nil || created.Data.FirstRunID == "" || created.Data.Page == nil || len(created.Data.Page.URLs) != 1 {
		t.Fatalf("Create = %+v, %v", created, err)
	}
}

// Field names follow the public OpenAPI (2026-12-07): MonitorListItem.pause_reason,
// MonitorRunItem.rule.unknown, and MonitorFieldChange values that may be null.
func TestMonitorResponsesDecodeNewFields(t *testing.T) {
	var list MonitorListResponse
	if err := json.Unmarshal([]byte(`{"request_id":"r","data":{"monitors":[{"monitor_id":"m","status":"paused","pause_reason":"insufficient_balance"}]}}`), &list); err != nil {
		t.Fatal(err)
	}
	if got := list.Data.Monitors[0].PauseReason; got != "insufficient_balance" {
		t.Errorf("pause_reason = %q", got)
	}
	var run MonitorRunResponse
	body := `{"request_id":"r","data":{"items":[{"url":"u","rule":{"satisfied":false,"unknown":"missing_field"},
		"changed":{"price":{"previous":null,"current":12.5,"changed":true}}}]}}`
	if err := json.Unmarshal([]byte(body), &run); err != nil {
		t.Fatal(err)
	}
	item := run.Data.Items[0]
	ch := item.Changed["price"]
	if item.Rule == nil || item.Rule.Unknown != "missing_field" || string(ch.Previous) != "null" || string(ch.Current) != "12.5" {
		t.Errorf("run item: %+v", item)
	}
}

// M4b: changing only the URL returns the webhook without a secret.
func TestMonitorUpdateWithoutSecret(t *testing.T) {
	c, _ := newMonitorStub(t, 200, monitorFixture(t, "update_change_url"))
	r, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Webhook: Value(MonitorWebhookUpdate{URL: String("https://example.com/b")})})
	if err != nil {
		t.Fatal(err)
	}
	if r.Data == nil || r.Data.Webhook == nil || r.Data.Webhook.URL == "" || r.Data.Webhook.Secret != "" {
		t.Fatalf("webhook = %+v", r.Data.Webhook)
	}
}

// M10
func TestMonitorUnknownResponseFieldIgnored(t *testing.T) {
	body := strings.Replace(monitorFixture(t, "get"), `{"code":0,`, `{"code":0,"future_field":1,`, 1)
	if !strings.Contains(body, "future_field") {
		t.Fatal("fixture does not start as expected")
	}
	c, _ := newMonitorStub(t, 200, body)
	if r, err := c.Monitors.Get(monCtx, "mon_1"); err != nil || r.Data == nil {
		t.Fatalf("Get = %+v, %v", r, err)
	}
}

// T: only fields that were set are sent, and Null() sends null.
func TestMonitorUpdateTriState(t *testing.T) {
	cases := []struct {
		name   string
		params MonitorUpdateParams
		want   string
	}{
		{"T1 value", MonitorUpdateParams{Name: Value("x")}, `{"name":"x"}`},
		{"T1 name null regenerates", MonitorUpdateParams{Name: Null[string]()}, `{"name":null}`},
		{"T1 name empty regenerates", MonitorUpdateParams{Name: Value("")}, `{"name":""}`},
		{"type", MonitorUpdateParams{Type: String("topic")}, `{"type":"topic"}`},
		{"T2 condition null", MonitorUpdateParams{Condition: Null[string]()}, `{"condition":null}`},
		{"T2 condition value", MonitorUpdateParams{Condition: Value("c")}, `{"condition":"c"}`},
		{"T3 webhook null", MonitorUpdateParams{Webhook: Null[MonitorWebhookUpdate]()}, `{"webhook":null}`},
		{"T4 email null", MonitorUpdateParams{Email: Null[MonitorEmailParams]()}, `{"email":null}`},
		{"T5 metadata null", MonitorUpdateParams{Metadata: Null[map[string]string]()}, `{"metadata":null}`},
		{"T6 topic sub-field null", MonitorUpdateParams{Topic: &MonitorTopicUpdate{IncludeDomains: Null[[]string]()}}, `{"topic":{"include_domains":null}}`},
		{"T6 every topic sub-field null", MonitorUpdateParams{Topic: &MonitorTopicUpdate{
			IncludeDomains: Null[[]string](), ExcludeDomains: Null[[]string](), Highlight: Null[MonitorHighlightOptions](),
			FullContent: Null[FullContentOptions](), IncludeImages: Null[bool](), OutputSchema: Null[[]MonitorOutputSchemaField](),
		}}, `{"topic":{"include_domains":null,"exclude_domains":null,"highlight":null,"full_content":null,"include_images":null,"output_schema":null}}`},
		{"T6 topic values", MonitorUpdateParams{Topic: &MonitorTopicUpdate{Query: String("q"), IncludeImages: Value(false), IncludeDomains: Value([]string{})}},
			`{"topic":{"query":"q","include_domains":[],"include_images":false}}`},
		{"T7 rotate without url", MonitorUpdateParams{Webhook: Value(MonitorWebhookUpdate{RotateSecret: Bool(true)})}, `{"webhook":{"rotate_secret":true}}`},
		{"empty update", MonitorUpdateParams{}, `{}`},
		{"no HTML escaping", MonitorUpdateParams{Condition: Value("a<b & c>d")}, `{"condition":"a<b & c>d"}`},
		{"every top-level field", MonitorUpdateParams{
			Status: String("active"), Name: Value("n"), Type: String("page"), Condition: Value("c"),
			Page:     &MonitorPageUpdate{URLs: []string{"https://example.com/"}},
			Schedule: &MonitorSchedule{Interval: String("1d")},
			Webhook:  Value(MonitorWebhookUpdate{URL: String("https://example.com/h")}),
			Email:    Value(MonitorEmailParams{To: []string{"a@example.com"}}),
			Metadata: Value(map[string]string{"k": "v"}),
		}, `{"status":"active","name":"n","type":"page","condition":"c","page":{"urls":["https://example.com/"]},"schedule":{"interval":"1d"},"webhook":{"url":"https://example.com/h"},"email":{"to":["a@example.com"]},"metadata":{"k":"v"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, "update_pause"))
			if _, err := c.Monitors.Update(monCtx, "m", tc.params); err != nil {
				t.Fatal(err)
			}
			if got := stub.requests()[0].body; got != tc.want {
				t.Fatalf("body = %s\nwant   %s", got, tc.want)
			}
		})
	}
}

func TestNullable(t *testing.T) {
	var unset Nullable[string]
	if unset.IsSet() || unset.IsNull() {
		t.Fatal("zero value must be unset")
	}
	if n := Null[string](); !n.IsSet() || !n.IsNull() {
		t.Fatal("Null() must be set and null")
	}
	v := Value("x")
	if got, ok := v.Get(); !v.IsSet() || v.IsNull() || !ok || got != "x" {
		t.Fatalf("Value: %v %v", got, ok)
	}
	if b, err := json.Marshal(Null[int]()); err != nil || string(b) != "null" {
		t.Fatalf("Marshal(Null) = %s, %v", b, err)
	}
	if b, err := json.Marshal(Value(3)); err != nil || string(b) != "3" {
		t.Fatalf("Marshal(Value) = %s, %v", b, err)
	}
}

func monRepeat(s string, n int) string { return strings.Repeat(s, n) }

func TestMonitorLocalValidation(t *testing.T) {
	topic := &MonitorTopicOptions{Query: "q"}
	urls := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("https://a.com/%d", i)
		}
		return out
	}
	fields := func(n int) []MonitorOutputSchemaField {
		return make([]MonitorOutputSchemaField, n)
	}
	meta := func(n int) map[string]string {
		m := map[string]string{}
		for i := 0; i < n; i++ {
			m[fmt.Sprintf("k%d", i)] = "v"
		}
		return m
	}
	create := func(p MonitorCreateParams) func(*Client) error {
		return func(c *Client) error { _, err := c.Monitors.Create(monCtx, p); return err }
	}
	cases := []struct {
		name  string
		call  func(*Client) error
		field string
	}{
		{"V1 missing", create(MonitorCreateParams{Topic: topic}), "type"},
		{"V1 enum", create(MonitorCreateParams{Type: "feed", Topic: topic}), "type"},
		{"V2", create(MonitorCreateParams{Type: "topic"}), "topic"},
		{"V3", create(MonitorCreateParams{Type: "page"}), "page"},
		{"V4 blank", create(MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "  "}}), "topic.query"},
		{"V4 long", create(MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: monRepeat("é", 501)}}), "topic.query"},
		{"V5 empty", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{}}}), "page.urls"},
		{"V5 11", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: urls(11)}}), "page.urls"},
		{"V6 scheme", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{"ftp://a.com"}}}), "page.urls[0]"},
		{"V6 bytes", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{"https://a.com/" + monRepeat("é", 1100)}}}), "page.urls[0]"},
		{"V6 host", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{"https://"}}}), "page.urls[0]"},
		{"V6 control", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: []string{"https://exa\tmple.com/x"}}}), "page.urls[0]"},
		{"V7 items", create(MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q", OutputSchema: fields(21)}}), "topic.output_schema"},
		{"V7 name", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: urls(1), OutputSchema: []MonitorOutputSchemaField{{FieldName: monRepeat("f", 65), FieldType: "string"}}}}), "page.output_schema[0].field_name"},
		{"V7 type", create(MonitorCreateParams{Type: "page", Page: &MonitorPageOptions{URLs: urls(1), OutputSchema: []MonitorOutputSchemaField{{FieldName: "f", FieldType: "date"}}}}), "page.output_schema[0].field_type"},
		{"V8", create(MonitorCreateParams{Type: "topic", Topic: topic, Name: String(monRepeat("n", 257))}), "name"},
		{"V9", create(MonitorCreateParams{Type: "topic", Topic: topic, Condition: String(monRepeat("c", 1001))}), "condition"},
		{"V10 pairs", create(MonitorCreateParams{Type: "topic", Topic: topic, Metadata: meta(9)}), "metadata"},
		{"V10 key", create(MonitorCreateParams{Type: "topic", Topic: topic, Metadata: map[string]string{monRepeat("k", 17): "v"}}), "metadata"},
		{"V10 value", create(MonitorCreateParams{Type: "topic", Topic: topic, Metadata: map[string]string{"k": monRepeat("v", 513)}}), "metadata"},
		{"V11 empty", create(MonitorCreateParams{Type: "topic", Topic: topic, Email: &MonitorEmailParams{To: []string{}}}), "email.to"},
		{"V11 6", create(MonitorCreateParams{Type: "topic", Topic: topic, Email: &MonitorEmailParams{To: make([]string, 6)}}), "email.to"},
		{"V12", create(MonitorCreateParams{Type: "topic", Topic: topic, Webhook: &MonitorWebhookParams{URL: "http://a.com/h"}}), "webhook.url"},
		{"V13", create(MonitorCreateParams{Type: "topic", Topic: topic, Schedule: &MonitorSchedule{Interval: String("1h"), Cron: String("0 * * * *")}}), "schedule"},
		{"V14 0", func(c *Client) error { _, err := c.Monitors.List(monCtx, MonitorListParams{Limit: Int(0)}); return err }, "limit"},
		{"V14 101", func(c *Client) error {
			_, err := c.Monitors.List(monCtx, MonitorListParams{Limit: Int(101)})
			return err
		}, "limit"},
		{"V14 runs", func(c *Client) error {
			_, err := c.Monitors.ListRuns(monCtx, "mon_1", MonitorListRunsParams{Limit: Int(101)})
			return err
		}, "limit"},
		{"V14 events", func(c *Client) error {
			_, err := c.Monitors.ListEvents(monCtx, "mon_1", MonitorListEventsParams{Limit: Int(21)})
			return err
		}, "limit"},
		{"V15 both", func(c *Client) error {
			_, err := c.Monitors.List(monCtx, MonitorListParams{PageNo: Int(2), Cursor: String("c")})
			return err
		}, "page_no"},
		{"V15 0", func(c *Client) error {
			_, err := c.Monitors.List(monCtx, MonitorListParams{PageNo: Int(0)})
			return err
		}, "page_no"},
		{"V15 10001", func(c *Client) error {
			_, err := c.Monitors.List(monCtx, MonitorListParams{PageNo: Int(10001)})
			return err
		}, "page_no"},
		{"V16", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Webhook: Value(MonitorWebhookUpdate{URL: String("http://a.com/h")})})
			return err
		}, "webhook.url"},
		{"update status enum", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("deleted")})
			return err
		}, "status"},
		{"update topic.query blank", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Topic: &MonitorTopicUpdate{Query: String(" ")}})
			return err
		}, "topic.query"},
		{"update page.urls empty", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Page: &MonitorPageUpdate{URLs: []string{}}})
			return err
		}, "page.urls"},
		{"update schedule without a mode", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Schedule: &MonitorSchedule{Timezone: String("UTC")}})
			return err
		}, "schedule"},
		{"update metadata pairs", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Metadata: Value(meta(9))})
			return err
		}, "metadata"},
		{"update name length", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Name: Value(monRepeat("n", 257))})
			return err
		}, "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, "get"))
			err := tc.call(c)
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Field != tc.field {
				t.Fatalf("err = %v, want *ValidationError for %s", err, tc.field)
			}
			if n := len(stub.requests()); n != 0 {
				t.Fatalf("sent %d requests", n)
			}
		})
	}
}

func TestMonitorPathParameters(t *testing.T) {
	bad := []struct {
		name  string
		call  func(*Client) error
		field string
	}{
		{"P1 empty", func(c *Client) error { _, err := c.Monitors.Get(monCtx, ""); return err }, "monitorID"},
		{"P1 blank", func(c *Client) error { _, err := c.Monitors.Delete(monCtx, "  "); return err }, "monitorID"},
		{"P1 run", func(c *Client) error { _, err := c.Monitors.GetRun(monCtx, "mon_1", ""); return err }, "runID"},
		{"dot", func(c *Client) error { _, err := c.Monitors.Get(monCtx, "."); return err }, "monitorID"},
		{"dotdot", func(c *Client) error { _, err := c.Monitors.GetRun(monCtx, "mon_1", ".."); return err }, "runID"},
		{"invalid UTF-8", func(c *Client) error { _, err := c.Monitors.Trigger(monCtx, "mon_\xff"); return err }, "monitorID"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, "get"))
			var ve *ValidationError
			if err := tc.call(c); !errors.As(err, &ve) || ve.Field != tc.field {
				t.Fatalf("err = %v, want *ValidationError for %s", err, tc.field)
			}
			if n := len(stub.requests()); n != 0 {
				t.Fatalf("sent %d requests", n)
			}
		})
	}
	t.Run("P2 escaped", func(t *testing.T) {
		c, stub := newMonitorStub(t, 200, monitorFixture(t, "get"))
		if _, err := c.Monitors.Get(monCtx, "a/../b?x#y z"); err != nil {
			t.Fatal(err)
		}
		if got := stub.requests()[0].uri; got != "/monitors/a%2F..%2Fb%3Fx%23y%20z" {
			t.Fatalf("uri = %s", got)
		}
	})
}

// E1
func TestMonitorErrorCode(t *testing.T) {
	c, stub := newMonitorStub(t, 409, monitorFixture(t, "trigger_409"))
	_, err := c.Monitors.Trigger(monCtx, "mon_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || apiErr.Code == nil || *apiErr.Code != 409101 || apiErr.RequestID != "20261130073827906BRWE5WBQCB" {
		t.Fatalf("err = %#v", err)
	}
	if n := len(stub.requests()); n != 1 {
		t.Fatalf("sent %d requests", n)
	}
}

// S1: the secret never shows up when the response is printed, but stays readable and JSON-encodable.
func TestMonitorWebhookSecretMasked(t *testing.T) {
	c, _ := newMonitorStub(t, 200, monitorFixture(t, "update_add_webhook"))
	r, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Webhook: Value(MonitorWebhookUpdate{URL: String("https://example.com/h")})})
	if err != nil {
		t.Fatal(err)
	}
	secret := string(r.Data.Webhook.Secret)
	if !strings.HasPrefix(secret, "octen_whsec_") || len(secret) != len("octen_whsec_")+52 {
		t.Fatalf("secret = %q", secret)
	}
	tail := secret[len("octen_whsec_"):]
	for _, s := range []string{
		fmt.Sprintf("%v %+v %#v", r.Data.Webhook, *r.Data.Webhook, *r.Data.Webhook),
		fmt.Sprintf("%v %+v %#v %s", r.Data, *r.Data, *r.Data, r.Data.Webhook.Secret),
		fmt.Sprint(r.Data.Webhook.Secret),
	} {
		if strings.Contains(s, tail[:16]) {
			t.Fatalf("secret printed: %s", s)
		}
	}
	b, err := json.Marshal(r.Data.Webhook)
	if err != nil || !strings.Contains(string(b), secret) {
		t.Fatalf("JSON = %s, %v", b, err)
	}
}

// R1 through the service: each write passes the non-idempotent flag, and reads keep retrying.
func TestMonitorServiceRetryFlags(t *testing.T) {
	cases := []struct {
		name  string
		call  func(*Client) error
		tries int32
	}{
		{"create", func(c *Client) error {
			_, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q"}})
			return err
		}, 1},
		{"update", func(c *Client) error {
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("paused")})
			return err
		}, 1},
		{"delete", func(c *Client) error { _, err := c.Monitors.Delete(monCtx, "mon_1"); return err }, 1},
		{"trigger", func(c *Client) error { _, err := c.Monitors.Trigger(monCtx, "mon_1"); return err }, 1},
		{"get", func(c *Client) error { _, err := c.Monitors.Get(monCtx, "mon_1"); return err }, 2},
		{"list", func(c *Client) error { _, err := c.Monitors.List(monCtx, MonitorListParams{}); return err }, 2},
		{"list runs", func(c *Client) error {
			_, err := c.Monitors.ListRuns(monCtx, "mon_1", MonitorListRunsParams{})
			return err
		}, 2},
		{"get run", func(c *Client) error { _, err := c.Monitors.GetRun(monCtx, "mon_1", "run_1"); return err }, 2},
		{"list events", func(c *Client) error {
			_, err := c.Monitors.ListEvents(monCtx, "mon_1", MonitorListEventsParams{})
			return err
		}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newFakeServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
				if n == 1 {
					w.WriteHeader(502)
					return
				}
				writeOK(w)
			})
			c := newTestClient(t, s.URL)
			c.Monitors.c.transport.sleep = func(context.Context, time.Duration) error { return nil }
			err := tc.call(c)
			if got := s.hits.Load(); got != tc.tries {
				t.Fatalf("requests = %d, want %d (err %v)", got, tc.tries, err)
			}
			if (tc.tries == 1) != errors.Is(err, ErrServer) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// net/http replays a POST carrying an idempotency header on a broken reused connection, outside
// the SDK's retry rules; the API has no idempotency keys, so Monitor writes refuse those headers.
func TestMonitorWritesRefuseIdempotencyHeaders(t *testing.T) {
	for _, h := range []string{"Idempotency-Key", "x-idempotency-key"} {
		t.Run(h, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, "trigger"))
			_, err := c.Monitors.Trigger(monCtx, "mon_1", WithRequestHeader(h, "k"))
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want *ValidationError", err)
			}
			if n := len(stub.requests()); n != 0 {
				t.Fatalf("sent %d requests", n)
			}
		})
	}
	t.Run("client default header", func(t *testing.T) {
		stub := &monitorStub{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			stub.mu.Lock()
			stub.seen = append(stub.seen, monitorSeen{method: r.Method})
			stub.mu.Unlock()
			_, _ = io.WriteString(w, monitorFixture(t, "get"))
		}))
		t.Cleanup(srv.Close)
		c := newTestClient(t, srv.URL, WithHeader("Idempotency-Key", "k"))
		var ve *ValidationError
		if _, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q"}}); !errors.As(err, &ve) {
			t.Fatalf("create err = %v, want *ValidationError", err)
		}
		// Reads are replay-safe and keep working.
		if _, err := c.Monitors.Get(monCtx, "mon_1"); err != nil {
			t.Fatalf("get: %v", err)
		}
		if n := len(stub.requests()); n != 1 {
			t.Fatalf("sent %d requests, want only the Get", n)
		}
	})
}

func TestMonitorPageOutputSchemaCanBeEmptied(t *testing.T) {
	for _, tc := range []struct {
		name string
		page MonitorPageUpdate
		want string
	}{
		{"empty list", MonitorPageUpdate{OutputSchema: Value([]MonitorOutputSchemaField{})}, `{"page":{"output_schema":[]}}`},
		{"null", MonitorPageUpdate{OutputSchema: Null[[]MonitorOutputSchemaField]()}, `{"page":{"output_schema":null}}`},
		{"unset", MonitorPageUpdate{URLs: []string{"https://example.com/"}}, `{"page":{"urls":["https://example.com/"]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, stub := newMonitorStub(t, 200, monitorFixture(t, "update_pause"))
			page := tc.page
			if _, err := c.Monitors.Update(monCtx, "m", MonitorUpdateParams{Page: &page}); err != nil {
				t.Fatal(err)
			}
			if got := stub.requests()[0].body; got != tc.want {
				t.Fatalf("body = %s, want %s", got, tc.want)
			}
		})
	}
}

// S1 for the whole response: its raw body holds the secret too.
func TestMonitorResponsePrintsWithoutSecret(t *testing.T) {
	const secret = "octen_whsec_000G40O40K30E209185GO38E1S8124GJ2GAHC5OO34D1M70T3OFG"
	const tail = "000G40O40K30E209" // start of the docs test secret used in the fixtures
	// The create sample has no webhook, so one with the test secret is added.
	create := strings.Replace(monitorFixture(t, "create_topic"), `"data":{`, `"data":{"webhook":{"url":"https://a.com/h","secret":"`+secret+`"},`, 1)
	bodies := map[string]string{"create": create, "update": monitorFixture(t, "update_add_webhook")}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(body, tail) {
				t.Fatal("body does not carry the test secret")
			}
			c, _ := newMonitorStub(t, 200, body)
			var printed []string
			var raw []byte
			if name == "create" {
				r, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q"}})
				if err != nil {
					t.Fatal(err)
				}
				if string(r.Data.Webhook.Secret) != secret {
					t.Fatal("the secret must stay readable")
				}
				printed = []string{fmt.Sprintf("%v|%+v|%s|%q|%#v|%x|%d", r, *r, *r, *r, *r, *r, *r), fmt.Sprint(r)}
				raw = r.RawJSON()
			} else {
				r, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("paused")})
				if err != nil {
					t.Fatal(err)
				}
				printed = []string{fmt.Sprintf("%v|%+v|%s|%q|%#v|%x|%d", r, *r, *r, *r, *r, *r, *r), fmt.Sprint(r)}
				raw = r.RawJSON()
			}
			if string(raw) != body {
				t.Fatal("RawJSON changed")
			}
			hexTail := fmt.Sprintf("%x", tail)
			for _, s := range printed {
				if strings.Contains(s, tail) || strings.Contains(s, hexTail) {
					t.Fatalf("secret printed: %.300s", s)
				}
				if strings.Contains(s, "123 34") { // the raw bytes as numbers
					t.Fatalf("raw body printed: %.200s", s)
				}
			}
		})
	}
}

// A create or update response that can't be used still holds the new signing secret; the error
// must not carry it into logs, whatever verb prints it.
func TestMonitorAPIErrorMasksSecret(t *testing.T) {
	good := monitorFixture(t, "update_add_webhook")
	const tail = "000G40O40K30E209" // start of the docs test secret used in the fixtures
	if !strings.Contains(good, tail) {
		t.Fatal("fixture does not carry the test secret")
	}
	secret := "octen_whsec_000G40O40K30E209185GO38E1S8124GJ2GAHC5OO34D1M70T3OFG"
	cases := map[string]struct {
		status int
		body   string
	}{
		"non-zero code":  {200, `{"code":5001,"msg":"failed for ` + secret + `","data":{"webhook":{"secret":"` + secret + `"}}}`},
		"truncated JSON": {200, good[:strings.Index(good, tail)+60]},
		"decode failure": {200, strings.Replace(good, `"notifications_7d":`, `"notifications_7d":"many","x":`, 1)},
		"5xx text":       {502, "upstream said " + secret},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(tc.body, tail) {
				t.Fatal("case body does not carry the secret")
			}
			c, _ := newMonitorStub(t, tc.status, tc.body)
			_, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("paused")})
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v", err)
			}
			for _, s := range []string{
				err.Error(), apiErr.Message, string(apiErr.Body),
				fmt.Sprintf("%v %+v %#v %s %q", err, apiErr, *apiErr, apiErr.Body, apiErr.Body),
			} {
				if strings.Contains(s, tail) {
					t.Fatalf("secret printed: %.300s", s)
				}
			}
		})
	}
}

// Verbs that fmt does not route through String or GoString must not print the secret either.
func TestWebhookSecretMaskedForEveryVerb(t *testing.T) {
	s := WebhookSecret("octen_whsec_000G40O40K30E209185GO38E1S8124GJ2GAHC5OO34D1M70T3OFG")
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%10s", "%T %v"} {
		if out := fmt.Sprintf(verb, s); strings.Contains(out, "000G40O40K30E209") {
			t.Errorf("%s printed %s", verb, out)
		}
	}
	c, _ := newMonitorStub(t, 200, monitorFixture(t, "update_add_webhook"))
	r, err := c.Monitors.Update(monCtx, "mon_1", MonitorUpdateParams{Status: String("paused")})
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"%d", "%x", "%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(verb, *r); strings.Contains(out, "000G40O40K30E209") || strings.Contains(out, "48 48 48 71") {
			t.Errorf("%s printed the secret or the raw body: %.200s", verb, out)
		}
	}
	if !strings.Contains(string(r.Data.Webhook.Secret), "000G40O40K30E209") {
		t.Fatal("the secret must stay readable")
	}
}

type failingBody struct{ err error }

func (b failingBody) Read([]byte) (int, error) { return 0, b.err }
func (failingBody) Close() error               { return nil }

// A response arrived, so a failure while reading its body means the write was sent.
func TestMonitorWriteNotRetriedAfterResponseArrived(t *testing.T) {
	var calls int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		dialErr := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: failingBody{dialErr}, Request: r}, nil
	})}
	c := newTestClient(t, "https://api.example", WithHTTPClient(client))
	c.Monitors.c.transport.sleep = func(context.Context, time.Duration) error { return nil }
	if _, err := c.Monitors.Create(monCtx, MonitorCreateParams{Type: "topic", Topic: &MonitorTopicOptions{Query: "q"}}); err == nil {
		t.Fatal("want an error")
	}
	if calls != 1 {
		t.Fatalf("sent %d times, want 1", calls)
	}
}

// A saved patch decodes back to the same three states.
func TestMonitorUpdateParamsJSONRoundTrip(t *testing.T) {
	in := `{"name":null,"type":"topic","condition":null,"webhook":{"rotate_secret":true},"email":null,"metadata":{"team":"ops"},"topic":{"include_domains":null,"include_images":false}}`
	var p MonitorUpdateParams
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	if !p.Name.IsNull() || p.Type == nil || !p.Condition.IsNull() || !p.Email.IsNull() || !p.Webhook.IsSet() || p.Webhook.IsNull() || p.Status != nil {
		t.Fatalf("decoded %+v", p)
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"name":null,"type":"topic","condition":null,"topic":{"include_domains":null,"include_images":false},"webhook":{"rotate_secret":true},"email":null,"metadata":{"team":"ops"}}` {
		t.Fatalf("re-encoded %s", out)
	}
}

// Decoding saved patches one after another into the same value must not carry fields over.
func TestMonitorUpdateParamsDecodeIntoReusedValue(t *testing.T) {
	var p MonitorUpdateParams
	for _, step := range []struct{ in, want string }{
		{`{"webhook":{"rotate_secret":true},"topic":{"include_domains":null},"page":{"output_schema":[]}}`, `{"topic":{"include_domains":null},"page":{"output_schema":[]},"webhook":{"rotate_secret":true}}`},
		{`{"name":"x"}`, `{"name":"x"}`},
	} {
		if err := json.Unmarshal([]byte(step.in), &p); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != step.want {
			t.Fatalf("after %s: %s, want %s", step.in, out, step.want)
		}
	}
	var topic MonitorTopicUpdate
	for _, in := range []string{`{"include_images":true}`, `{"query":"q"}`} {
		if err := json.Unmarshal([]byte(in), &topic); err != nil {
			t.Fatal(err)
		}
	}
	if out, _ := json.Marshal(topic); string(out) != `{"query":"q"}` {
		t.Fatalf("reused topic: %s", out)
	}
}
