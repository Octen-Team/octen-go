package octen

import (
	"context"
	"net/http"
)

// SearchAgentService serves the Search Agent API; reach it as Client.SearchAgent.
//
// Create is retried only on HTTP 429 or a network error before the request was sent, because
// each call starts a new billed task.
type SearchAgentService struct {
	c *core
}

// Create submits a task (POST /v1/agent) and returns it queued. Read it with Get until Status
// is no longer "queued" or "running".
func (s *SearchAgentService) Create(ctx context.Context, params SearchAgentCreateParams, opts ...RequestOption) (*SearchAgentResponse, error) {
	if err := validateParams(params); err != nil {
		return nil, err
	}
	return monitorDo[SearchAgentResponse](ctx, s.c, http.MethodPost, "/v1/agent", nil, params, true, opts)
}

// Get returns a task (GET /v1/agent/{task_id}). An unknown or expired id is an *APIError with
// StatusCode 404.
func (s *SearchAgentService) Get(ctx context.Context, taskID string, opts ...RequestOption) (*SearchAgentTask, error) {
	id, err := pathID("taskID", taskID)
	if err != nil {
		return nil, err
	}
	return monitorDo[SearchAgentTask](ctx, s.c, http.MethodGet, "/v1/agent/"+id, nil, nil, false, opts)
}
