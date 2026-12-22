// Command specdrift compares the SDK endpoints' schemas and the request values the SDK relies on
// (localChecks) in the live OpenAPI spec with testdata/openapi.json, which it never rewrites. Exit
// codes: 0 no drift, 1 drift or a live schema it does not support, 2 cannot run or read localChecks.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/Octen-Team/octen-go/internal/spec"
)

const (
	defaultURL      = "https://docs.octen.ai/api-reference/openapi.json"
	defaultSnapshot = "testdata/openapi.json"
	maxSpecBytes    = 64 << 20
)

var endpoints = []string{
	"/search", "/broad-search", "/news-search", "/business-search", "/pulse-search", "/place-search",
	"/search-premier", "/image-search", "/video-search", "/design-search", "/extract", "/embedding", "/vl-embedding",
}

// localCheck reads a request value that Flatten ignores (counts, lengths, ranges, descriptions)
// but the SDK relies on, so it is compared separately.
// monitorOps are compared by operation, since several share a path; GET ones also by query parameters.
var monitorOps = []struct{ method, path string }{
	{"post", "/monitors"}, {"get", "/monitors"}, {"get", "/monitors/{id}"}, {"patch", "/monitors/{id}"},
	{"delete", "/monitors/{id}"}, {"post", "/monitors/{id}/trigger"}, {"get", "/monitors/{id}/runs"},
	{"get", "/monitors/{id}/runs/{run_id}"}, {"get", "/monitors/{id}/events"},
}

// The Search Agent request holds a oneOf (message content) that Flatten refuses in a request, so
// these schemas are compared as JSON without descriptions.
var searchAgentRequestSchemas = []string{"SearchAgentRequest", "SearchAgentMessage", "SearchAgentTextContentBlock", "SearchAgentResponseFormat"}

// Also compared as JSON: the operation (request reference and responses), and the prose rule that
// Create enforces locally (a json_schema schema must be an object).
var searchAgentExtras = []string{"POST /v1/agent operation (request reference and responses)", "GET /v1/agent/{task_id} request (parameters and body)", "SearchAgentResponseFormat.schema description (Create requires an object schema)"}

type localCheck struct {
	path, property, what, why string
	read                      func(doc *spec.Doc, schema string) (string, error)
}

const checkedLocally = "the SDK checks them locally"

var localChecks = []localCheck{
	{"/image-search", "inputs", "item bounds", checkedLocally, itemBounds("inputs")},
	{"/video-search", "inputs", "item bounds", checkedLocally, itemBounds("inputs")},
	{"/extract", "urls", "item bounds", checkedLocally, itemBounds("urls")},
	{"/embedding", "input", "item bounds", checkedLocally, itemBounds("input")},
	{"/vl-embedding", "input.contents", "item bounds", checkedLocally, func(d *spec.Doc, s string) (string, error) {
		input, err := d.PropertyRef(s, "input")
		if err != nil {
			return "", err
		}
		return d.ItemBounds(input, "contents")
	}},
	// The spec states "exactly one of text, image or video" per item only in this text.
	{"/vl-embedding", "input.contents[]", "description", "it states the one-value-per-item rule the SDK checks locally", func(d *spec.Doc, s string) (string, error) {
		input, err := d.PropertyRef(s, "input")
		if err != nil {
			return "", err
		}
		item, err := d.ItemsRef(input, "contents")
		if err != nil {
			return "", err
		}
		text, err := d.SchemaDescription(item)
		return strconv.Quote(text), err
	}},
	// The spec states the limits of urls (20 URLs, 2048 characters each) only in this text.
	{"/extract", "urls", "description", "it states the URL limits the SDK checks locally", func(d *spec.Doc, s string) (string, error) {
		text, err := d.PropertyDescription(s, "urls")
		return strconv.Quote(text), err
	}},
	{"/extract", "urls[]", "item length bounds", checkedLocally, func(d *spec.Doc, s string) (string, error) {
		return d.PropertyKeywords(s, "urls", true, "minLength", "maxLength")
	}},
	{"/extract", "timeout", "default and range", "the SDK derives the default HTTP timeout of Extract from them", func(d *spec.Doc, s string) (string, error) {
		return d.PropertyKeywords(s, "timeout", false, "default", "minimum", "maximum")
	}},
}

func itemBounds(property string) func(*spec.Doc, string) (string, error) {
	return func(d *spec.Doc, schema string) (string, error) { return d.ItemBounds(schema, property) }
}

type flatSchema struct {
	name string
	side spec.Side
	obj  *spec.Object
	err  error // the schema uses something Flatten does not support
}

func main() {
	os.Exit(run(os.Getenv, os.Stdout, os.Stderr))
}

// run returns the exit code. Any panic is reported as "cannot run" (2), never as drift (1).
func run(getenv func(string) string, stdout, stderr io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(stderr, "specdrift: unexpected failure: %v\n", r)
			code = 2
		}
	}()
	url := envOr(getenv, "SPEC_DRIFT_URL", defaultURL)
	snapshotPath := envOr(getenv, "SPEC_DRIFT_SNAPSHOT", defaultSnapshot)

	snapshot, snapValues, err := flattenAll(func() ([]byte, error) { return os.ReadFile(snapshotPath) })
	if err != nil {
		fmt.Fprintf(stderr, "specdrift: cannot read the snapshot (%s): %v\n", snapshotPath, err)
		return 2
	}
	live, liveValues, err := flattenAll(func() ([]byte, error) { return fetch(url) })
	if err != nil {
		fmt.Fprintf(stderr, "specdrift: cannot read the live spec (%s): %v\n", url, err)
		return 2
	}

	var diffs []string
	key := func(f flatSchema) string { return f.name + " " + f.side.String() }
	liveByKey := map[string]flatSchema{}
	for _, l := range live {
		liveByKey[key(l)] = l
	}
	seen := map[string]bool{}
	for _, snap := range snapshot {
		if snap.err != nil {
			fmt.Fprintf(stderr, "specdrift: cannot read the snapshot (%s): %v\n", snapshotPath, snap.err)
			return 2
		}
		seen[key(snap)] = true
		l, ok := liveByKey[key(snap)]
		if !ok {
			diffs = append(diffs, key(snap)+": removed from live spec")
			continue
		}
		if l.err != nil { // one unsupported schema must not hide the drift in the others
			diffs = append(diffs, fmt.Sprintf("%s: not compared, extend internal/spec before updating the snapshot: %v", key(snap), l.err))
			continue
		}
		for _, d := range compare(snap, l) {
			diffs = append(diffs, fmt.Sprintf("%s %s%s", snap.name, snap.side, d))
		}
	}
	for _, l := range live {
		if !seen[key(l)] {
			diffs = append(diffs, key(l)+": added in live spec")
		}
	}
	for i, lc := range localChecks {
		if snapValues[i] != liveValues[i] {
			diffs = append(diffs, fmt.Sprintf("%s request.%s: %s changed (snapshot %s, live %s); %s",
				lc.path, lc.property, lc.what, snapValues[i], liveValues[i], lc.why))
		}
	}
	agentStart := len(localChecks) + len(queryLabels)
	for i := len(localChecks); i < agentStart; i++ {
		if snapValues[i] != liveValues[i] {
			diffs = append(diffs, fmt.Sprintf("%s query parameters changed (snapshot %s, live %s); the SDK sends them from typed params",
				queryLabels[i-len(localChecks)], snapValues[i], liveValues[i]))
		}
	}
	for i := agentStart; i < len(snapValues); i++ {
		if snapValues[i] != liveValues[i] {
			var label string
			if j := i - agentStart; j < len(searchAgentRequestSchemas) {
				label = "POST /v1/agent request schema " + searchAgentRequestSchemas[j]
			} else {
				label = searchAgentExtras[j-len(searchAgentRequestSchemas)]
			}
			diffs = append(diffs, fmt.Sprintf("%s changed (snapshot %s, live %s)", label, snapValues[i], liveValues[i]))
		}
	}
	if len(diffs) == 0 {
		fmt.Fprintf(stdout, "No drift: %d request/response schemas match the snapshot.\n", len(snapshot))
		return 0
	}
	fmt.Fprintf(stderr, "Spec drift in %d place(s) (snapshot vs live):\n", len(diffs))
	for _, d := range diffs {
		fmt.Fprintf(stderr, "  %s\n", d)
	}
	fmt.Fprintln(stderr, "Review the change, update testdata/openapi.json by hand, then fix the types or testdata/known_diffs.json.")
	return 1
}

func envOr(getenv func(string) string, key, def string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return def
}

// fetch downloads an http(s) URL; anything else is read as a local file path.
func fetch(url string) ([]byte, error) {
	if !strings.HasPrefix(strings.ToLower(url), "http://") && !strings.HasPrefix(strings.ToLower(url), "https://") {
		return os.ReadFile(url)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSpecBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSpecBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", maxSpecBytes)
	}
	return data, nil
}

// flattenAll resolves the schema names from each endpoint, so a renamed schema is still followed.
func flattenAll(load func() ([]byte, error)) ([]flatSchema, []string, error) {
	data, err := load()
	if err != nil {
		return nil, nil, err
	}
	doc, err := spec.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	var out []flatSchema
	for _, path := range endpoints {
		req, res, err := doc.PostRefs(path)
		if err != nil {
			return nil, nil, err
		}
		for _, s := range []struct {
			name string
			side spec.Side
		}{{req, spec.Request}, {res, spec.Response}} {
			obj, err := spec.Flatten(doc, s.name, s.side)
			out = append(out, flatSchema{path, s.side, obj, err})
		}
	}
	for _, op := range monitorOps {
		req, res, err := doc.OperationRefs(op.method, op.path)
		if err != nil {
			return nil, nil, err
		}
		name := strings.ToUpper(op.method) + " " + op.path
		for _, s := range []struct {
			name string
			side spec.Side
		}{{req, spec.Request}, {res, spec.Response}} {
			if s.name == "" {
				continue
			}
			obj, err := spec.Flatten(doc, s.name, s.side)
			out = append(out, flatSchema{name, s.side, obj, err})
		}
	}
	// POST /v1/agent answers with a oneOf (task or stream chunk); the SDK reads the task branch only.
	_, taskName, err := doc.OperationRefs("get", "/v1/agent/{task_id}")
	if err != nil {
		return nil, nil, err
	}
	for _, s := range []struct{ label, name string }{{"POST /v1/agent", "SearchAgentResponse"}, {"GET /v1/agent/{task_id}", taskName}} {
		obj, err := spec.Flatten(doc, s.name, spec.Response)
		out = append(out, flatSchema{s.label, spec.Response, obj, err})
	}
	payloadName, err := doc.WebhookRequestRef("monitor.run.completed")
	if err != nil {
		return nil, nil, err
	}
	payload, err := spec.Flatten(doc, payloadName, spec.Response)
	out = append(out, flatSchema{"webhook payload", spec.Response, payload, err})

	var values []string
	for _, lc := range localChecks {
		req, _, err := doc.PostRefs(lc.path)
		if err != nil {
			return nil, nil, err
		}
		v, err := lc.read(doc, req)
		if err != nil {
			return nil, nil, err
		}
		values = append(values, v)
	}
	for _, label := range queryLabels {
		params, err := doc.QueryParams("get", strings.TrimPrefix(label, "GET "))
		if err != nil {
			return nil, nil, err
		}
		values = append(values, fmt.Sprintf("%+v", params))
	}
	var raw struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, err
	}
	for _, name := range searchAgentRequestSchemas {
		b, err := json.Marshal(stripDocs(raw.Components.Schemas[name]))
		if err != nil {
			return nil, nil, err
		}
		values = append(values, string(b))
	}
	var post, get map[string]any
	for _, o := range []struct {
		dst          *map[string]any
		path, method string
	}{{&post, "/v1/agent", "post"}, {&get, "/v1/agent/{task_id}", "get"}} {
		if b := raw.Paths[o.path][o.method]; b != nil {
			if err := json.Unmarshal(b, o.dst); err != nil {
				return nil, nil, err
			}
		}
	}
	var desc any
	if f, ok := raw.Components.Schemas["SearchAgentResponseFormat"].(map[string]any); ok {
		if props, ok := f["properties"].(map[string]any); ok {
			if sc, ok := props["schema"].(map[string]any); ok {
				desc = sc["description"]
			}
		}
	}
	for _, v := range []any{
		stripDocs(map[string]any{"requestBody": post["requestBody"], "responses": post["responses"]}),
		stripDocs(map[string]any{"parameters": get["parameters"], "requestBody": get["requestBody"]}),
		desc,
	} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		values = append(values, string(b))
	}
	return out, values, nil
}

// stripDocs drops annotations from schema nodes; keys under "properties" are field names and stay.
func stripDocs(v any) any {
	switch n := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, c := range n {
			if k != "description" && k != "example" && k != "examples" && k != "properties" {
				out[k] = stripDocs(c)
			}
		}
		if props, ok := n["properties"].(map[string]any); ok {
			kept := map[string]any{}
			for name, c := range props {
				kept[name] = stripDocs(c)
			}
			out["properties"] = kept
		}
		return out
	case []any:
		out := make([]any, len(n))
		for i, c := range n {
			out[i] = stripDocs(c)
		}
		return out
	}
	return v
}

var queryLabels = func() []string {
	var out []string
	for _, op := range monitorOps {
		if op.method == "get" {
			out = append(out, "GET "+op.path)
		}
	}
	return out
}()

// compare reports how live differs from snapshot. Diff is not symmetric (it only flags a
// nullable spec field the SDK cannot hold), so the reverse direction and a deep comparison back it up.
func compare(snap, live flatSchema) []string {
	if reflect.DeepEqual(snap.obj, live.obj) {
		return nil
	}
	forward := strings.NewReplacer("SDK", "snapshot", "spec", "live spec", "sdk", "snapshot")
	if d := spec.Diff(snap.obj, live.obj, snap.side); len(d) > 0 {
		return relabel(d, forward)
	}
	reverse := strings.NewReplacer("SDK", "live spec", "spec", "snapshot", "sdk", "live spec")
	if d := spec.Diff(live.obj, snap.obj, snap.side); len(d) > 0 {
		return relabel(d, reverse)
	}
	return []string{": structure differs in a way the field comparison does not describe; compare the two specs"}
}

func relabel(diffs []string, r *strings.Replacer) []string {
	out := make([]string, len(diffs))
	for i, d := range diffs {
		path, msg, _ := strings.Cut(d, ": ")
		out[i] = path + ": " + r.Replace(msg)
	}
	return out
}
