package spec

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

const snapshotPath = "../../testdata/openapi.json"

func loadSnapshot(t *testing.T) *Doc {
	t.Helper()
	doc, err := Load(snapshotPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return doc
}

func parse(t *testing.T, schemas string) *Doc {
	t.Helper()
	doc, err := Parse([]byte(`{"components":{"schemas":` + schemas + `}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return doc
}

func mustFlatten(t *testing.T, doc *Doc, name string, side Side) *Object {
	t.Helper()
	obj, err := Flatten(doc, name, side)
	if err != nil {
		t.Fatalf("Flatten(%s): %v", name, err)
	}
	return obj
}

func wantErr(t *testing.T, doc *Doc, name string, side Side, substr string) {
	t.Helper()
	_, err := Flatten(doc, name, side)
	if err == nil {
		t.Fatalf("Flatten(%s) succeeded, want error containing %q", name, substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("Flatten(%s) error = %q, want it to contain %q", name, err, substr)
	}
}

func keys(m map[string]*Schema) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestFlattenAllOfTopLevelAndProperty(t *testing.T) {
	doc := loadSnapshot(t)
	s := mustFlatten(t, doc, "SearchRequest", Request)
	if s.Properties["include_domains"] == nil {
		t.Errorf("SearchRequest lacks include_domains from top-level allOf WebSearchOptions; got %v", keys(s.Properties))
	}
	if !reflect.DeepEqual(s.Required, []string{"query"}) {
		t.Errorf("SearchRequest required = %v, want [query]", s.Required)
	}
	b := mustFlatten(t, doc, "BroadSearchRequest", Request)
	opts := b.Properties["search_options"]
	if opts == nil || opts.Kind != KindObject || opts.Object.Properties["count"] == nil {
		t.Fatalf("BroadSearchRequest.search_options did not expand its property-level allOf: %+v", opts)
	}
}

func TestFlattenRejectsUnknownKeywordsInRequests(t *testing.T) {
	doc := parse(t, `{"X":{"type":"object","properties":{"a":{"oneOf":[{"type":"string"},{"type":"integer"}]}}}}`)
	wantErr(t, doc, "X", Request, "oneOf")
	for _, kw := range []string{"anyOf", "not", "additionalProperties", "const", "patternProperties"} {
		doc := parse(t, `{"X":{"type":"object","properties":{"a":{"type":"string","`+kw+`":{}}}}}`)
		wantErr(t, doc, "X", Request, kw)
	}
	// The real BusinessEntity union is a response-only construct.
	wantErr(t, loadSnapshot(t), "BusinessSearchResponse", Request, "oneOf")
}

func TestRequiredMergedAcrossAllOf(t *testing.T) {
	doc := parse(t, `{
		"A":{"type":"object","required":["a"],"properties":{"a":{"type":"string"}}},
		"X":{"type":"object","required":["b"],"properties":{"b":{"type":"integer"}},"allOf":[{"$ref":"#/components/schemas/A"}]}
	}`)
	x := mustFlatten(t, doc, "X", Request)
	if !reflect.DeepEqual(x.Required, []string{"a", "b"}) {
		t.Errorf("required = %v, want [a b]", x.Required)
	}
	if got := keys(x.Properties); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("properties = %v, want [a b]", got)
	}
}

func TestFlattenResponseRejectsUnlistedUnions(t *testing.T) {
	doc := parse(t, `{
		"A":{"type":"object","properties":{"type":{"type":"string"}}},
		"X":{"type":"object","properties":{"u":{"oneOf":[{"$ref":"#/components/schemas/A"}],
			"discriminator":{"propertyName":"type","mapping":{"a":"#/components/schemas/A"}}}}}
	}`)
	wantErr(t, doc, "X", Response, "oneOf")
	wantErr(t, parse(t, `{"X":{"type":"object","additionalProperties":true}}`), "X", Response, "free-form")
	// A typed map is fine as a property but not as a root schema.
	wantErr(t, parse(t, `{"X":{"type":"object","additionalProperties":{"type":"string"}}}`), "X", Response, "root schema is not an object")
	wantErr(t, parse(t, `{"X":{"type":"object","properties":{"a":{"anyOf":[]}}}}`), "X", Response, "anyOf")
}

func TestFlattenBusinessEntityUnion(t *testing.T) {
	f := mustFlatten(t, loadSnapshot(t), "BusinessSearchResponse", Response)
	entities := f.Properties["data"].Object.Properties["entities"]
	if entities == nil || entities.Kind != KindArray || entities.Items.Kind != KindUnion {
		t.Fatalf("entities = %+v, want array of union", entities)
	}
	u := entities.Items
	if u.Tag != "type" {
		t.Errorf("tag = %q, want type", u.Tag)
	}
	if u.Variants["company"] == nil || u.Variants["company"].Properties["key_people"] == nil {
		t.Errorf("company variant lacks key_people")
	}
	if p := u.Variants["person"]; p == nil || !contains(p.Required, "type") {
		t.Errorf("person variant does not require type")
	}
	if len(u.Variants) != 2 {
		t.Errorf("variants = %d, want 2", len(u.Variants))
	}
}

func TestFlattenNullable(t *testing.T) {
	f := mustFlatten(t, loadSnapshot(t), "SearchResponse", Response)
	w := f.Properties["meta"].Object.Properties["warning"]
	if w.Kind != KindString || !w.Nullable {
		t.Errorf("SearchResponse.meta.warning = %+v, want nullable string", w)
	}
	x := mustFlatten(t, parse(t, `{"X":{"type":"object","properties":{"a":{"type":["string","null"]}}}}`), "X", Request)
	if a := x.Properties["a"]; a.Kind != KindString || !a.Nullable {
		t.Errorf("3.1 type array = %+v, want nullable string", a)
	}
	wantErr(t, parse(t, `{"X":{"type":"object","properties":{"a":{"type":["string","integer"]}}}}`), "X", Request, "unsupported type")
}

func TestFlattenKeepsTypesAndEnumsIgnoresAnnotations(t *testing.T) {
	f := mustFlatten(t, loadSnapshot(t), "SearchRequest", Request)
	want := &Schema{Kind: KindString, Enum: []string{"day", "week", "month", "year", "d", "w", "m", "y"}}
	if got := f.Properties["time_range"]; !reflect.DeepEqual(got, want) {
		t.Errorf("time_range = %+v, want %+v", got, want)
	}
	if got := f.Properties["count"]; !reflect.DeepEqual(got, &Schema{Kind: KindInteger}) {
		t.Errorf("count = %+v, want plain integer", got)
	}
	if l := f.Properties["language"]; l.Kind != KindArray || l.Items.Kind != KindString || len(l.Items.Enum) == 0 {
		t.Errorf("language = %+v, want array of string enum", l)
	}
	doc := parse(t, `{"X":{"type":"object","title":"t","description":"d","x-internal":true,"properties":{
		"a":{"type":"integer","format":"int64","minimum":1,"maximum":9,"default":3,"example":4,"examples":[4],"deprecated":true,"externalDocs":{}}}}}`)
	if got := mustFlatten(t, doc, "X", Request).Properties["a"]; !reflect.DeepEqual(got, &Schema{Kind: KindInteger}) {
		t.Errorf("annotated integer = %+v, want plain integer", got)
	}
}

func TestFlattenStructuralErrors(t *testing.T) {
	cases := []struct {
		name, schemas, want string
		side                Side
	}{
		{"free-form request root", `{"X":{"type":"object"}}`, "root schema is a free-form object", Request},
		{"missing ref target", `{"X":{"$ref":"#/components/schemas/Nope"}}`, "Nope", Request},
		{"direct cycle", `{"X":{"type":"object","properties":{"self":{"$ref":"#/components/schemas/X"}}}}`, "cycle", Request},
		{"indirect cycle", `{"B":{"type":"object","properties":{"c":{"$ref":"#/components/schemas/B"}}},
			"X":{"type":"object","properties":{"b":{"$ref":"#/components/schemas/B"}}}}`, "cycle", Request},
		{"conflicting allOf property", `{"A":{"type":"object","properties":{"a":{"type":"string"}}},
			"X":{"type":"object","properties":{"a":{"type":"integer"}},"allOf":[{"$ref":"#/components/schemas/A"}]}}`, "conflict", Request},
		{"required not a property", `{"X":{"type":"object","required":["z"],"properties":{"a":{"type":"string"}}}}`, "required", Request},
		{"non-string enum", `{"X":{"type":"object","properties":{"a":{"type":"integer","enum":[1,2]}}}}`, "enum", Request},
		{"array without items", `{"X":{"type":"object","properties":{"a":{"type":"array"}}}}`, "items", Request},
		{"missing type", `{"X":{"type":"object","properties":{"a":{"description":"?"}}}}`, "type", Response},
		{"external ref", `{"X":{"$ref":"other.json#/X"}}`, "$ref", Request},
		{"root not object", `{"X":{"type":"string"}}`, "not an object", Request},
		{"unknown root", `{}`, "X", Request},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantErr(t, parse(t, c.schemas), "X", c.side, c.want) })
	}
}

func TestFlattenSiblingReuseIsNotACycle(t *testing.T) {
	doc := parse(t, `{"B":{"type":"object","properties":{"v":{"type":"string"}}},
		"X":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/B"},"b":{"$ref":"#/components/schemas/B"}}}}`)
	if got := keys(mustFlatten(t, doc, "X", Request).Properties); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("properties = %v, want [a b]", got)
	}
}

func TestFlattenRequestFreeFormObject(t *testing.T) {
	for _, m := range []string{`{"type":"object"}`, `{"type":"object","additionalProperties":true}`} {
		f := mustFlatten(t, parse(t, `{"X":{"type":"object","properties":{"m":`+m+`}}}`), "X", Request)
		if s := f.Properties["m"]; s.Kind != KindObject || !s.Object.FreeForm {
			t.Errorf("%s = %+v, want free-form object", m, s)
		}
	}
}

func TestFlattenResponseFreeFormObject(t *testing.T) {
	f := mustFlatten(t, loadSnapshot(t), "PlaceSearchResponse", Response)
	attrs := f.Properties["data"].Object.Properties["places"].Items.Object.Properties["attributes"]
	if attrs.Kind != KindObject || !attrs.Object.FreeForm {
		t.Errorf("Place.attributes = %+v, want free-form object", attrs)
	}
}

// "additionalProperties": true on an object without properties is the explicit free-form form.
func TestFlattenAdditionalPropertiesTrueIsFreeForm(t *testing.T) {
	f := mustFlatten(t, loadSnapshot(t), "DesignSearchResponse", Response)
	img := f.Properties["data"].Object.Properties["images"].Items.Object
	for _, s := range []*Schema{img.Properties["design_facts"], img.Properties["group"].Object.Properties["master"]} {
		if s.Kind != KindObject || !s.Object.FreeForm {
			t.Errorf("got %+v, want free-form object", s)
		}
	}
	for name, schemas := range map[string]string{
		"false":             `{"X":{"type":"object","properties":{"m":{"type":"object","additionalProperties":false}}}}`,
		"beside properties": `{"X":{"type":"object","properties":{"m":{"type":"object","additionalProperties":true,"properties":{"a":{"type":"string"}}}}}}`,
		"on a string":       `{"X":{"type":"object","properties":{"m":{"type":"string","additionalProperties":true}}}}`,
		"without a type":    `{"X":{"type":"object","properties":{"m":{"additionalProperties":true}}}}`,
	} {
		t.Run(name, func(t *testing.T) { wantErr(t, parse(t, schemas), "X", Response, "additionalProperties") })
	}
}

func TestEndpointSchemasFlatten(t *testing.T) {
	doc := loadSnapshot(t)
	for _, name := range []string{"Search", "BroadSearch", "NewsSearch", "BusinessSearch", "PulseSearch", "PlaceSearch", "ImageSearch", "VideoSearch", "DesignSearch", "Extract"} {
		if _, err := Flatten(doc, name+"Request", Request); err != nil {
			t.Errorf("%sRequest: %v", name, err)
		}
		if _, err := Flatten(doc, name+"Response", Response); err != nil {
			t.Errorf("%sResponse: %v", name, err)
		}
	}
}

func TestDocRefs(t *testing.T) {
	doc := loadSnapshot(t)
	req, res, err := doc.PostRefs("/search")
	if err != nil || req != "SearchRequest" || res != "SearchResponse" {
		t.Errorf("PostRefs(/search) = %q, %q, %v", req, res, err)
	}
	if _, _, err := doc.PostRefs("/nope"); err == nil {
		t.Error("PostRefs(/nope) succeeded")
	}
	if got, err := doc.PropertyRef("BroadSearchResponse", "meta"); err != nil || got != "SearchMeta" {
		t.Errorf("PropertyRef(BroadSearchResponse.meta) = %q, %v", got, err)
	}
	if _, err := doc.PropertyRef("SearchResponse", "request_id"); err == nil {
		t.Error("PropertyRef on a non-$ref property succeeded")
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func TestItemBounds(t *testing.T) {
	doc := loadSnapshot(t)
	for schema, want := range map[string]string{
		"ImageSearchRequest": "minItems=1 maxItems=1",
		"VideoSearchRequest": "minItems=unset maxItems=1",
	} {
		if got, err := doc.ItemBounds(schema, "inputs"); err != nil || got != want {
			t.Errorf("ItemBounds(%s.inputs) = %q, %v; want %q", schema, got, err, want)
		}
	}
	if _, err := doc.ItemBounds("ImageSearchRequest", "count"); err == nil {
		t.Error("ItemBounds on a non-array property succeeded")
	}
	if got, err := doc.ItemBounds("ExtractRequest", "urls"); err != nil || got != "minItems=unset maxItems=unset" {
		t.Errorf("ItemBounds(ExtractRequest.urls) = %q, %v", got, err)
	}
}

func TestPropertyKeywords(t *testing.T) {
	doc := loadSnapshot(t)
	if got, err := doc.PropertyKeywords("ExtractRequest", "timeout", false, "default", "minimum", "maximum"); err != nil || got != "default=30 minimum=1 maximum=60" {
		t.Errorf("timeout = %q, %v", got, err)
	}
	if got, err := doc.PropertyKeywords("ExtractRequest", "urls", true, "minLength", "maxLength"); err != nil || got != "minLength=unset maxLength=unset" {
		t.Errorf("urls items = %q, %v", got, err)
	}
	if _, err := doc.PropertyKeywords("ExtractRequest", "absent", false, "default"); err == nil {
		t.Error("PropertyKeywords on a missing property succeeded")
	}
	if _, err := doc.PropertyKeywords("ExtractRequest", "timeout", true, "maxLength"); err == nil {
		t.Error("PropertyKeywords on the items of a non-array succeeded")
	}
}

func TestPropertyDescription(t *testing.T) {
	doc := loadSnapshot(t)
	got, err := doc.PropertyDescription("ExtractRequest", "urls")
	if want := "List of URLs to extract content from. Maximum URLs per request: 20. Maximum length per URL: 2048. Failed URLs are not billed."; err != nil || got != want {
		t.Errorf("urls description = %q, %v", got, err)
	}
	if got, err := parse(t, `{"X":{"type":"object","properties":{"a":{"type":"string"}}}}`).PropertyDescription("X", "a"); err != nil || got != "unset" {
		t.Errorf("no description = %q, %v", got, err)
	}
	if _, err := doc.PropertyDescription("ExtractRequest", "absent"); err == nil {
		t.Error("PropertyDescription on a missing property succeeded")
	}
}

// A schema-valued additionalProperties without properties is a map of that schema (Monitor metadata, changed).
func TestFlattenTypedMap(t *testing.T) {
	doc := parse(t, `{"X":{"type":"object","properties":{
		"m":{"type":"object","maxProperties":8,"additionalProperties":{"type":"string","maxLength":512}},
		"r":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/V"}},
		"n":{"type":["object","null"],"additionalProperties":{"type":"string"}}}},
		"V":{"type":"object","properties":{"a":{"type":"boolean"}}}}`)
	for _, side := range []Side{Request, Response} {
		f := mustFlatten(t, doc, "X", side)
		m, r, n := f.Properties["m"], f.Properties["r"], f.Properties["n"]
		if m.Kind != KindMap || m.Nullable || m.Values.Kind != KindString {
			t.Errorf("%s m = %+v", side, m)
		}
		if r.Kind != KindMap || r.Values.Kind != KindObject || r.Values.Object.Properties["a"].Kind != KindBoolean {
			t.Errorf("%s r = %+v", side, r)
		}
		if n.Kind != KindMap || !n.Nullable {
			t.Errorf("%s n = %+v", side, n)
		}
	}
	wantErr(t, parse(t, `{"X":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"string"},"properties":{"a":{"type":"string"}}}}}}`), "X", Response, "additionalProperties")
}

// Monitor field changes hold a string, number or boolean; responses keep the members for spec-drift.
func TestFlattenScalarTypeUnion(t *testing.T) {
	doc := parse(t, `{"X":{"type":"object","properties":{"v":{"type":["string","number","boolean"]},"w":{"type":["string","number","null"]}}}}`)
	f := mustFlatten(t, doc, "X", Response)
	if v := f.Properties["v"]; v.Kind != KindString || v.Nullable || !reflect.DeepEqual(v.Scalars, []string{"boolean", "number", "string"}) {
		t.Errorf("v = %+v", v)
	}
	if w := f.Properties["w"]; !w.Nullable || !reflect.DeepEqual(w.Scalars, []string{"number", "string"}) {
		t.Errorf("w = %+v", w)
	}
	wantErr(t, doc, "X", Request, "unsupported type")
}

func TestMonitorSchemasFlatten(t *testing.T) {
	doc := loadSnapshot(t)
	for _, name := range []string{"MonitorCreateRequest", "MonitorUpdateRequest"} {
		if _, err := Flatten(doc, name, Request); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"MonitorCreateResponse", "MonitorListResponse", "MonitorGetResponse", "MonitorUpdateResponse",
		"MonitorDeleteResponse", "MonitorTriggerResponse", "MonitorRunListResponse", "MonitorRunResponse", "MonitorEventListResponse", "MonitorWebhookPayload"} {
		if _, err := Flatten(doc, name, Response); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDocOperationRefs(t *testing.T) {
	doc := loadSnapshot(t)
	cases := []struct{ method, path, req, res string }{
		{"post", "/search", "SearchRequest", "SearchResponse"},
		{"post", "/monitors", "MonitorCreateRequest", "MonitorCreateResponse"},
		{"get", "/monitors", "", "MonitorListResponse"},
		{"patch", "/monitors/{id}", "MonitorUpdateRequest", "MonitorUpdateResponse"},
		{"delete", "/monitors/{id}", "", "MonitorDeleteResponse"},
		{"post", "/monitors/{id}/trigger", "", "MonitorTriggerResponse"},
		{"get", "/monitors/{id}/runs/{run_id}", "", "MonitorRunResponse"},
	}
	for _, c := range cases {
		req, res, err := doc.OperationRefs(c.method, c.path)
		if err != nil || req != c.req || res != c.res {
			t.Errorf("OperationRefs(%s %s) = %q, %q, %v", c.method, c.path, req, res, err)
		}
	}
	if _, _, err := doc.OperationRefs("put", "/monitors"); err == nil {
		t.Error("OperationRefs(put /monitors) succeeded")
	}
}

func TestDocQueryParams(t *testing.T) {
	doc := loadSnapshot(t)
	got, err := doc.QueryParams("get", "/monitors/{id}/runs")
	want := []QueryParam{
		{Name: "cursor", Kind: KindString},
		{Name: "limit", Kind: KindInteger, Bounds: "minimum=1 maximum=100"},
		{Name: "only_changed", Kind: KindBoolean},
		{Name: "only_notified", Kind: KindBoolean},
		{Name: "order_by", Kind: KindString, Enum: []string{"time_desc", "time_asc"}},
		{Name: "status", Kind: KindString, Enum: []string{"queued", "processing", "completed", "skipped", "failed"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("QueryParams(runs) = %+v, %v", got, err)
	}
	// The {id} path parameter, given by $ref, is not a query parameter.
	if got, err := doc.QueryParams("get", "/monitors/{id}"); err != nil || len(got) != 0 {
		t.Errorf("QueryParams(get) = %+v, %v", got, err)
	}
}

func TestDocWebhookRequestRef(t *testing.T) {
	doc := loadSnapshot(t)
	if got, err := doc.WebhookRequestRef("monitor.run.completed"); err != nil || got != "MonitorWebhookPayload" {
		t.Errorf("WebhookRequestRef = %q, %v", got, err)
	}
	if _, err := doc.WebhookRequestRef("nope"); err == nil {
		t.Error("WebhookRequestRef(nope) succeeded")
	}
}
