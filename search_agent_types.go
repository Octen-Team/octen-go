package octen

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Search Agent values the API reference lists for the request.
var (
	searchAgentTiers = []string{"auto", "low", "medium", "high"}
	searchAgentRoles = []string{"system", "user", "assistant"}
)

// SearchAgentCreateParams is the body of SearchAgentService.Create (POST /v1/agent).
type SearchAgentCreateParams struct {
	Messages       []SearchAgentMessage `json:"messages"`
	PreviousTaskID *string              `json:"previous_task_id,omitempty"`
	// Tier is auto (the API default, billed by actual usage), low, medium or high.
	Tier           *string                    `json:"tier,omitempty" enum:"auto,low,medium,high"`
	ResponseFormat *SearchAgentResponseFormat `json:"response_format,omitempty"`
}

// SearchAgentMessage is one message of the conversation. Content is a string or a
// []SearchAgentTextContentBlock.
type SearchAgentMessage struct {
	Role    string `json:"role" enum:"system,user,assistant"`
	Content any    `json:"content"`
}

// SearchAgentTextContentBlock is a text block in a message's Content.
type SearchAgentTextContentBlock struct {
	Type string  `json:"type" enum:"text"`
	Text *string `json:"text,omitempty"`
}

// SearchAgentResponseFormat asks for a Markdown answer (Type "text", the default) or for JSON
// matching Schema (Type "json_schema"; Schema's top-level type must be "object").
type SearchAgentResponseFormat struct {
	Type   *string        `json:"type,omitempty" enum:"text,json_schema"`
	Schema map[string]any `json:"schema,omitempty"`
}

func (p SearchAgentCreateParams) validate() error {
	if len(p.Messages) == 0 {
		return &ValidationError{Field: "messages", Message: "messages must be a non-empty array."}
	}
	for i, m := range p.Messages {
		field := "messages[" + strconv.Itoa(i) + "]"
		if !slices.Contains(searchAgentRoles, m.Role) {
			return &ValidationError{Field: field + ".role", Message: field + ".role must be one of: " + strings.Join(searchAgentRoles, ", ") + "."}
		}
		switch c := m.Content.(type) {
		case string:
		case []SearchAgentTextContentBlock:
			if c == nil { // encoding/json would send null, which the API refuses
				return &ValidationError{Field: field + ".content", Message: field + ".content must be a string or a []SearchAgentTextContentBlock."}
			}
			for j, b := range c {
				if b.Type != "text" {
					at := field + ".content[" + strconv.Itoa(j) + "].type"
					return &ValidationError{Field: at, Message: at + ` must be "text".`}
				}
			}
		default:
			return &ValidationError{Field: field + ".content", Message: field + ".content must be a string or a []SearchAgentTextContentBlock."}
		}
	}
	if p.Tier != nil && !slices.Contains(searchAgentTiers, *p.Tier) {
		return &ValidationError{Field: "tier", Message: "tier must be one of: " + strings.Join(searchAgentTiers, ", ") + "."}
	}
	if f := p.ResponseFormat; f != nil && f.Type != nil && *f.Type == "json_schema" {
		if !encodesAsString(f.Schema["type"], "object") {
			return &ValidationError{Field: "response_format.schema", Message: `json_schema needs a schema whose top-level type is "object".`}
		}
	}
	return nil
}

// SearchAgentResponse is the response of SearchAgentService.Create: the new task, queued.
type SearchAgentResponse struct {
	RequestID string `json:"request_id"`
	TaskID    string `json:"task_id,omitempty"`
	Tier      string `json:"tier,omitempty"`
	Status    string `json:"status,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *SearchAgentResponse) RawJSON() []byte { return r.raw }

func (r *SearchAgentResponse) setRaw(b []byte) { r.raw = b }

// SearchAgentTask is the response of SearchAgentService.Get. Choices is set once Status is
// "succeeded"; Status, Tier and StopReason are plain strings so values added later still decode.
type SearchAgentTask struct {
	RequestID      string              `json:"request_id"`
	TaskID         string              `json:"task_id,omitempty"`
	Tier           string              `json:"tier,omitempty"`
	Status         string              `json:"status,omitempty"`
	PreviousTaskID *string             `json:"previous_task_id,omitempty"`
	StopReason     string              `json:"stop_reason,omitempty"`
	Choices        []SearchAgentChoice `json:"choices,omitempty"`
	Error          *SearchAgentError   `json:"error,omitempty"`
	CreatedAt      int64               `json:"created_at,omitempty"`
	CompletedAt    int64               `json:"completed_at,omitempty"`
	Meta           *SearchAgentMeta    `json:"meta,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *SearchAgentTask) RawJSON() []byte { return r.raw }

func (r *SearchAgentTask) setRaw(b []byte) { r.raw = b }

// SearchAgentChoice holds the answer.
type SearchAgentChoice struct {
	Message *SearchAgentAnswer `json:"message,omitempty"`
}

// SearchAgentAnswer is the answer message. With a JSON schema, Content is the JSON text as returned.
type SearchAgentAnswer struct {
	Role        string                  `json:"role,omitempty"`
	Content     string                  `json:"content,omitempty"`
	Annotations []SearchAgentAnnotation `json:"annotations,omitempty"`
}

// SearchAgentAnnotation is a citation in the answer.
type SearchAgentAnnotation struct {
	Type        string                  `json:"type,omitempty"`
	URLCitation *SearchAgentURLCitation `json:"url_citation,omitempty"`
}

// SearchAgentURLCitation is a cited source and the span of Content it supports.
type SearchAgentURLCitation struct {
	URL        string `json:"url,omitempty"`
	Title      string `json:"title,omitempty"`
	StartIndex int    `json:"start_index,omitempty"`
	EndIndex   int    `json:"end_index,omitempty"`
}

// SearchAgentError says why a task failed.
type SearchAgentError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// SearchAgentMeta is the task's latency (ms), billed tier and cost.
type SearchAgentMeta struct {
	Latency    int64   `json:"latency,omitempty"`
	BilledTier string  `json:"billed_tier,omitempty"`
	Cost       float64 `json:"cost,omitempty"`
}

// encodesAsString reports whether v is sent as the JSON string want, whatever its Go type:
// the API reads the JSON, so a named string type or a json.RawMessage counts too.
func encodesAsString(v any, want string) bool {
	b, err := json.Marshal(v)
	var got string
	return err == nil && json.Unmarshal(b, &got) == nil && got == want
}
