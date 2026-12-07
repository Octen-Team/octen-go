package octen

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	monitorMaxURLs        = 10
	monitorMaxURLBytes    = 2048
	monitorMaxQuery       = 500
	monitorMaxName        = 256
	monitorMaxCondition   = 1000
	monitorMaxFields      = 20
	monitorMaxFieldName   = 64
	monitorMaxMetadata    = 8
	monitorMaxMetadataKey = 16
	monitorMaxMetadataVal = 512
	monitorMaxEmails      = 5
)

// WebhookSecret is a webhook signing secret. It prints masked with fmt so it does not end up in
// logs; convert it with string() to use it, and JSON encoding keeps the full value.
type WebhookSecret string

// String returns the secret masked.
func (s WebhookSecret) String() string {
	if s == "" {
		return ""
	}
	return "octen_whsec_***"
}

// GoString returns the secret masked, for the %#v verb.
func (s WebhookSecret) GoString() string { return strconv.Quote(s.String()) }

// Format masks the secret for every verb, also those fmt does not route through String.
func (s WebhookSecret) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, s.GoString())
		return
	}
	_, _ = io.WriteString(f, s.String())
}

// MonitorOutputSchemaField is a field to extract from each result or page.
type MonitorOutputSchemaField struct {
	FieldName string  `json:"field_name"`
	FieldType string  `json:"field_type" enum:"string,number,boolean"`
	FieldDesc *string `json:"field_desc,omitempty"`
}

// MonitorHighlightOptions sets the highlights returned with each topic result.
type MonitorHighlightOptions struct {
	Enable    *bool `json:"enable,omitempty"`
	MaxTokens *int  `json:"max_tokens,omitempty"`
}

// MonitorTopicOptions is what a topic monitor searches for.
type MonitorTopicOptions struct {
	Query          string                     `json:"query"`
	IncludeDomains []string                   `json:"include_domains,omitempty"`
	ExcludeDomains []string                   `json:"exclude_domains,omitempty"`
	Highlight      *MonitorHighlightOptions   `json:"highlight,omitempty"`
	FullContent    *FullContentOptions        `json:"full_content,omitempty"`
	IncludeImages  *bool                      `json:"include_images,omitempty"`
	OutputSchema   []MonitorOutputSchemaField `json:"output_schema,omitempty"`
}

// MonitorPageOptions lists the 1 to 10 http(s) pages a page monitor watches.
type MonitorPageOptions struct {
	URLs         []string                   `json:"urls"`
	OutputSchema []MonitorOutputSchemaField `json:"output_schema,omitempty"`
}

// MonitorSchedule sets how often a monitor runs: Interval (such as "1d") or Cron, not both.
type MonitorSchedule struct {
	Interval *string `json:"interval,omitempty"`
	Cron     *string `json:"cron,omitempty"`
	Timezone *string `json:"timezone,omitempty"`
}

// MonitorWebhookParams sets the https URL that receives a signed POST after each run with events.
type MonitorWebhookParams struct {
	URL string `json:"url"`
}

// MonitorEmailParams lists the 1 to 5 addresses that receive notifications.
type MonitorEmailParams struct {
	To []string `json:"to"`
}

// MonitorCreateParams is the request body of Create. Type is "topic" (set Topic) or "page" (set Page).
type MonitorCreateParams struct {
	Type      string                `json:"type" enum:"topic,page"`
	Topic     *MonitorTopicOptions  `json:"topic,omitempty"`
	Page      *MonitorPageOptions   `json:"page,omitempty"`
	Name      *string               `json:"name,omitempty"`
	Condition *string               `json:"condition,omitempty"`
	Schedule  *MonitorSchedule      `json:"schedule,omitempty"`
	Webhook   *MonitorWebhookParams `json:"webhook,omitempty"`
	Email     *MonitorEmailParams   `json:"email,omitempty"`
	Metadata  map[string]string     `json:"metadata,omitempty"`
}

func (p MonitorCreateParams) validate() error {
	if p.Type != "topic" && p.Type != "page" {
		return monitorInvalid("type", `type must be "topic" or "page".`)
	}
	if p.Type == "topic" && p.Topic == nil {
		return monitorInvalid("topic", `topic is required when type is "topic".`)
	}
	if p.Type == "page" && p.Page == nil {
		return monitorInvalid("page", `page is required when type is "page".`)
	}
	if p.Topic != nil {
		if err := checkMonitorQuery(p.Topic.Query); err != nil {
			return err
		}
		if err := checkOutputSchema("topic.output_schema", p.Topic.OutputSchema); err != nil {
			return err
		}
	}
	if p.Page != nil {
		if err := checkMonitorURLs(p.Page.URLs); err != nil {
			return err
		}
		if err := checkOutputSchema("page.output_schema", p.Page.OutputSchema); err != nil {
			return err
		}
	}
	if s := p.Schedule; s != nil && s.Interval != nil && s.Cron != nil {
		return monitorInvalid("schedule", "schedule takes either interval or cron, not both.")
	}
	if p.Webhook != nil {
		if err := checkMonitorURL("webhook.url", p.Webhook.URL, true); err != nil {
			return err
		}
	}
	if p.Email != nil {
		if err := checkEmails(p.Email.To); err != nil {
			return err
		}
	}
	return checkMonitorCommon(p.Name, p.Condition, p.Metadata)
}

// MonitorTopicUpdate changes the search of a topic monitor. Query can't be cleared; Null on any
// other field restores its default.
type MonitorTopicUpdate struct {
	Query          *string                              `json:"query,omitempty"`
	IncludeDomains Nullable[[]string]                   `json:"include_domains"`
	ExcludeDomains Nullable[[]string]                   `json:"exclude_domains"`
	Highlight      Nullable[MonitorHighlightOptions]    `json:"highlight"`
	FullContent    Nullable[FullContentOptions]         `json:"full_content"`
	IncludeImages  Nullable[bool]                       `json:"include_images"`
	OutputSchema   Nullable[[]MonitorOutputSchemaField] `json:"output_schema"`
}

// MarshalJSON leaves out the fields that were not set.
func (p MonitorTopicUpdate) MarshalJSON() ([]byte, error) { return marshalObject(p) }

// UnmarshalJSON decodes into a fresh value, so a field absent from b is unset even when p is
// reused; otherwise a change from an earlier patch, such as include_images, would be sent again.
func (p *MonitorTopicUpdate) UnmarshalJSON(b []byte) error {
	type plain MonitorTopicUpdate
	var fresh plain
	if err := json.Unmarshal(b, &fresh); err != nil {
		return err
	}
	*p = MonitorTopicUpdate(fresh)
	return nil
}

// MonitorPageUpdate changes a page monitor; URLs replaces the whole list. OutputSchema also
// replaces the list: Value with an empty slice removes every field.
type MonitorPageUpdate struct {
	URLs         []string                             `json:"urls,omitempty"`
	OutputSchema Nullable[[]MonitorOutputSchemaField] `json:"output_schema"`
}

// MarshalJSON leaves out the fields that were not set.
func (p MonitorPageUpdate) MarshalJSON() ([]byte, error) { return marshalObject(p) }

// UnmarshalJSON decodes into a fresh value, so a field absent from b is unset even when p is
// reused; otherwise a change from an earlier patch, such as output_schema, would be sent again.
func (p *MonitorPageUpdate) UnmarshalJSON(b []byte) error {
	type plain MonitorPageUpdate
	var fresh plain
	if err := json.Unmarshal(b, &fresh); err != nil {
		return err
	}
	*p = MonitorPageUpdate(fresh)
	return nil
}

// MonitorWebhookUpdate sets the webhook URL, or with RotateSecret alone a new signing secret. The
// response carries a secret only when the call adds a webhook or rotates the secret, never when it
// only changes the URL of an existing one, so keep the stored secret in that case.
type MonitorWebhookUpdate struct {
	URL          *string `json:"url,omitempty"`
	RotateSecret *bool   `json:"rotate_secret,omitempty"`
}

// MonitorUpdateParams is the request body of Update; only the fields you set are sent. Status is
// "active" or "paused". Null clears Condition, Webhook, Email or Metadata; Null or "" for Name
// regenerates it from the updated settings. Type can't be changed: the current type has no effect,
// a different one returns 400100.
type MonitorUpdateParams struct {
	Status    *string                        `json:"status,omitempty" enum:"active,paused"`
	Name      Nullable[string]               `json:"name"`
	Type      *string                        `json:"type,omitempty"`
	Condition Nullable[string]               `json:"condition"`
	Topic     *MonitorTopicUpdate            `json:"topic,omitempty"`
	Page      *MonitorPageUpdate             `json:"page,omitempty"`
	Schedule  *MonitorSchedule               `json:"schedule,omitempty"`
	Webhook   Nullable[MonitorWebhookUpdate] `json:"webhook"`
	Email     Nullable[MonitorEmailParams]   `json:"email"`
	Metadata  Nullable[map[string]string]    `json:"metadata"`
}

// MarshalJSON leaves out the fields that were not set.
func (p MonitorUpdateParams) MarshalJSON() ([]byte, error) { return marshalObject(p) }

// UnmarshalJSON decodes into a fresh value, so a field absent from b is unset even when p is
// reused; otherwise a change from an earlier patch, such as rotate_secret, would be sent again.
func (p *MonitorUpdateParams) UnmarshalJSON(b []byte) error {
	type plain MonitorUpdateParams
	var fresh plain
	if err := json.Unmarshal(b, &fresh); err != nil {
		return err
	}
	*p = MonitorUpdateParams(fresh)
	return nil
}

func (p MonitorUpdateParams) validate() error {
	if p.Status != nil && *p.Status != "active" && *p.Status != "paused" {
		return monitorInvalid("status", `status must be "active" or "paused".`)
	}
	if t := p.Topic; t != nil {
		if t.Query != nil {
			if err := checkMonitorQuery(*t.Query); err != nil {
				return err
			}
		}
		if fields, ok := t.OutputSchema.Get(); ok {
			if err := checkOutputSchema("topic.output_schema", fields); err != nil {
				return err
			}
		}
	}
	if pg := p.Page; pg != nil {
		if pg.URLs != nil {
			if err := checkMonitorURLs(pg.URLs); err != nil {
				return err
			}
		}
		if fields, ok := pg.OutputSchema.Get(); ok {
			if err := checkOutputSchema("page.output_schema", fields); err != nil {
				return err
			}
		}
	}
	if s := p.Schedule; s != nil {
		if s.Interval != nil && s.Cron != nil {
			return monitorInvalid("schedule", "schedule takes either interval or cron, not both.")
		}
		if isBlank(s.Interval) && isBlank(s.Cron) {
			return monitorInvalid("schedule", "schedule needs a non-blank interval or cron.")
		}
	}
	if w, ok := p.Webhook.Get(); ok && w.URL != nil {
		if err := checkMonitorURL("webhook.url", *w.URL, true); err != nil {
			return err
		}
	}
	if e, ok := p.Email.Get(); ok {
		if err := checkEmails(e.To); err != nil {
			return err
		}
	}
	var name, condition *string
	if n, ok := p.Name.Get(); ok {
		name = &n
	}
	if c, ok := p.Condition.Get(); ok {
		condition = &c
	}
	metadata, _ := p.Metadata.Get()
	return checkMonitorCommon(name, condition, metadata)
}

// MonitorListParams filters List. Use Cursor from the previous page's NextCursor, or PageNo, not both.
type MonitorListParams struct {
	Status *string `url:"status" enum:"active,paused"`
	Limit  *int    `url:"limit"`
	Cursor *string `url:"cursor"`
	Name   *string `url:"name"`
	PageNo *int    `url:"page_no"`
}

func (p MonitorListParams) query() (url.Values, error) {
	if err := checkMonitorLimit(p.Limit, 100); err != nil {
		return nil, err
	}
	if p.PageNo != nil && (*p.PageNo < 1 || *p.PageNo > 10000) {
		return nil, monitorInvalid("page_no", "page_no must be from 1 to 10000.")
	}
	if p.PageNo != nil && p.Cursor != nil {
		return nil, monitorInvalid("page_no", "page_no can't be combined with cursor.")
	}
	return encodeQuery(p), nil
}

// MonitorListRunsParams filters ListRuns. Status is queued, processing, completed, skipped or
// failed; OrderBy is time_desc (the default) or time_asc. OnlyChanged keeps runs with changes
// (items_changed > 0), OnlyNotified runs that generated events (items_notified > 0).
type MonitorListRunsParams struct {
	Status       *string `url:"status" enum:"queued,processing,completed,skipped,failed"`
	OrderBy      *string `url:"order_by" enum:"time_desc,time_asc"`
	OnlyChanged  *bool   `url:"only_changed"`
	OnlyNotified *bool   `url:"only_notified"`
	Limit        *int    `url:"limit"`
	Cursor       *string `url:"cursor"`
}

func (p MonitorListRunsParams) query() (url.Values, error) {
	if err := checkMonitorLimit(p.Limit, 100); err != nil {
		return nil, err
	}
	return encodeQuery(p), nil
}

// MonitorListEventsParams filters ListEvents; Limit is 1 to 20.
type MonitorListEventsParams struct {
	RunID   *string `url:"run_id"`
	OrderBy *string `url:"order_by" enum:"time_desc,time_asc"`
	Limit   *int    `url:"limit"`
	Cursor  *string `url:"cursor"`
}

func (p MonitorListEventsParams) query() (url.Values, error) {
	if err := checkMonitorLimit(p.Limit, 20); err != nil {
		return nil, err
	}
	return encodeQuery(p), nil
}

func monitorInvalid(field, msg string) error { return &ValidationError{Field: field, Message: msg} }

func checkMonitorQuery(q string) error {
	if strings.TrimSpace(q) == "" {
		return monitorInvalid("topic.query", "topic.query must be a non-blank string.")
	}
	if utf8.RuneCountInString(q) > monitorMaxQuery {
		return monitorInvalid("topic.query", "topic.query must be at most 500 characters.")
	}
	return nil
}

func checkMonitorURLs(urls []string) error {
	if len(urls) < 1 || len(urls) > monitorMaxURLs {
		return monitorInvalid("page.urls", "page.urls must have 1 to 10 URLs.")
	}
	for i, u := range urls {
		if err := checkMonitorURL("page.urls["+strconv.Itoa(i)+"]", u, false); err != nil {
			return err
		}
	}
	return nil
}

// checkMonitorURL counts UTF-8 bytes as the spec states for page URLs; the server rejects any
// raw non-ASCII webhook URL, so the same count is never stricter there.
func checkMonitorURL(field, value string, httpsOnly bool) error {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return monitorInvalid(field, field+" must not contain control characters.")
		}
	}
	lower := strings.ToLower(value)
	if !strings.HasPrefix(lower, "https://") && (httpsOnly || !strings.HasPrefix(lower, "http://")) {
		if httpsOnly {
			return monitorInvalid(field, field+" must be an https URL.")
		}
		return monitorInvalid(field, field+" must be an http or https URL.")
	}
	if len(value) > monitorMaxURLBytes {
		return monitorInvalid(field, field+" must be at most 2048 bytes.")
	}
	if u, err := url.Parse(value); err != nil || u.Hostname() == "" {
		return monitorInvalid(field, field+" must be a valid URL with a host.")
	}
	return nil
}

func checkOutputSchema(field string, fields []MonitorOutputSchemaField) error {
	if len(fields) > monitorMaxFields {
		return monitorInvalid(field, field+" must have at most 20 fields.")
	}
	for i, f := range fields {
		p := field + "[" + strconv.Itoa(i) + "]"
		if strings.TrimSpace(f.FieldName) == "" || utf8.RuneCountInString(f.FieldName) > monitorMaxFieldName {
			return monitorInvalid(p+".field_name", p+".field_name must be a non-blank string of at most 64 characters.")
		}
		if f.FieldType != "string" && f.FieldType != "number" && f.FieldType != "boolean" {
			return monitorInvalid(p+".field_type", p+`.field_type must be "string", "number" or "boolean".`)
		}
		if f.FieldDesc != nil && utf8.RuneCountInString(*f.FieldDesc) > 500 {
			return monitorInvalid(p+".field_desc", p+".field_desc must be at most 500 characters.")
		}
	}
	return nil
}

func checkEmails(to []string) error {
	if len(to) < 1 || len(to) > monitorMaxEmails {
		return monitorInvalid("email.to", "email.to must have 1 to 5 addresses.")
	}
	return nil
}

func checkMonitorCommon(name, condition *string, metadata map[string]string) error {
	if name != nil && utf8.RuneCountInString(*name) > monitorMaxName {
		return monitorInvalid("name", "name must be at most 256 characters.")
	}
	if condition != nil && utf8.RuneCountInString(*condition) > monitorMaxCondition {
		return monitorInvalid("condition", "condition must be at most 1000 characters.")
	}
	if len(metadata) > monitorMaxMetadata {
		return monitorInvalid("metadata", "metadata must have at most 8 pairs.")
	}
	for k, v := range metadata {
		if utf8.RuneCountInString(k) > monitorMaxMetadataKey {
			return monitorInvalid("metadata", "metadata keys must be at most 16 characters.")
		}
		if utf8.RuneCountInString(v) > monitorMaxMetadataVal {
			return monitorInvalid("metadata", "metadata values must be at most 512 characters.")
		}
	}
	return nil
}

func checkMonitorLimit(limit *int, max int) error {
	if limit != nil && (*limit < 1 || *limit > max) {
		return monitorInvalid("limit", "limit must be from 1 to "+strconv.Itoa(max)+".")
	}
	return nil
}
