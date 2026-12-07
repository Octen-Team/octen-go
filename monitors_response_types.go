package octen

import (
	"encoding/json"
	"fmt"
	"io"
)

// MonitorCreateResponse is the response of MonitorsService.Create.
type MonitorCreateResponse struct {
	Code      json.RawMessage    `json:"code,omitempty"`
	Msg       *string            `json:"msg,omitempty"`
	RequestID string             `json:"request_id"`
	Data      *MonitorCreateData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorCreateResponse) RawJSON() []byte { return r.raw }

func (r *MonitorCreateResponse) setRaw(b []byte) { r.raw = b }

// String and GoString leave out the raw body, which holds an unmasked webhook secret.
func (r MonitorCreateResponse) String() string {
	type plain MonitorCreateResponse
	r.raw = nil
	return fmt.Sprintf("%+v", plain(r))
}

// GoString is String for the %#v verb.
func (r MonitorCreateResponse) GoString() string {
	type plain MonitorCreateResponse
	r.raw = nil
	return fmt.Sprintf("%#v", plain(r))
}

// Format prints String (GoString for %#v) for every verb, so no verb prints the raw body.
func (r MonitorCreateResponse) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, r.GoString())
		return
	}
	_, _ = io.WriteString(f, r.String())
}

// MonitorCreateData is the monitor created by Create; FirstRunID is the run started right away.
type MonitorCreateData struct {
	MonitorID       string                  `json:"monitor_id,omitempty"`
	Name            string                  `json:"name,omitempty"`
	Type            string                  `json:"type,omitempty"`
	Topic           *MonitorTopicConfig     `json:"topic,omitempty"`
	Page            *MonitorPageConfig      `json:"page,omitempty"`
	Condition       *string                 `json:"condition,omitempty"`
	Schedule        *MonitorScheduleConfig  `json:"schedule,omitempty"`
	Webhook         *MonitorWebhookSettings `json:"webhook,omitempty"`
	Email           *MonitorEmailConfig     `json:"email,omitempty"`
	Metadata        map[string]string       `json:"metadata,omitempty"`
	Status          string                  `json:"status,omitempty"`
	NextRunAt       string                  `json:"next_run_at,omitempty"`
	LastNotifiedAt  *string                 `json:"last_notified_at,omitempty"`
	CreatedAt       string                  `json:"created_at,omitempty"`
	Notifications7d int                     `json:"notifications_7d,omitempty"`
	FirstRunID      string                  `json:"first_run_id,omitempty"`
}

// MonitorTopicConfig is the search settings of a topic monitor.
type MonitorTopicConfig struct {
	Query          string                         `json:"query,omitempty"`
	IncludeDomains []string                       `json:"include_domains,omitempty"`
	ExcludeDomains []string                       `json:"exclude_domains,omitempty"`
	Highlight      *MonitorTopicConfigHighlight   `json:"highlight,omitempty"`
	FullContent    *MonitorTopicConfigFullContent `json:"full_content,omitempty"`
	IncludeImages  bool                           `json:"include_images,omitempty"`
	OutputSchema   []MonitorOutputSchemaFieldInfo `json:"output_schema,omitempty"`
}

// MonitorPageConfig is the settings of a page monitor.
type MonitorPageConfig struct {
	URLs         []string                       `json:"urls,omitempty"`
	OutputSchema []MonitorOutputSchemaFieldInfo `json:"output_schema,omitempty"`
}

// MonitorScheduleConfig is how often the monitor runs.
type MonitorScheduleConfig struct {
	Interval string `json:"interval,omitempty"`
	Cron     string `json:"cron,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

// MonitorWebhookSettings is the webhook of a create or update response. Secret is set only when
// the call added a webhook or rotated its secret, and prints masked; store it right away.
type MonitorWebhookSettings struct {
	URL    string        `json:"url,omitempty"`
	Secret WebhookSecret `json:"secret,omitempty"`
}

// MonitorEmailConfig is the email notification settings.
type MonitorEmailConfig struct {
	To []string `json:"to,omitempty"`
}

// MonitorTopicConfigHighlight is the highlight settings of a topic monitor.
type MonitorTopicConfigHighlight struct {
	Enable    bool `json:"enable,omitempty"`
	MaxTokens int  `json:"max_tokens,omitempty"`
}

// MonitorTopicConfigFullContent is the full content settings of a topic monitor.
type MonitorTopicConfigFullContent struct {
	Enable    bool `json:"enable,omitempty"`
	MaxTokens int  `json:"max_tokens,omitempty"`
}

// MonitorOutputSchemaFieldInfo is one field of an output_schema as stored on the monitor.
type MonitorOutputSchemaFieldInfo struct {
	FieldName string `json:"field_name,omitempty"`
	FieldType string `json:"field_type,omitempty"`
	FieldDesc string `json:"field_desc,omitempty"`
}

// MonitorListResponse is the response of MonitorsService.List.
type MonitorListResponse struct {
	Code      json.RawMessage  `json:"code,omitempty"`
	Msg       *string          `json:"msg,omitempty"`
	RequestID string           `json:"request_id"`
	Data      *MonitorListData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorListResponse) RawJSON() []byte { return r.raw }

func (r *MonitorListResponse) setRaw(b []byte) { r.raw = b }

// MonitorListData is one page of monitors. With cursor pagination NextCursor is empty on the last
// page; with PageNo it is always empty and Total counts the matching monitors.
type MonitorListData struct {
	Monitors   []MonitorListItem `json:"monitors,omitempty"`
	NextCursor string            `json:"next_cursor,omitempty"`
	Total      int               `json:"total,omitempty"`
}

// MonitorListItem is a monitor in a List page. PauseReason, returned only when paused, is user,
// fetch_failed (after repeated failures) or insufficient_balance.
type MonitorListItem struct {
	MonitorID   string                 `json:"monitor_id,omitempty"`
	Name        string                 `json:"name,omitempty"`
	Type        string                 `json:"type,omitempty"`
	Status      string                 `json:"status,omitempty"`
	PauseReason string                 `json:"pause_reason,omitempty"`
	CreatedAt   string                 `json:"created_at,omitempty"`
	Schedule    *MonitorScheduleConfig `json:"schedule,omitempty"`
	Condition   *string                `json:"condition,omitempty"`
	Query       string                 `json:"query,omitempty"`
	URLs        []string               `json:"urls,omitempty"`
	LastRun     *MonitorLastRun        `json:"last_run,omitempty"`
}

// MonitorLastRun is the latest run.
type MonitorLastRun struct {
	RunID  string `json:"run_id,omitempty"`
	Status string `json:"status,omitempty"`
	At     string `json:"at,omitempty"`
}

// MonitorGetResponse is the response of MonitorsService.Get.
type MonitorGetResponse struct {
	Code      json.RawMessage `json:"code,omitempty"`
	Msg       *string         `json:"msg,omitempty"`
	RequestID string          `json:"request_id"`
	Data      *Monitor        `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorGetResponse) RawJSON() []byte { return r.raw }

func (r *MonitorGetResponse) setRaw(b []byte) { r.raw = b }

// Monitor is a monitor as returned by Get.
type Monitor struct {
	MonitorID       string                 `json:"monitor_id,omitempty"`
	Name            string                 `json:"name,omitempty"`
	Type            string                 `json:"type,omitempty"`
	Topic           *MonitorTopicConfig    `json:"topic,omitempty"`
	Page            *MonitorPageConfig     `json:"page,omitempty"`
	Condition       *string                `json:"condition,omitempty"`
	Schedule        *MonitorScheduleConfig `json:"schedule,omitempty"`
	Webhook         *MonitorWebhook        `json:"webhook,omitempty"`
	Email           *MonitorEmailConfig    `json:"email,omitempty"`
	Metadata        map[string]string      `json:"metadata,omitempty"`
	Status          string                 `json:"status,omitempty"`
	PauseReason     string                 `json:"pause_reason,omitempty"`
	NextRunAt       string                 `json:"next_run_at,omitempty"`
	LastRun         *MonitorLastRun        `json:"last_run,omitempty"`
	LastNotifiedAt  *string                `json:"last_notified_at,omitempty"`
	CreatedAt       string                 `json:"created_at,omitempty"`
	Notifications7d int                    `json:"notifications_7d,omitempty"`
}

// MonitorWebhook is the webhook of a monitor; the secret is returned only by Create and Update.
type MonitorWebhook struct {
	URL string `json:"url,omitempty"`
}

// MonitorUpdateResponse is the response of MonitorsService.Update.
type MonitorUpdateResponse struct {
	Code      json.RawMessage    `json:"code,omitempty"`
	Msg       *string            `json:"msg,omitempty"`
	RequestID string             `json:"request_id"`
	Data      *MonitorUpdateData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorUpdateResponse) RawJSON() []byte { return r.raw }

func (r *MonitorUpdateResponse) setRaw(b []byte) { r.raw = b }

// String and GoString leave out the raw body, which holds an unmasked webhook secret.
func (r MonitorUpdateResponse) String() string {
	type plain MonitorUpdateResponse
	r.raw = nil
	return fmt.Sprintf("%+v", plain(r))
}

// GoString is String for the %#v verb.
func (r MonitorUpdateResponse) GoString() string {
	type plain MonitorUpdateResponse
	r.raw = nil
	return fmt.Sprintf("%#v", plain(r))
}

// Format prints String (GoString for %#v) for every verb, so no verb prints the raw body.
func (r MonitorUpdateResponse) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, r.GoString())
		return
	}
	_, _ = io.WriteString(f, r.String())
}

// MonitorUpdateData is the monitor after Update.
type MonitorUpdateData struct {
	MonitorID       string                  `json:"monitor_id,omitempty"`
	Name            string                  `json:"name,omitempty"`
	Type            string                  `json:"type,omitempty"`
	Topic           *MonitorTopicConfig     `json:"topic,omitempty"`
	Page            *MonitorPageConfig      `json:"page,omitempty"`
	Condition       *string                 `json:"condition,omitempty"`
	Schedule        *MonitorScheduleConfig  `json:"schedule,omitempty"`
	Webhook         *MonitorWebhookSettings `json:"webhook,omitempty"`
	Email           *MonitorEmailConfig     `json:"email,omitempty"`
	Metadata        map[string]string       `json:"metadata,omitempty"`
	Status          string                  `json:"status,omitempty"`
	PauseReason     string                  `json:"pause_reason,omitempty"`
	NextRunAt       string                  `json:"next_run_at,omitempty"`
	LastRun         *MonitorLastRun         `json:"last_run,omitempty"`
	LastNotifiedAt  *string                 `json:"last_notified_at,omitempty"`
	CreatedAt       string                  `json:"created_at,omitempty"`
	Notifications7d int                     `json:"notifications_7d,omitempty"`
}

// MonitorDeleteResponse is the response of MonitorsService.Delete.
type MonitorDeleteResponse struct {
	Code      json.RawMessage    `json:"code,omitempty"`
	Msg       *string            `json:"msg,omitempty"`
	RequestID string             `json:"request_id"`
	Data      *MonitorDeleteData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorDeleteResponse) RawJSON() []byte { return r.raw }

func (r *MonitorDeleteResponse) setRaw(b []byte) { r.raw = b }

// MonitorDeleteData is the deleted monitor; Status is "deleted".
type MonitorDeleteData struct {
	MonitorID string `json:"monitor_id,omitempty"`
	Status    string `json:"status,omitempty"`
}

// MonitorTriggerResponse is the response of MonitorsService.Trigger.
type MonitorTriggerResponse struct {
	Code      json.RawMessage     `json:"code,omitempty"`
	Msg       *string             `json:"msg,omitempty"`
	RequestID string              `json:"request_id"`
	Data      *MonitorTriggerData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorTriggerResponse) RawJSON() []byte { return r.raw }

func (r *MonitorTriggerResponse) setRaw(b []byte) { r.raw = b }

// MonitorTriggerData is the manual run started by Trigger; Status is "queued".
type MonitorTriggerData struct {
	RunID  string `json:"run_id,omitempty"`
	Status string `json:"status,omitempty"`
}

// MonitorRunListResponse is the response of MonitorsService.ListRuns.
type MonitorRunListResponse struct {
	Code      json.RawMessage     `json:"code,omitempty"`
	Msg       *string             `json:"msg,omitempty"`
	RequestID string              `json:"request_id"`
	Data      *MonitorRunListData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorRunListResponse) RawJSON() []byte { return r.raw }

func (r *MonitorRunListResponse) setRaw(b []byte) { r.raw = b }

// MonitorRunListData is one page of runs; NextCursor is empty on the last page.
type MonitorRunListData struct {
	Runs       []MonitorRunSummary `json:"runs,omitempty"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

// MonitorRunSummary is a run in a ListRuns page.
type MonitorRunSummary struct {
	RunID         string        `json:"run_id,omitempty"`
	Kind          string        `json:"kind,omitempty"`
	Status        string        `json:"status,omitempty"`
	ScheduledAt   string        `json:"scheduled_at,omitempty"`
	StartedAt     string        `json:"started_at,omitempty"`
	FinishedAt    string        `json:"finished_at,omitempty"`
	SkipReason    string        `json:"skip_reason,omitempty"`
	ErrorCode     string        `json:"error_code,omitempty"`
	ItemsTotal    int           `json:"items_total,omitempty"`
	ItemsChanged  int           `json:"items_changed,omitempty"`
	ItemsNotified int           `json:"items_notified,omitempty"`
	Usage         *MonitorUsage `json:"usage,omitempty"`
}

// MonitorUsage is the usage of a run.
type MonitorUsage struct {
	NumQueries int     `json:"num_queries,omitempty"`
	NumURLs    int     `json:"num_urls,omitempty"`
	Cost       float64 `json:"cost,omitempty"`
}

// MonitorRunResponse is the response of MonitorsService.GetRun.
type MonitorRunResponse struct {
	Code      json.RawMessage `json:"code,omitempty"`
	Msg       *string         `json:"msg,omitempty"`
	RequestID string          `json:"request_id"`
	Data      *MonitorRun     `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorRunResponse) RawJSON() []byte { return r.raw }

func (r *MonitorRunResponse) setRaw(b []byte) { r.raw = b }

// MonitorRun is a run with its items, as returned by GetRun.
type MonitorRun struct {
	RunID         string           `json:"run_id,omitempty"`
	MonitorID     string           `json:"monitor_id,omitempty"`
	Kind          string           `json:"kind,omitempty"`
	Status        string           `json:"status,omitempty"`
	ScheduledAt   string           `json:"scheduled_at,omitempty"`
	StartedAt     string           `json:"started_at,omitempty"`
	FinishedAt    string           `json:"finished_at,omitempty"`
	SkipReason    string           `json:"skip_reason,omitempty"`
	ErrorCode     string           `json:"error_code,omitempty"`
	ItemsTotal    int              `json:"items_total,omitempty"`
	ItemsChanged  int              `json:"items_changed,omitempty"`
	ItemsNotified int              `json:"items_notified,omitempty"`
	Usage         *MonitorUsage    `json:"usage,omitempty"`
	Items         []MonitorRunItem `json:"items,omitempty"`
}

// MonitorRunItem is a result or page checked by a run.
type MonitorRunItem struct {
	URL                string                        `json:"url,omitempty"`
	Title              string                        `json:"title,omitempty"`
	ChangeStatus       string                        `json:"change_status,omitempty"`
	Notified           bool                          `json:"notified,omitempty"`
	Delivered          bool                          `json:"delivered,omitempty"`
	EventID            string                        `json:"event_id,omitempty"`
	Filtered           string                        `json:"filtered,omitempty"`
	Error              string                        `json:"error,omitempty"`
	Rule               *MonitorRunItemRule           `json:"rule,omitempty"`
	Fields             map[string]any                `json:"fields,omitempty"`
	Changed            map[string]MonitorFieldChange `json:"changed,omitempty"`
	PreviousDetectedAt string                        `json:"previous_detected_at,omitempty"`
	FullContent        string                        `json:"full_content,omitempty"`
	Images             []MonitorImage                `json:"images,omitempty"`
	Highlight          string                        `json:"highlight,omitempty"`
	Authors            string                        `json:"authors,omitempty"`
	TimePublished      string                        `json:"time_published,omitempty"`
	Judgment           *MonitorJudgment              `json:"judgment,omitempty"`
}

// MonitorRunItemRule is the result of a measurable condition. Unknown says why it couldn't be
// evaluated (such as missing_field or eval_error); Satisfied then keeps the previous run's result.
type MonitorRunItemRule struct {
	Satisfied bool   `json:"satisfied,omitempty"`
	Unknown   string `json:"unknown,omitempty"`
}

// MonitorFieldChange is how one output_schema field changed. Previous and Current hold a JSON
// string, number, boolean or null: Previous is null on the first run, Current when extraction failed.
type MonitorFieldChange struct {
	Previous json.RawMessage `json:"previous,omitempty"`
	Current  json.RawMessage `json:"current,omitempty"`
	Changed  bool            `json:"changed,omitempty"`
	Delta    float64         `json:"delta,omitempty"`
	Pct      float64         `json:"pct,omitempty"`
}

// MonitorImage is an image found on a result.
type MonitorImage struct {
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
}

// MonitorJudgment is the judgment result.
type MonitorJudgment struct {
	Meaningful bool   `json:"meaningful,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// MonitorEventListResponse is the response of MonitorsService.ListEvents.
type MonitorEventListResponse struct {
	Code      json.RawMessage       `json:"code,omitempty"`
	Msg       *string               `json:"msg,omitempty"`
	RequestID string                `json:"request_id"`
	Data      *MonitorEventListData `json:"data,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *MonitorEventListResponse) RawJSON() []byte { return r.raw }

func (r *MonitorEventListResponse) setRaw(b []byte) { r.raw = b }

// MonitorEventListData is one page of events; NextCursor is empty on the last page.
type MonitorEventListData struct {
	Events     []MonitorEvent `json:"events,omitempty"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// MonitorEvent is a notified change, as returned by ListEvents.
type MonitorEvent struct {
	EventID            string                        `json:"event_id,omitempty"`
	EventType          string                        `json:"event_type,omitempty"`
	MonitorID          string                        `json:"monitor_id,omitempty"`
	RunID              string                        `json:"run_id,omitempty"`
	URL                string                        `json:"url,omitempty"`
	Title              string                        `json:"title,omitempty"`
	ChangeStatus       string                        `json:"change_status,omitempty"`
	Fields             map[string]any                `json:"fields,omitempty"`
	Changed            map[string]MonitorFieldChange `json:"changed,omitempty"`
	PreviousDetectedAt string                        `json:"previous_detected_at,omitempty"`
	ContentPreview     string                        `json:"content_preview,omitempty"`
	Highlight          string                        `json:"highlight,omitempty"`
	Images             []MonitorImage                `json:"images,omitempty"`
	Authors            string                        `json:"authors,omitempty"`
	TimePublished      string                        `json:"time_published,omitempty"`
	Judgment           *MonitorJudgment              `json:"judgment,omitempty"`
	Delivered          bool                          `json:"delivered,omitempty"`
	DetectedAt         string                        `json:"detected_at,omitempty"`
}

// MonitorWebhookPayload is the JSON body of a Monitor webhook delivery; decode it after VerifyWebhook succeeds.
type MonitorWebhookPayload struct {
	EventType  string               `json:"event_type,omitempty"`
	MonitorID  string               `json:"monitor_id,omitempty"`
	RunID      string               `json:"run_id,omitempty"`
	Items      []MonitorWebhookItem `json:"items,omitempty"`
	Metadata   map[string]string    `json:"metadata,omitempty"`
	DetectedAt string               `json:"detected_at,omitempty"`
}

// MonitorWebhookItem is one event in a webhook payload.
type MonitorWebhookItem struct {
	EventType            string                        `json:"event_type,omitempty"`
	RunID                string                        `json:"run_id,omitempty"`
	DetectedAt           string                        `json:"detected_at,omitempty"`
	EventID              string                        `json:"event_id,omitempty"`
	URL                  string                        `json:"url,omitempty"`
	Title                string                        `json:"title,omitempty"`
	ChangeStatus         string                        `json:"change_status,omitempty"`
	Fields               map[string]any                `json:"fields,omitempty"`
	Changed              map[string]MonitorFieldChange `json:"changed,omitempty"`
	PreviousDetectedAt   string                        `json:"previous_detected_at,omitempty"`
	FullContent          string                        `json:"full_content,omitempty"`
	FullContentTruncated bool                          `json:"full_content_truncated,omitempty"`
	Highlight            string                        `json:"highlight,omitempty"`
	HighlightTruncated   bool                          `json:"highlight_truncated,omitempty"`
	Authors              string                        `json:"authors,omitempty"`
	TimePublished        string                        `json:"time_published,omitempty"`
	Images               []MonitorImage                `json:"images,omitempty"`
	Judgment             *MonitorJudgment              `json:"judgment,omitempty"`
}
