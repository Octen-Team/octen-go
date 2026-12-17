package octen

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// The API accepts user_location on /search, /search-premier, /broad-search (search_options) and
// /image-search (checked against production on 2026-12-17), in the shape PlaceUserLocation documents.
func TestUserLocationBodies(t *testing.T) {
	rec := newRecorder(t)
	c := newTestClient(t, rec.URL)
	ctx := context.Background()
	loc := &UserLocation{Type: String("approximate"), City: String("San Francisco"), Region: String("California"), Country: String("US"), Timezone: String("America/Los_Angeles")}
	const locJSON = `{"type":"approximate","city":"San Francisco","region":"California","country":"US","timezone":"America/Los_Angeles"}`
	if _, err := c.Search.Search(ctx, SearchParams{Query: "q", UserLocation: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search.SearchPremier(ctx, SearchParams{Query: "q", UserLocation: &UserLocation{Country: String("JP")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search.BroadSearch(ctx, BroadSearchParams{Query: "q", SearchOptions: &WebSearchOptions{UserLocation: loc}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ImageSearch.Search(ctx, ImageSearchParams{Inputs: []ImageSearchInput{{Type: "text", Data: String("q")}}, UserLocation: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search.Search(ctx, SearchParams{Query: "q"}); err != nil {
		t.Fatal(err)
	}
	want := []struct{ path, body string }{
		{"/search", `{"query":"q","user_location":` + locJSON + `}`},
		{"/search-premier", `{"query":"q","user_location":{"country":"JP"}}`},
		{"/broad-search", `{"query":"q","search_options":{"user_location":` + locJSON + `}}`},
		{"/image-search", `{"inputs":[{"type":"text","data":"q"}],"user_location":` + locJSON + `}`},
		{"/search", `{"query":"q"}`},
	}
	got := rec.requests()
	if len(got) != len(want) {
		t.Fatalf("server saw %d requests, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].path != w.path || got[i].body != w.body {
			t.Errorf("request %d = %s %s\nwant        %s %s", i, got[i].path, got[i].body, w.path, w.body)
		}
	}
}

// Scope guard: only these request types carry user_location.
func TestUserLocationOnlyWhereTheAPITakesIt(t *testing.T) {
	has := func(v any) bool {
		rt := reflect.TypeOf(v)
		for i := 0; i < rt.NumField(); i++ {
			if strings.Split(rt.Field(i).Tag.Get("json"), ",")[0] == "user_location" {
				return true
			}
		}
		return false
	}
	for _, v := range []any{SearchParams{}, WebSearchOptions{}, ImageSearchParams{}, PlaceSearchParams{}} {
		if !has(v) {
			t.Errorf("%T lacks user_location", v)
		}
	}
	for _, v := range []any{BroadSearchParams{}, NewsSearchParams{}, BusinessSearchParams{}, PulseSearchParams{}, VideoSearchParams{}, DesignSearchParams{}, DesignWebSearchOptions{}, PlaceWebSearchOptions{}} {
		if has(v) {
			t.Errorf("%T carries user_location", v)
		}
	}
	if reflect.TypeOf(UserLocation{}) != reflect.TypeOf(PlaceUserLocation{}) {
		t.Error("UserLocation is not PlaceUserLocation")
	}
}
