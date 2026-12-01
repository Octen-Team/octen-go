package octen

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MonitorsService serves the Monitor API; reach it as Client.Monitors.
//
// Create, Update, Delete and Trigger are retried only on HTTP 429 or a network error before the
// request was sent: the API has no idempotency key, so a repeated Create could add a second
// monitor. After a timeout or a 5xx on one of them, check with Get or List before trying again.
type MonitorsService struct {
	c *core
}

// Create creates a monitor (POST /monitors). The first run starts right away; its id is
// Data.FirstRunID. A webhook's signing secret is in Data.Webhook.Secret and is not shown again.
func (s *MonitorsService) Create(ctx context.Context, params MonitorCreateParams, opts ...RequestOption) (*MonitorCreateResponse, error) {
	if err := validateParams(params); err != nil {
		return nil, err
	}
	return monitorDo[MonitorCreateResponse](ctx, s.c, http.MethodPost, "/monitors", nil, params, true, opts)
}

// List returns one page of monitors (GET /monitors).
func (s *MonitorsService) List(ctx context.Context, params MonitorListParams, opts ...RequestOption) (*MonitorListResponse, error) {
	q, err := params.query()
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorListResponse](ctx, s.c, http.MethodGet, "/monitors", q, nil, false, opts)
}

// Get returns a monitor (GET /monitors/{id}).
func (s *MonitorsService) Get(ctx context.Context, monitorID string, opts ...RequestOption) (*MonitorGetResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorGetResponse](ctx, s.c, http.MethodGet, "/monitors/"+id, nil, nil, false, opts)
}

// Update changes a monitor (PATCH /monitors/{id}); only the fields set in params are sent.
// Status "paused" stops scheduled runs and "active" resumes them.
func (s *MonitorsService) Update(ctx context.Context, monitorID string, params MonitorUpdateParams, opts ...RequestOption) (*MonitorUpdateResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	if err := validateParams(params); err != nil {
		return nil, err
	}
	return monitorDo[MonitorUpdateResponse](ctx, s.c, http.MethodPatch, "/monitors/"+id, nil, params, true, opts)
}

// Delete deletes a monitor and its history (DELETE /monitors/{id}); it can't be undone.
func (s *MonitorsService) Delete(ctx context.Context, monitorID string, opts ...RequestOption) (*MonitorDeleteResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorDeleteResponse](ctx, s.c, http.MethodDelete, "/monitors/"+id, nil, nil, true, opts)
}

// Trigger starts a run now (POST /monitors/{id}/trigger). APIError.Code is 409101 while a run is in
// progress, 409103 when the monitor is paused, and 429101 within 3 seconds of the last trigger.
func (s *MonitorsService) Trigger(ctx context.Context, monitorID string, opts ...RequestOption) (*MonitorTriggerResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorTriggerResponse](ctx, s.c, http.MethodPost, "/monitors/"+id+"/trigger", nil, nil, true, opts)
}

// ListRuns returns one page of a monitor's runs (GET /monitors/{id}/runs).
func (s *MonitorsService) ListRuns(ctx context.Context, monitorID string, params MonitorListRunsParams, opts ...RequestOption) (*MonitorRunListResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	q, err := params.query()
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorRunListResponse](ctx, s.c, http.MethodGet, "/monitors/"+id+"/runs", q, nil, false, opts)
}

// GetRun returns a run with its items (GET /monitors/{id}/runs/{run_id}).
func (s *MonitorsService) GetRun(ctx context.Context, monitorID, runID string, opts ...RequestOption) (*MonitorRunResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	run, err := pathID("runID", runID)
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorRunResponse](ctx, s.c, http.MethodGet, "/monitors/"+id+"/runs/"+run, nil, nil, false, opts)
}

// ListEvents returns one page of a monitor's notified events (GET /monitors/{id}/events).
func (s *MonitorsService) ListEvents(ctx context.Context, monitorID string, params MonitorListEventsParams, opts ...RequestOption) (*MonitorEventListResponse, error) {
	id, err := pathID("monitorID", monitorID)
	if err != nil {
		return nil, err
	}
	q, err := params.query()
	if err != nil {
		return nil, err
	}
	return monitorDo[MonitorEventListResponse](ctx, s.c, http.MethodGet, "/monitors/"+id+"/events", q, nil, false, opts)
}

// rawSetter is implemented by every Monitor response type.
type rawSetter interface{ setRaw([]byte) }

func monitorDo[R any, PR interface {
	*R
	rawSetter
}](ctx context.Context, c *core, method, path string, query url.Values, body any, nonIdempotent bool, opts []RequestOption) (*R, error) {
	resp, raw, err := do[R](ctx, c, method, path, query, body, nonIdempotent, defaultTimeout, opts)
	if err != nil {
		return nil, err
	}
	PR(resp).setRaw(raw)
	return resp, nil
}

// pathID rejects ids that would change the path, then escapes the rest.
func pathID(field, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", monitorInvalid(field, field+" must be a non-blank string.")
	}
	if value == "." || value == ".." {
		return "", monitorInvalid(field, field+` must not be "." or "..".`)
	}
	if !utf8.ValidString(value) {
		return "", monitorInvalid(field, field+" must be valid UTF-8.")
	}
	return url.PathEscape(value), nil
}

// encodeQuery sends the non-nil fields of a params struct under their url tag names.
func encodeQuery(params any) url.Values {
	q := url.Values{}
	rv := reflect.ValueOf(params)
	for i := 0; i < rv.NumField(); i++ {
		f := rv.Field(i)
		if f.Kind() != reflect.Ptr || f.IsNil() {
			continue
		}
		name := rv.Type().Field(i).Tag.Get("url")
		switch v := f.Elem(); v.Kind() {
		case reflect.String:
			q.Set(name, v.String())
		case reflect.Int:
			q.Set(name, strconv.FormatInt(v.Int(), 10))
		case reflect.Bool:
			q.Set(name, strconv.FormatBool(v.Bool()))
		}
	}
	return q
}
