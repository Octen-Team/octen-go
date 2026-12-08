package octen_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	octen "github.com/Octen-Team/octen-go"
)

// liveSearchAgentClient gates the Search Agent cases, which submit billed low-tier tasks, behind
// OCTEN_LIVE_SEARCH_AGENT=1.
func liveSearchAgentClient(t *testing.T) *octen.Client {
	t.Helper()
	c := liveClient(t)
	if os.Getenv("OCTEN_LIVE_SEARCH_AGENT") != "1" {
		t.Skip("the Search Agent live tests need OCTEN_LIVE_SEARCH_AGENT=1")
	}
	return c
}

var liveSearchAgentMessages = []octen.SearchAgentMessage{{Role: "user", Content: "Who won the 2025 Nobel Prize in Physics?"}}

func liveSearchAgentWait(t *testing.T, c *octen.Client, taskID string) *octen.SearchAgentTask {
	t.Helper()
	deadline := time.Now().Add(5 * time.Minute)
	for {
		task, err := c.SearchAgent.Get(context.Background(), taskID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if (task.Status != "queued" && task.Status != "running") || time.Now().After(deadline) {
			return task
		}
		time.Sleep(3 * time.Second)
	}
}

func TestLiveSearchAgentAnswersWithCitations(t *testing.T) {
	c := liveSearchAgentClient(t)
	created, err := c.SearchAgent.Create(context.Background(), octen.SearchAgentCreateParams{
		Messages: liveSearchAgentMessages,
		Tier:     octen.String("low"),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Status != "queued" || created.TaskID == "" {
		t.Fatalf("Create = %+v, want a queued task", created)
	}
	task := liveSearchAgentWait(t, c, created.TaskID)
	if task.Status != "succeeded" || task.Meta == nil || task.Meta.BilledTier != "low" {
		t.Fatalf("task = %s %+v %+v, want succeeded and billed low", task.Status, task.Error, task.Meta)
	}
	if len(task.Choices) == 0 || task.Choices[0].Message == nil || task.Choices[0].Message.Content == "" || len(task.Choices[0].Message.Annotations) == 0 {
		t.Fatalf("choices = %s, want an answer with citations", task.RawJSON())
	}
	_, err = c.SearchAgent.Get(context.Background(), "agent-00000000000000000000000000000000")
	var apiErr *octen.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
		t.Fatalf("Get unknown id: err = %v, want an *APIError with StatusCode 404", err)
	}
}

func TestLiveSearchAgentAnswersAsJSON(t *testing.T) {
	c := liveSearchAgentClient(t)
	schema := map[string]any{
		"type":       "object",
		"properties": map[string]any{"laureates": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}},
		"required":   []string{"laureates"},
	}
	created, err := c.SearchAgent.Create(context.Background(), octen.SearchAgentCreateParams{
		Messages:       liveSearchAgentMessages,
		Tier:           octen.String("low"),
		ResponseFormat: &octen.SearchAgentResponseFormat{Type: octen.String("json_schema"), Schema: schema},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	task := liveSearchAgentWait(t, c, created.TaskID)
	if task.Status != "succeeded" || len(task.Choices) == 0 || task.Choices[0].Message == nil {
		t.Fatalf("task = %s, want succeeded", task.RawJSON())
	}
	var got struct {
		Laureates []string `json:"laureates"`
	}
	if err := json.Unmarshal([]byte(task.Choices[0].Message.Content), &got); err != nil || got.Laureates == nil {
		t.Fatalf("content = %q (%v), want JSON with a laureates array", task.Choices[0].Message.Content, err)
	}
}
