package octen_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	octen "github.com/Octen-Team/octen-go"
)

// TestLiveMonitors creates billed, persistent monitors, so it also needs OCTEN_LIVE_MONITOR=1. The
// account may be shared: names carry a unique stamp, at most two monitors exist at a time, and only
// the monitors created here are deleted.
func TestLiveMonitors(t *testing.T) {
	c := liveClient(t)
	if os.Getenv("OCTEN_LIVE_MONITOR") != "1" {
		t.Skip("the Monitor live test needs OCTEN_LIVE_MONITOR=1")
	}
	ctx := context.Background()
	stamp := time.Now().UTC().Format("20060102150405") + "-" + strings.TrimLeft(time.Now().Format(".000000"), ".")
	names := []string{"[sdk-live] go " + stamp, "[sdk-live] go page " + stamp}
	var created []string
	defer func() {
		var failed []string
		for _, id := range created {
			if _, err := c.Monitors.Delete(ctx, id); err != nil {
				failed = append(failed, id+": "+err.Error())
			}
		}
		// Covers a create that ran but lost its response: delete only exact-name matches.
		for _, name := range names {
			page, err := c.Monitors.List(ctx, octen.MonitorListParams{Name: octen.String(name), Limit: octen.Int(100)})
			if err != nil {
				failed = append(failed, name+": "+err.Error())
				continue
			}
			for _, m := range page.Data.Monitors {
				if m.Name == name {
					if _, err := c.Monitors.Delete(ctx, m.MonitorID); err != nil {
						failed = append(failed, m.MonitorID+": "+err.Error())
					}
				}
			}
		}
		t.Logf("monitors after: %d; cleanup failures: %q", countMonitors(t, c), failed)
		if len(failed) > 0 {
			t.Errorf("cleanup failed: %q", failed)
		}
	}()
	forget := func(id string) {
		for i, x := range created {
			if x == id {
				created = append(created[:i], created[i+1:]...)
			}
		}
	}

	if n := countMonitors(t, c); n >= 28 {
		t.Fatalf("%d monitors on the account; run the cleanup script first", n)
	}

	m, err := c.Monitors.Create(ctx, octen.MonitorCreateParams{
		Type:     "topic",
		Name:     octen.String(names[0]),
		Topic:    &octen.MonitorTopicOptions{Query: "solid-state battery breakthroughs"},
		Schedule: &octen.MonitorSchedule{Interval: octen.String("30d")},
		Metadata: map[string]string{"suite": "sdk-live"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := m.Data.MonitorID
	created = append(created, id)
	t.Logf("create: %s (request %s), first run %s", id, m.RequestID, m.Data.FirstRunID)

	got, err := c.Monitors.Get(ctx, id)
	if err != nil || got.Data.Name != names[0] || got.Data.Status != "active" {
		t.Fatalf("get: %+v, %v", got, err)
	}
	listed, err := c.Monitors.List(ctx, octen.MonitorListParams{Name: octen.String(stamp), Limit: octen.Int(5)})
	if err != nil || len(listed.Data.Monitors) != 1 || listed.Data.Monitors[0].MonitorID != id {
		t.Fatalf("list by name: %+v, %v", listed, err)
	}

	deadline := time.Now().Add(5 * time.Minute)
	var status string
	for {
		run, err := c.Monitors.GetRun(ctx, id, m.Data.FirstRunID)
		if err != nil {
			t.Fatalf("get run: %v", err)
		}
		status = run.Data.Status
		if status == "completed" || status == "skipped" || status == "failed" || time.Now().After(deadline) {
			t.Logf("first run: %s (request %s)", status, run.RequestID)
			break
		}
		time.Sleep(5 * time.Second)
	}
	if status != "completed" && status != "skipped" && status != "failed" {
		t.Fatalf("first run still %q after 5 minutes", status)
	}
	runs, err := c.Monitors.ListRuns(ctx, id, octen.MonitorListRunsParams{Limit: octen.Int(5)})
	if err != nil || len(runs.Data.Runs) < 1 {
		t.Fatalf("list runs: %+v, %v", runs, err)
	}
	if _, err := c.Monitors.ListEvents(ctx, id, octen.MonitorListEventsParams{Limit: octen.Int(5)}); err != nil {
		t.Fatalf("list events: %v", err)
	}

	upd, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{
		Condition: octen.Value("major new results"),
		Metadata:  octen.Value(map[string]string{"suite": "sdk-live", "step": "update"}),
	})
	if err != nil || upd.Data.Condition == nil || *upd.Data.Condition != "major new results" {
		t.Fatalf("update condition: %+v, %v", upd, err)
	}
	for _, s := range []string{"paused", "active"} {
		r, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Status: octen.String(s)})
		if err != nil || r.Data.Status != s {
			t.Fatalf("update status %s: %+v, %v", s, r, err)
		}
	}

	// Booleans only: a failing check must not print a real signing secret.
	added, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Webhook: octen.Value(octen.MonitorWebhookUpdate{URL: octen.String("https://example.com/octen-sdk-live")})})
	if err != nil || added.Data.Webhook == nil {
		t.Fatalf("add webhook: %v", err)
	}
	first := string(added.Data.Webhook.Secret)
	if !strings.HasPrefix(first, "octen_whsec_") {
		t.Fatal("adding a webhook did not return a secret")
	}
	rotated, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Webhook: octen.Value(octen.MonitorWebhookUpdate{RotateSecret: octen.Bool(true)})})
	if err != nil || rotated.Data.Webhook == nil {
		t.Fatalf("rotate: %v", err)
	}
	if second := string(rotated.Data.Webhook.Secret); !strings.HasPrefix(second, "octen_whsec_") || second == first {
		t.Fatal("rotation did not return a new secret")
	}
	removed, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Webhook: octen.Null[octen.MonitorWebhookUpdate](), Condition: octen.Null[string]()})
	if err != nil {
		t.Fatalf("remove webhook and condition: %v", err)
	}
	if removed.Data == nil || removed.Data.MonitorID != id || removed.Data.Webhook != nil || removed.Data.Condition != nil {
		t.Fatalf("remove webhook and condition: %+v", removed.Data)
	}
	// Read back, so an update that answered without applying the change can't pass.
	if after, err := c.Monitors.Get(ctx, id); err != nil || after.Data == nil || after.Data.MonitorID != id || after.Data.Webhook != nil || after.Data.Condition != nil {
		t.Fatalf("get after removal: %+v, %v", after, err)
	}

	trig, err := c.Monitors.Trigger(ctx, id)
	var apiErr *octen.APIError
	manualRun := ""
	switch {
	case err == nil && trig.Data.RunID != "":
		manualRun = trig.Data.RunID
		t.Logf("trigger: %s (request %s)", trig.Data.RunID, trig.RequestID)
	case errors.As(err, &apiErr) && apiErr.Code != nil && *apiErr.Code == 409101:
		t.Logf("trigger: 409101 (run in progress)")
	default:
		t.Fatalf("trigger: %+v, %v", trig, err)
	}

	// A second trigger within 3 seconds is refused with 429101; a client without retries sees it.
	noRetry := liveClient(t, octen.WithMaxRetries(0))
	isCode := func(err error, status int, code float64) bool {
		var e *octen.APIError
		return errors.As(err, &e) && e.StatusCode == status && e.Code != nil && *e.Code == code
	}
	if manualRun != "" {
		if _, err := noRetry.Monitors.Trigger(ctx, id); !isCode(err, 429, 429101) {
			t.Fatalf("second trigger: %v, want 429 / 429101", err)
		}
		t.Logf("trigger again: 429101")
		until := time.Now().Add(2 * time.Minute)
		for time.Now().Before(until) {
			r, err := c.Monitors.GetRun(ctx, id, manualRun)
			if err == nil && (r.Data.Status == "completed" || r.Data.Status == "skipped" || r.Data.Status == "failed") {
				break
			}
			time.Sleep(3 * time.Second)
		}
	} else {
		t.Logf("trigger again: skipped, the first trigger found a run in progress")
	}
	// A paused monitor can't be triggered: 409103.
	if r, err := c.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Status: octen.String("paused")}); err != nil || r.Data.Status != "paused" {
		t.Fatalf("pause before trigger: %v", err)
	}
	if _, err := noRetry.Monitors.Trigger(ctx, id); !isCode(err, 409, 409103) {
		t.Fatalf("trigger while paused: %v, want 409 / 409103", err)
	}
	t.Logf("trigger paused: 409103")

	page, err := c.Monitors.Create(ctx, octen.MonitorCreateParams{
		Type:     "page",
		Name:     octen.String(names[1]),
		Page:     &octen.MonitorPageOptions{URLs: []string{"https://example.com/"}},
		Schedule: &octen.MonitorSchedule{Interval: octen.String("30d")},
	})
	if err != nil {
		t.Fatalf("create page monitor: %v", err)
	}
	pid := page.Data.MonitorID
	created = append(created, pid)
	if g, err := c.Monitors.Get(ctx, pid); err != nil || g.Data.Type != "page" {
		t.Fatalf("get page monitor: %+v, %v", g, err)
	}
	if d, err := c.Monitors.Delete(ctx, pid); err != nil || d.Data.Status != "deleted" {
		t.Fatalf("delete page monitor: %+v, %v", d, err)
	}
	forget(pid)

	if d, err := c.Monitors.Delete(ctx, id); err != nil || d.Data.Status != "deleted" {
		t.Fatalf("delete: %+v, %v", d, err)
	}
	forget(id)
	_, err = c.Monitors.Get(ctx, id)
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code == nil || *apiErr.Code != 404101 {
		t.Fatalf("get after delete: %v", err)
	}
}

func countMonitors(t *testing.T, c *octen.Client) int {
	t.Helper()
	n := 0
	var cursor *string
	for {
		page, err := c.Monitors.List(context.Background(), octen.MonitorListParams{Limit: octen.Int(100), Cursor: cursor})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		n += len(page.Data.Monitors)
		if page.Data.NextCursor == "" {
			return n
		}
		cursor = octen.String(page.Data.NextCursor)
	}
}
