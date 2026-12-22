package octen

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Octen-Team/octen-go/internal/spec"
)

type contractCase struct {
	path    string
	reqName string // "" when the operation has no request body
	req     reflect.Type
	resName string
	res     reflect.Type
	method  string // lower case as in the spec; "" means post
	called  string // the path endpointCalls requests; "" means path
}

func (c contractCase) httpMethod() string {
	if c.method == "" {
		return "post"
	}
	return c.method
}

func (c contractCase) calledPath() string {
	if c.called == "" {
		return c.path
	}
	return c.called
}

var contractCases = []contractCase{
	{"/search", "SearchRequest", reflect.TypeOf(SearchParams{}), "SearchResponse", reflect.TypeOf(SearchResponse{}), "", ""},
	{"/broad-search", "BroadSearchRequest", reflect.TypeOf(BroadSearchParams{}), "BroadSearchResponse", reflect.TypeOf(BroadSearchResponse{}), "", ""},
	{"/news-search", "NewsSearchRequest", reflect.TypeOf(NewsSearchParams{}), "NewsSearchResponse", reflect.TypeOf(NewsSearchResponse{}), "", ""},
	{"/business-search", "BusinessSearchRequest", reflect.TypeOf(BusinessSearchParams{}), "BusinessSearchResponse", reflect.TypeOf(BusinessSearchResponse{}), "", ""},
	{"/pulse-search", "PulseSearchRequest", reflect.TypeOf(PulseSearchParams{}), "PulseSearchResponse", reflect.TypeOf(PulseSearchResponse{}), "", ""},
	{"/place-search", "PlaceSearchRequest", reflect.TypeOf(PlaceSearchParams{}), "PlaceSearchResponse", reflect.TypeOf(PlaceSearchResponse{}), "", ""},
	// The reference serves Web Search Premier with the same schemas as /search.
	{"/search-premier", "SearchRequest", reflect.TypeOf(SearchParams{}), "SearchResponse", reflect.TypeOf(SearchResponse{}), "", ""},
	{"/image-search", "ImageSearchRequest", reflect.TypeOf(ImageSearchParams{}), "ImageSearchResponse", reflect.TypeOf(ImageSearchResponse{}), "", ""},
	{"/video-search", "VideoSearchRequest", reflect.TypeOf(VideoSearchParams{}), "VideoSearchResponse", reflect.TypeOf(VideoSearchResponse{}), "", ""},
	{"/design-search", "DesignSearchRequest", reflect.TypeOf(DesignSearchParams{}), "DesignSearchResponse", reflect.TypeOf(DesignSearchResponse{}), "", ""},
	{"/extract", "ExtractRequest", reflect.TypeOf(ExtractParams{}), "ExtractResponse", reflect.TypeOf(ExtractResponse{}), "", ""},
	{"/embedding", "EmbeddingRequest", reflect.TypeOf(EmbeddingParams{}), "EmbeddingResponse", reflect.TypeOf(EmbeddingResponse{}), "", ""},
	{"/vl-embedding", "VLEmbeddingRequest", reflect.TypeOf(VLEmbeddingParams{}), "VLEmbeddingResponse", reflect.TypeOf(VLEmbeddingResponse{}), "", ""},
	{"/monitors", "MonitorCreateRequest", reflect.TypeOf(MonitorCreateParams{}), "MonitorCreateResponse", reflect.TypeOf(MonitorCreateResponse{}), "post", ""},
	{"/monitors", "", nil, "MonitorListResponse", reflect.TypeOf(MonitorListResponse{}), "get", ""},
	{"/monitors/{id}", "", nil, "MonitorGetResponse", reflect.TypeOf(MonitorGetResponse{}), "get", "/monitors/mon_1"},
	{"/monitors/{id}", "MonitorUpdateRequest", reflect.TypeOf(MonitorUpdateParams{}), "MonitorUpdateResponse", reflect.TypeOf(MonitorUpdateResponse{}), "patch", "/monitors/mon_1"},
	{"/monitors/{id}", "", nil, "MonitorDeleteResponse", reflect.TypeOf(MonitorDeleteResponse{}), "delete", "/monitors/mon_1"},
	{"/monitors/{id}/trigger", "", nil, "MonitorTriggerResponse", reflect.TypeOf(MonitorTriggerResponse{}), "post", "/monitors/mon_1/trigger"},
	{"/monitors/{id}/runs", "", nil, "MonitorRunListResponse", reflect.TypeOf(MonitorRunListResponse{}), "get", "/monitors/mon_1/runs"},
	{"/monitors/{id}/runs/{run_id}", "", nil, "MonitorRunResponse", reflect.TypeOf(MonitorRunResponse{}), "get", "/monitors/mon_1/runs/run_1"},
	{"/monitors/{id}/events", "", nil, "MonitorEventListResponse", reflect.TypeOf(MonitorEventListResponse{}), "get", "/monitors/mon_1/events"},
}

// queryCases ties each query params type to its GET operation.
var queryCases = []struct {
	path   string
	params reflect.Type
}{
	{"/monitors", reflect.TypeOf(MonitorListParams{})},
	{"/monitors/{id}/runs", reflect.TypeOf(MonitorListRunsParams{})},
	{"/monitors/{id}/events", reflect.TypeOf(MonitorListEventsParams{})},
}

// goUnion describes a Go type that decodes a discriminated OpenAPI oneOf.
type goUnion struct {
	tag      string
	variants map[string]reflect.Type
}

var goUnions = map[reflect.Type]goUnion{
	reflect.TypeOf(BusinessEntity{}): {tag: "type", variants: map[string]reflect.Type{
		"company": reflect.TypeOf(CompanyEntity{}),
		"person":  reflect.TypeOf(PersonEntity{}),
	}},
}

var rawMessageType = reflect.TypeOf(json.RawMessage(nil))

func loadContractDoc(t *testing.T) *spec.Doc {
	t.Helper()
	doc, err := spec.Load("testdata/openapi.json")
	if err != nil {
		t.Fatalf("load snapshot: %v", err)
	}
	return doc
}

func loadKnownDiffs(t *testing.T) []spec.KnownDiff {
	t.Helper()
	data, err := os.ReadFile("testdata/known_diffs.json")
	if err != nil {
		t.Fatal(err)
	}
	known, err := spec.ParseKnownDiffs(data)
	if err != nil {
		t.Fatal(err)
	}
	return known
}

func TestContract(t *testing.T) {
	doc := loadContractDoc(t)
	known := loadKnownDiffs(t)
	check := func(t *testing.T, name string, typ reflect.Type, side spec.Side, envelope bool) {
		flat, err := spec.Flatten(doc, name, side)
		if err != nil {
			t.Fatal(err)
		}
		d := &describer{side: side}
		sdk := d.object(typ, name, nil)
		problems := append(d.problems, spec.ApplyKnownDiffs(name, spec.Diff(sdk, flat, side), known)...)
		if envelope {
			problems = append(problems, checkEnvelope(doc, name, typ)...)
		}
		for _, p := range problems {
			t.Error(p)
		}
	}
	for _, c := range contractCases {
		if c.reqName != "" {
			t.Run(c.reqName, func(t *testing.T) { check(t, c.reqName, c.req, spec.Request, false) })
		}
		t.Run(c.resName, func(t *testing.T) { check(t, c.resName, c.res, spec.Response, true) })
	}
	// The webhook payload is not an API response, so it has no envelope.
	t.Run("MonitorWebhookPayload", func(t *testing.T) {
		check(t, "MonitorWebhookPayload", reflect.TypeOf(MonitorWebhookPayload{}), spec.Response, false)
	})
}

// The payload type is checked against the schema the webhook operation names.
func TestContractWebhookPayloadRef(t *testing.T) {
	if got, err := loadContractDoc(t).WebhookRequestRef("monitor.run.completed"); err != nil || got != "MonitorWebhookPayload" {
		t.Fatalf("webhook body = %q, %v", got, err)
	}
}

// TestContractQueryParams compares the url tags of each query params type with the operation's parameters.
func TestContractQueryParams(t *testing.T) {
	doc := loadContractDoc(t)
	for _, c := range queryCases {
		want, err := doc.QueryParams("get", c.path)
		if err != nil {
			t.Fatal(err)
		}
		got := []spec.QueryParam{}
		for i := 0; i < c.params.NumField(); i++ {
			f := c.params.Field(i)
			name := f.Tag.Get("url")
			if f.Type.Kind() != reflect.Ptr || name == "" {
				t.Errorf("%s.%s: query fields must be pointers with a url tag", c.params, f.Name)
				continue
			}
			if want := goFieldName(name); f.Name != want {
				t.Errorf("%s.%s: Go field is %s, want %s", c.params, name, f.Name, want)
			}
			q := spec.QueryParam{Name: name}
			switch f.Type.Elem().Kind() {
			case reflect.String:
				q.Kind = spec.KindString
			case reflect.Int:
				q.Kind = spec.KindInteger
			case reflect.Bool:
				q.Kind = spec.KindBoolean
			}
			if e, ok := f.Tag.Lookup("enum"); ok {
				q.Enum = strings.Split(e, ",")
			}
			got = append(got, q)
		}
		sort.Slice(got, func(i, j int) bool { return got[i].Name < got[j].Name })
		// Required and Bounds are value limits for spec-drift; the SDK checks the bounds itself.
		for i := range want {
			want[i].Required, want[i].Bounds = false, ""
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GET %s query:\n sdk  %+v\n spec %+v", c.path, got, want)
		}
	}
}

// TestEndpointPaths ties each compared schema pair to the path its operation is served on.
func TestEndpointPaths(t *testing.T) {
	doc := loadContractDoc(t)
	for _, c := range contractCases {
		req, res, err := doc.OperationRefs(c.httpMethod(), c.path)
		if err != nil {
			t.Errorf("%s: %v", c.path, err)
			continue
		}
		if req != c.reqName || res != c.resName {
			t.Errorf("%s %s: snapshot refs %s / %s, test compares %s / %s", c.httpMethod(), c.path, req, res, c.reqName, c.resName)
		}
	}
}

// A known_diffs entry whose root is never compared would never be checked, so it could go stale silently.
func TestKnownDiffsRootsAreCompared(t *testing.T) {
	compared := map[string]bool{}
	for _, c := range contractCases {
		compared[c.reqName], compared[c.resName] = true, true
	}
	compared["MonitorWebhookPayload"] = true
	compared["SearchAgentResponse"], compared["SearchAgentTask"] = true, true
	known := loadKnownDiffs(t)
	if len(known) == 0 {
		t.Fatal("known_diffs.json is empty; the stale-entry check would be vacuous")
	}
	for _, k := range known {
		if root := strings.SplitN(k.Path, ".", 2)[0]; !compared[root] {
			t.Errorf("%s: root schema %s is not compared by TestContract", k.Path, root)
		}
	}
}

// The union registry must agree with BusinessEntity.UnmarshalJSON, or the contract compares the wrong variants.
func TestUnionRegistryMatchesDecoder(t *testing.T) {
	for typ, u := range goUnions {
		var variantFields []string
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Type.Kind() == reflect.Ptr && f.Type.Elem().Kind() == reflect.Struct {
				variantFields = append(variantFields, f.Name)
			}
		}
		if len(variantFields) != len(u.variants) {
			t.Errorf("%s has variant fields %v, registry lists %d variants", typ, variantFields, len(u.variants))
		}
		for tagValue, vt := range u.variants {
			v := reflect.New(typ)
			body := fmt.Sprintf(`{%q:%q}`, u.tag, tagValue)
			if err := json.Unmarshal([]byte(body), v.Interface()); err != nil {
				t.Fatalf("%s: decode %s: %v", typ, body, err)
			}
			for _, name := range variantFields {
				f := v.Elem().FieldByName(name)
				if set, want := !f.IsNil(), f.Type().Elem() == vt; set != want {
					t.Errorf("%s: decoding %s set %s = %v, want %v", typ, body, name, set, want)
				}
			}
		}
	}
}

// describer turns a Go type into the flattened form, enforcing the SDK's field-shape rules on the way.
type describer struct {
	side     spec.Side
	problems []string
}

func (d *describer) fail(path, format string, args ...any) {
	d.problems = append(d.problems, path+": "+fmt.Sprintf(format, args...))
}

func (d *describer) object(t reflect.Type, path string, stack []reflect.Type) *spec.Object {
	for _, s := range stack {
		if s == t {
			d.fail(path, "type cycle through %s", t)
			return &spec.Object{Properties: map[string]*spec.Schema{}}
		}
	}
	stack = append(stack[:len(stack):len(stack)], t)
	obj := &spec.Object{Properties: map[string]*spec.Schema{}}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag, hasTag := f.Tag.Lookup("json")
		name, opts, _ := strings.Cut(tag, ",")
		if !hasTag || name == "" || name == "-" || f.Anonymous {
			d.fail(path+"."+f.Name, "exported field needs an explicit json name")
			continue
		}
		p := path + "." + name
		if _, dup := obj.Properties[name]; dup {
			d.fail(p, "json name used twice")
		}
		if want := goFieldName(name); f.Name != want {
			d.fail(p, "Go field is %s, want %s", f.Name, want)
		}
		omitempty := hasOption(opts, "omitempty")
		if elem, ok := nullableElem(f.Type); ok {
			// Nullable fields are left out when unset by the MarshalJSON of the struct holding them.
			if d.side == spec.Response {
				d.fail(p, "Nullable is for request fields only")
			}
			if !hasMarshalJSON(t) {
				d.fail(p, "struct with Nullable fields needs a MarshalJSON that leaves unset ones out")
			}
			enum, hasEnum := f.Tag.Lookup("enum")
			s := d.schema(elem, p, enum, hasEnum, stack)
			s.Nullable = true
			obj.Properties[name] = s
			continue
		}
		if d.side == spec.Request {
			// A slice without omitempty is a required array; a forgotten omitempty on an
			// optional slice then shows up as a required mismatch against the spec.
			switch k := f.Type.Kind(); {
			case k == reflect.Ptr && !omitempty:
				d.fail(p, "optional request field needs omitempty")
			case (k == reflect.Slice || k == reflect.Map) && !omitempty:
				obj.Required = append(obj.Required, name)
			case k != reflect.Ptr && k != reflect.Slice && k != reflect.Map && omitempty:
				d.fail(p, "optional request field must be a pointer, a slice or a map")
			case k != reflect.Ptr && k != reflect.Slice && k != reflect.Map:
				obj.Required = append(obj.Required, name)
			}
		}
		enum, hasEnum := f.Tag.Lookup("enum")
		obj.Properties[name] = d.schema(f.Type, p, enum, hasEnum, stack)
	}
	sort.Strings(obj.Required)
	// An options struct without fields can only send {}, like a spec object without properties. In a
	// response it would drop the data, so there it stays a mismatch.
	obj.FreeForm = d.side == spec.Request && t.NumField() == 0
	return obj
}

func (d *describer) schema(t reflect.Type, path, enum string, hasEnum bool, stack []reflect.Type) *spec.Schema {
	if t == rawMessageType {
		d.noEnum(path, hasEnum)
		return &spec.Schema{Kind: spec.KindRaw, Nullable: true}
	}
	nullable := false
	if t.Kind() == reflect.Ptr {
		nullable, t = true, t.Elem()
	}
	if u, ok := goUnions[t]; ok {
		d.noEnum(path, hasEnum)
		s := &spec.Schema{Kind: spec.KindUnion, Nullable: nullable, Tag: u.tag, Variants: map[string]*spec.Object{}}
		for v, vt := range u.variants {
			s.Variants[v] = d.object(vt, path+"{"+v+"}", stack)
		}
		return s
	}
	s := &spec.Schema{Nullable: nullable}
	switch t.Kind() {
	case reflect.String:
		s.Kind = spec.KindString
		if hasEnum {
			if d.side == spec.Response {
				d.fail(path, "response fields must not carry an enum tag")
			} else {
				s.Enum = strings.Split(enum, ",")
			}
		}
		return s
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		s.Kind = spec.KindInteger
	case reflect.Float32, reflect.Float64:
		s.Kind = spec.KindNumber
	case reflect.Bool:
		s.Kind = spec.KindBoolean
	case reflect.Slice:
		// An enum tag on a slice lists the allowed item values.
		return &spec.Schema{Kind: spec.KindArray, Nullable: true, Items: d.schema(t.Elem(), path+"[]", enum, hasEnum, stack)}
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			d.fail(path, "map keys must be strings")
		}
		// map[string]any is a free-form object; a map with typed values is a typed map.
		if t.Elem().Kind() == reflect.Interface {
			s.Kind, s.Nullable, s.Object = spec.KindObject, true, &spec.Object{FreeForm: true}
		} else {
			s.Kind, s.Nullable, s.Values = spec.KindMap, true, d.schema(t.Elem(), path+"{*}", "", false, stack)
		}
	case reflect.Struct:
		s.Kind, s.Object = spec.KindObject, d.object(t, path, stack)
	default:
		d.fail(path, "unsupported Go type %s", t)
		s.Kind = spec.KindRaw
	}
	if hasEnum {
		d.fail(path, "enum tag on a %s field", t)
	}
	return s
}

// nullableElem reports the type a Nullable[T] carries.
func nullableElem(t reflect.Type) (reflect.Type, bool) {
	if t.Kind() != reflect.Struct {
		return nil, false
	}
	n, ok := reflect.Zero(t).Interface().(interface{ nullableElem() reflect.Type })
	if !ok {
		return nil, false
	}
	return n.nullableElem(), true
}

func hasMarshalJSON(t reflect.Type) bool {
	_, ok := t.MethodByName("MarshalJSON")
	return ok
}

func (d *describer) noEnum(path string, hasEnum bool) {
	if hasEnum {
		d.fail(path, "enum tag on a field that is not a string")
	}
}

func hasOption(opts, want string) bool {
	for _, o := range strings.Split(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

// goNames are the json name parts that are not simply capitalised in Go field names.
var goNames = map[string]string{"id": "ID", "url": "URL", "urls": "URLs", "hq": "HQ", "cik": "CIK", "linkedin": "LinkedIn", "fps": "FPS", "html": "HTML"}

func goFieldName(jsonName string) string {
	var b strings.Builder
	for _, part := range strings.Split(jsonName, "_") {
		if n, ok := goNames[part]; ok {
			b.WriteString(n)
		} else if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// checkEnvelope enforces the fixed envelope every response type shares.
func checkEnvelope(doc *spec.Doc, name string, typ reflect.Type) []string {
	var out []string
	want := []struct {
		field, tag string
		typ        reflect.Type
		ref        string
	}{
		{"Code", "code,omitempty", rawMessageType, ""},
		{"Msg", "msg,omitempty", reflect.TypeOf((*string)(nil)), ""},
		{"RequestID", "request_id", reflect.TypeOf(""), ""},
		{"Data", "data,omitempty", nil, "data"},
		{"Meta", "meta,omitempty", nil, "meta"},
	}
	for _, w := range want {
		f, ok := typ.FieldByName(w.field)
		if !ok {
			if w.ref == "" || doc.HasProperty(name, w.ref) {
				out = append(out, fmt.Sprintf("%s: envelope field %s missing", name, w.field))
			}
			continue
		}
		if got := f.Tag.Get("json"); got != w.tag {
			out = append(out, fmt.Sprintf("%s.%s: json tag %q, want %q", name, w.field, got, w.tag))
		}
		if w.ref == "" {
			if f.Type != w.typ {
				out = append(out, fmt.Sprintf("%s.%s: type %s, want %s", name, w.field, f.Type, w.typ))
			}
			continue
		}
		// Monitor responses have no meta, and some declare data inline instead of by $ref.
		if !doc.HasProperty(name, w.ref) {
			out = append(out, fmt.Sprintf("%s.%s: the spec has no %q", name, w.field, w.ref))
			continue
		}
		ref, err := doc.PropertyRef(name, w.ref)
		if err != nil {
			if f.Type.Kind() != reflect.Ptr || f.Type.Elem().Kind() != reflect.Struct {
				out = append(out, fmt.Sprintf("%s.%s: type %s, want a pointer to a struct", name, w.field, f.Type))
			}
			continue
		}
		if f.Type.Kind() != reflect.Ptr || f.Type.Elem().Name() != ref {
			out = append(out, fmt.Sprintf("%s.%s: type %s, want *%s", name, w.field, f.Type, ref))
		}
	}
	if f, ok := typ.FieldByName("raw"); !ok || f.Type != reflect.TypeOf([]byte(nil)) {
		out = append(out, fmt.Sprintf("%s: unexported raw []byte field missing", name))
	}
	m, ok := reflect.PointerTo(typ).MethodByName("RawJSON")
	if !ok || m.Type.NumIn() != 1 || m.Type.NumOut() != 1 || m.Type.Out(0) != reflect.TypeOf([]byte(nil)) {
		out = append(out, fmt.Sprintf("%s: RawJSON() []byte missing", name))
	}
	return out
}

// The describer's shape rules are guards; prove each one reports.
func TestDescriberShapeRules(t *testing.T) {
	type badReq struct {
		Query     string  `json:"query,omitempty"`
		Count     *int    `json:"count"`
		Mode      *int    `json:"mode,omitempty" enum:"a,b"`
		WrongName *string `json:"right_name,omitempty"`
		NoTag     *string
		Tags      []string `json:"tags,omitempty" enum:"x,y"`
		Inputs    []string `json:"inputs"`
	}
	type badRes struct {
		Status string `json:"status,omitempty" enum:"open"`
	}
	cases := []struct {
		typ  reflect.Type
		side spec.Side
		want []string
	}{
		{reflect.TypeOf(badReq{}), spec.Request, []string{
			"R.query: optional request field must be a pointer, a slice or a map",
			"R.count: optional request field needs omitempty",
			"R.mode: enum tag on a int field",
			"R.right_name: Go field is WrongName, want RightName",
			"R.NoTag: exported field needs an explicit json name",
		}},
		{reflect.TypeOf(badRes{}), spec.Response, []string{"R.status: response fields must not carry an enum tag"}},
	}
	for _, c := range cases {
		d := &describer{side: c.side}
		obj := d.object(c.typ, "R", nil)
		sort.Strings(d.problems)
		sort.Strings(c.want)
		if !reflect.DeepEqual(d.problems, c.want) {
			t.Errorf("%s problems:\n got %q\nwant %q", c.typ, d.problems, c.want)
		}
		if c.side == spec.Request {
			if got := obj.Properties["tags"].Items.Enum; !reflect.DeepEqual(got, []string{"x", "y"}) {
				t.Errorf("slice enum tag went to items as %v", got)
			}
			if !reflect.DeepEqual(obj.Required, []string{"inputs"}) {
				t.Errorf("required = %v, want only the slice without omitempty", obj.Required)
			}
		}
	}
	if got := goFieldName("linkedin_url"); got != "LinkedInURL" {
		t.Errorf("goFieldName(linkedin_url) = %s", got)
	}
	if got := goFieldName("successful_urls"); got != "SuccessfulURLs" {
		t.Errorf("goFieldName(successful_urls) = %s", got)
	}
}

// An options struct without fields stands for a request object without properties, and only for that.
func TestEmptyStructMatchesOnlyARequestObjectWithoutProperties(t *testing.T) {
	type empty struct{}
	type holder struct {
		M *empty `json:"m,omitempty"`
	}
	bare := `{"type":"object"}`
	typed := `{"type":"object","properties":{"a":{"type":"string"}}}`
	for _, tc := range []struct {
		name, schema string
		side         spec.Side
		match        bool
	}{
		{"request without properties", bare, spec.Request, true},
		{"request with properties", typed, spec.Request, false},
		{"response without properties", bare, spec.Response, false},
	} {
		doc, err := spec.Parse([]byte(`{"components":{"schemas":{"X":{"type":"object","properties":{"m":` + tc.schema + `}}}}}`))
		if err != nil {
			t.Fatal(err)
		}
		flat, err := spec.Flatten(doc, "X", tc.side)
		if err != nil {
			t.Fatal(err)
		}
		d := &describer{side: tc.side}
		if diff := spec.Diff(d.object(reflect.TypeOf(holder{}), "X", nil), flat, tc.side); (len(diff) == 0) != tc.match {
			t.Errorf("%s: diff %q, want match %v", tc.name, diff, tc.match)
		}
	}
}

// Every SDK method must be covered by contractCases, and nothing else may be listed there.
func TestContractCoversEverySDKMethod(t *testing.T) {
	// Counts the methods of every service on Client, so a new service cannot be left out.
	n := 0
	for ct, i := reflect.TypeOf(Client{}), 0; i < ct.NumField(); i++ {
		n += ct.Field(i).Type.NumMethod()
	}
	if n != len(endpointCalls) {
		t.Fatalf("SDK has %d methods but endpointCalls lists %d; add the new method to both tables", n, len(endpointCalls))
	}
	rec := newRecorder(t)
	c := newTestClient(t, rec.URL)
	called := map[string]bool{}
	for _, ep := range endpointCalls {
		if err := ep.call(c); err != nil {
			t.Fatalf("%s: %v", ep.path, err)
		}
	}
	for _, r := range rec.requests() {
		called[strings.ToLower(r.method)+" "+r.path] = true
	}
	listed := map[string]bool{}
	for _, cc := range contractCases {
		listed[cc.httpMethod()+" "+cc.calledPath()] = true
	}
	// Compared by TestContractSearchAgent.
	listed["post /v1/agent"], listed["get /v1/agent/agent-1"] = true, true
	if !reflect.DeepEqual(called, listed) {
		t.Fatalf("paths the SDK calls %v differ from contractCases %v", called, listed)
	}
}

// The Search Agent request has a oneOf (message content) that spec.Flatten refuses in a request, so
// its fields, required lists and enums are compared directly.
// Its responses carry no code, msg or data, so they are compared without the envelope check.
func TestContractSearchAgent(t *testing.T) {
	doc := loadContractDoc(t)
	known := loadKnownDiffs(t)
	for name, typ := range map[string]reflect.Type{
		"SearchAgentResponse": reflect.TypeOf(SearchAgentResponse{}),
		"SearchAgentTask":     reflect.TypeOf(SearchAgentTask{}),
	} {
		flat, err := spec.Flatten(doc, name, spec.Response)
		if err != nil {
			t.Fatal(err)
		}
		d := &describer{side: spec.Response}
		sdk := d.object(typ, name, nil)
		for _, p := range append(d.problems, spec.ApplyKnownDiffs(name, spec.Diff(sdk, flat, spec.Response), known)...) {
			t.Error(p)
		}
	}

	data, err := os.ReadFile("testdata/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	type field struct {
		Required bool
		Enum     []string
	}
	sdkFields := func(typ reflect.Type) map[string]field {
		out := map[string]field{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			var enum []string
			if e, ok := f.Tag.Lookup("enum"); ok {
				enum = strings.Split(e, ",")
			}
			out[name] = field{Required: !hasOption(opts, "omitempty"), Enum: enum}
		}
		return out
	}
	specFields := func(schema string, skip string) map[string]field {
		s := raw.Components.Schemas[schema]
		out := map[string]field{}
		for name, p := range s.Properties {
			if name == skip {
				continue
			}
			var prop struct {
				Enum []string `json:"enum"`
			}
			if err := json.Unmarshal(p, &prop); err != nil {
				t.Fatal(err)
			}
			out[name] = field{Required: slices.Contains(s.Required, name), Enum: prop.Enum}
		}
		return out
	}
	for _, c := range []struct {
		schema, skip string
		typ          reflect.Type
	}{
		{"SearchAgentRequest", "stream", reflect.TypeOf(SearchAgentCreateParams{})},
		{"SearchAgentMessage", "", reflect.TypeOf(SearchAgentMessage{})},
		{"SearchAgentTextContentBlock", "", reflect.TypeOf(SearchAgentTextContentBlock{})},
		{"SearchAgentResponseFormat", "", reflect.TypeOf(SearchAgentResponseFormat{})},
	} {
		if got, want := sdkFields(c.typ), specFields(c.schema, c.skip); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n sdk  %+v\n spec %+v", c.schema, got, want)
		}
	}
	// SearchAgentCreateParams.validate accepts exactly these content shapes.
	want := `{"oneOf":[{"type":"string"},{"items":{"$ref":"#/components/schemas/SearchAgentTextContentBlock"},"type":"array"}]}`
	var content map[string]any
	if err := json.Unmarshal(raw.Components.Schemas["SearchAgentMessage"].Properties["content"], &content); err != nil {
		t.Fatal(err)
	}
	delete(content, "description")
	if got, _ := json.Marshal(content); string(got) != want {
		t.Errorf("SearchAgentMessage.content = %s, want %s", got, want)
	}

	var post struct {
		RequestBody struct {
			Content map[string]struct {
				Schema struct {
					Ref string `json:"$ref"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"requestBody"`
		Responses map[string]struct {
			Content map[string]struct {
				Schema struct {
					OneOf []struct {
						Ref string `json:"$ref"`
					} `json:"oneOf"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	}
	if err := json.Unmarshal(raw.Paths["/v1/agent"]["post"], &post); err != nil {
		t.Fatal(err)
	}
	if got := post.RequestBody.Content["application/json"].Schema.Ref; got != "#/components/schemas/SearchAgentRequest" {
		t.Errorf("POST /v1/agent request ref = %s", got)
	}
	refs := []string{}
	for _, o := range post.Responses["200"].Content["application/json"].Schema.OneOf {
		refs = append(refs, o.Ref)
	}
	if !slices.Contains(refs, "#/components/schemas/SearchAgentResponse") {
		t.Errorf("POST /v1/agent 200 oneOf = %v, want SearchAgentResponse among them", refs)
	}
	if req, res, err := doc.OperationRefs("get", "/v1/agent/{task_id}"); err != nil || req != "" || res != "SearchAgentTask" {
		t.Errorf("GET /v1/agent/{task_id} refs = %q, %q, %v", req, res, err)
	}
}
