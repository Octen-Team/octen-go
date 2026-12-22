# octen-go

Official Go SDK for the [Octen](https://docs.octen.ai) API. It has no dependencies outside the standard library and needs Go 1.22 or newer.

It covers thirteen endpoints: Web Search, Web Search Premier, Broad Search, News Search, Business Search, Pulse Search, Place Search, Image Search, Video Search (invite-only beta), Design Search, Extract, Embedding and VL Embedding, plus the nine operations of the [Monitor API](#monitor-api) and webhook signature verification.

- [Install](#install)
- [Quick start](#quick-start)
- [Methods](#methods)
- [Request options](#request-options)
- [Client options](#client-options)
- [Errors](#errors)
- [Retries and timeouts](#retries-and-timeouts)
- [Differences from the Python SDK](#differences-from-the-python-sdk)
- [Differences from the TypeScript SDK](#differences-from-the-typescript-sdk)
- [Versioning and releasing](#versioning-and-releasing)
- [Development](#development)

## Install

```bash
go get github.com/Octen-Team/octen-go@v0.8.4
```

Create an API key in your Octen account and either pass it with `octen.WithAPIKey` or set the `OCTEN_API_KEY` environment variable. Surrounding whitespace is trimmed from the key.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	octen "github.com/Octen-Team/octen-go"
)

func main() {
	client, err := octen.NewClient() // reads OCTEN_API_KEY; or: octen.NewClient(octen.WithAPIKey("sk-..."))
	if err != nil {
		log.Fatal(err)
	}

	resp, err := client.Search.Search(context.Background(), octen.SearchParams{
		Query: "latest advances in solid-state batteries",
		Count: octen.Int(5),
	})
	if err != nil {
		log.Fatal(err)
	}
	if resp.Data != nil {
		for _, r := range resp.Data.Results {
			fmt.Println(r.Title, r.URL)
		}
	}
}
```

Always create a client with `NewClient`; the zero value of `Client` is not usable. A client is safe for concurrent use, so share one for the life of the program.

Field names follow the [API reference](https://docs.octen.ai) exactly, in Go style: `include_domains` is `IncludeDomains`, `request_id` is `RequestID`, `url` is `URL`. Required fields are plain values: `Query`, for Image and Video Search the `Inputs` slice and each input's `Type`, and for Extract the `URLs` slice. Every other request scalar is a pointer (including the optional `Query` of Design Search), so "not set" and "zero" stay distinct (a latitude of `0` is a real value); the helpers `octen.Int`, `octen.String`, `octen.Bool`, `octen.Float64` and the generic `octen.Ptr` build those pointers. Nested option objects are pointers to structs, and lists are slices.

Responses are the whole JSON envelope: `Code`, `Msg`, `RequestID`, `Data` and `Meta`. `RequestID` is the body's `request_id`, or an empty string when the body has none; `Data` and `Meta` are pointers that are `nil` when the server did not send them. `resp.RawJSON()` returns the body exactly as received, including fields this version does not model.

## Methods

Every method takes a `context.Context`, the request struct, and optional [request options](#request-options). `Query` is required, except that Image and Video Search take exactly one entry in `Inputs` instead, Design Search may leave it out when `Images.GroupID` is set, Extract takes `URLs`, Embedding takes `Input` and VL Embedding takes `Model` and `Input.Contents`.

The snippets below check `err` and `Data != nil` inline to stay short; `Data` and `Meta` are pointers that are `nil` when the server did not send them.

```go
ctx := context.Background()

// Web Search: POST /search
web, err := client.Search.Search(ctx, octen.SearchParams{
	Query:          "rust async runtimes",
	ResultType:     octen.String("dynamic"), // "standard" (default) or "dynamic"; see the note below
	Count:          octen.Int(10),
	IncludeDomains: []string{"github.com"},
	TimeRange:      octen.String("month"),
	Highlight:      &octen.HighlightOptions{Enable: octen.Bool(true), MaxTokens: octen.Int(300)},
})
if err == nil && web.Data != nil && len(web.Data.Results) > 0 {
	fmt.Println(web.Data.Results[0].Highlight)
}

// Broad Search: POST /broad-search (rewrites the question and runs several sub-queries)
broad, err := client.Search.BroadSearch(ctx, octen.BroadSearchParams{
	Query:      "compare central bank rate decisions this quarter",
	MaxQueries: octen.Int(5),
	SearchOptions: &octen.WebSearchOptions{
		ResultType: octen.String("dynamic"), // applies to every sub-query; the response does not echo it
		Count:      octen.Int(5),
		Language:   []string{"en"},
	},
})
if err == nil && broad.Data != nil {
	fmt.Println(broad.Data.Queries)
	for _, group := range broad.Data.SearchResults {
		fmt.Println(group.Query, len(group.Results))
	}
}

// News Search: POST /news-search
news, err := client.Search.NewsSearch(ctx, octen.NewsSearchParams{
	Query:     "Federal Reserve interest rate decision",
	Count:     octen.Int(5),
	TimeRange: octen.String("week"),
	Subjects:  &octen.NewsSubjectOptions{Enable: octen.Bool(true), Count: octen.Int(3), MaxSubNews: octen.Int(5)},
})
if err == nil && news.Data != nil {
	for _, s := range news.Data.Subjects {
		fmt.Println(s.Name)
	}
}

// Business Search: POST /business-search (company and person entity cards, SEC filing records)
biz, err := client.Search.BusinessSearch(ctx, octen.BusinessSearchParams{
	Query: "Example Semiconductor quarterly results",
	Count: octen.Int(5),
	Entities: &octen.BusinessEntityOptions{
		Enable:        octen.Bool(true),
		Count:         octen.Int(2),
		MaxActivities: octen.Int(5),
		MaxNews:       octen.Int(5),
	},
	Records: &octen.BusinessRecordOptions{Count: octen.Int(3)}, // on by default; Enable: octen.Bool(false) turns them off
})
if err == nil && biz.Data != nil {
	for _, e := range biz.Data.Entities {
		switch {
		case e.Company != nil:
			if ids := e.Company.Identifiers; ids != nil {
				fmt.Println("company", e.Company.Name, ids.StockTicker)
			}
		case e.Person != nil:
			fmt.Println("person", e.Person.Name, e.Person.CurrentPosition)
		default:
			// The server may add new entity types; Type and Raw are still filled.
			fmt.Println("other entity type", e.Type, string(e.Raw))
		}
	}
	for _, r := range biz.Data.Records {
		fmt.Println("filing", r.Title, r.TimePublished, r.URL)
	}
}

// Pulse Search: POST /pulse-search (mode "lite" returns URL and title only)
pulse, err := client.Search.PulseSearch(ctx, octen.PulseSearchParams{
	Query:       "python list methods",
	Mode:        octen.String("standard"),
	Count:       octen.Int(3),
	FullContent: &octen.FullContentOptions{Enable: octen.Bool(true), MaxTokens: octen.Int(1000)},
})
if err == nil && pulse.Meta != nil && pulse.Meta.Usage != nil {
	fmt.Println(pulse.Meta.Usage.BilledMode)
}

// Place Search: POST /place-search (its own service, like Image, Video and Design Search below)
places, err := client.PlaceSearch.Search(ctx, octen.PlaceSearchParams{
	Query:     "Korean restaurants",
	Places:    &octen.PlaceCardOptions{Count: octen.Int(5), Sort: octen.String("distance")}, // nearest first
	Latitude:  octen.Float64(37.788),
	Longitude: octen.Float64(-122.4075),
	Radius:    octen.Int(2000), // meters, needs latitude and longitude
})
if err == nil && places.Data != nil {
	for _, p := range places.Data.Places {
		fmt.Println(p.Name, p.Distance, p.Rating)
	}
}

// Web Search Premier: POST /search-premier (deeper retrieval and reranking; same params and response as Search)
premier, err := client.Search.SearchPremier(ctx, octen.SearchParams{
	Query:          "EU AI Act guidance",
	ResultType:     octen.String("dynamic"), // only relevant results, up to Count
	Count:          octen.Int(5),
	IncludeDomains: []string{"europa.eu"},
})
if err == nil && premier.Meta != nil && premier.Data != nil {
	fmt.Println(premier.Meta.ResultType, len(premier.Data.Results))
}

// Image Search: POST /image-search (exactly one input: a text query, or an image as a URL or base64 data)
images, err := client.ImageSearch.Search(ctx, octen.ImageSearchParams{
	Inputs: []octen.ImageSearchInput{{Type: "image", URL: octen.String("https://example.com/photo.jpg")}},
	// or an uploaded image: {Type: "image", Data: octen.String(base64.StdEncoding.EncodeToString(jpegBytes))}
	// or a text query:      {Type: "text", Data: octen.String("golden retriever puppy")}
	Count: octen.Int(5),
})
if err == nil && images.Data != nil {
	for _, r := range images.Data.Results {
		fmt.Println(r.Title, r.URL, r.Width, r.Height)
	}
}

// Video Search: POST /video-search (invite-only beta: contact Octen for access)
videos, err := client.VideoSearch.Search(ctx, octen.VideoSearchParams{
	Inputs:    []octen.VideoSearchInput{{Type: "text", Data: octen.String("how to tie a bowline knot")}},
	Count:     octen.Int(3),
	TimeRange: octen.String("year"),
})
if err == nil && videos.Data != nil {
	for _, r := range videos.Data.Results {
		fmt.Println(r.Title, r.URL, r.DurationSeconds)
	}
}

// Design Search: POST /design-search (design references as image results, plus web results)
design, err := client.DesignSearch.Search(ctx, octen.DesignSearchParams{
	Query:     octen.String("SaaS landing page hero section"),
	Images:    &octen.DesignImageOptions{Count: octen.Int(5), Snippet: &octen.DesignSnippetOptions{MaxTokens: octen.Int(2000)}},
	WebSearch: &octen.DesignWebSearchOptions{Count: octen.Int(3)},
})
if err == nil && design.Data != nil {
	for _, img := range design.Data.Images {
		fmt.Println(img.Type, img.URL, img.DesignFacts)
		if img.Group != nil {
			// The rest of the page or deck, in order (Position runs from 1 to Total):
			// client.DesignSearch.Search(ctx, octen.DesignSearchParams{
			//	Images: &octen.DesignImageOptions{GroupID: octen.String(img.Group.GroupID)}})
			fmt.Println(img.Group.Name, img.Group.Position, img.Group.Total)
		}
	}
}

// Extract: POST /extract (clean page content for 1 to 20 URLs per call; note: client.Extract)
pages, err := client.Extract.Extract(ctx, octen.ExtractParams{
	URLs:          []string{"https://octen.ai/", "https://docs.octen.ai/api-reference/search"},
	Format:        octen.String("markdown"), // or "text"
	IncludeImages: octen.Bool(true),
	IncludeLinks:  &octen.ExtractLinksOptions{MaxLinks: octen.Int(20)}, // &octen.ExtractLinksOptions{} uses the server defaults
	IncludeHTML:   &octen.ExtractHTMLOptions{Type: octen.String("raw")}, // each page's full HTML in HTML.Content
	IncludeBrand:  &octen.ExtractBrandOptions{}, // each page's brand information in Brand
})
if err == nil && pages.Data != nil {
	for _, item := range pages.Data.Results { // match items to your input by URL
		switch {
		case item.Status == "failed":
			fmt.Println(item.URL, "failed:", item.ErrorMessage) // not billed
		case item.Status != "success":
			fmt.Println(item.URL, "unknown status:", item.Status)
		case item.FullContent != nil:
			fmt.Println(item.URL, item.ResolvedMode, len(*item.FullContent), "bytes of content")
		default: // with Query set, Highlights replace FullContent
			fmt.Println(item.URL, item.ResolvedMode, len(item.Highlights), "highlights")
		}
	}
	if pages.Meta != nil && pages.Meta.Usage != nil && pages.Meta.Usage.SuccessfulByMode != nil {
		by := pages.Meta.Usage.SuccessfulByMode // what the call is billed for
		fmt.Println(by.StandardURLs, by.AdvancedURLs)
	}
}

// Embedding: POST /embedding (1 to 1000 texts per call)
emb, err := client.Embedding.Create(ctx, octen.EmbeddingParams{
	Input:     []string{"What is vector search?", "Vector search finds items by meaning."},
	Model:     octen.String("octen-embedding-4b"), // the server default; or "octen-embedding-0.6b", "octen-embedding-8b"
	Dimension: octen.Int(1024),                    // defaults to the model's maximum
	InputType: octen.String("query"),               // "query" for search queries; "document" or unset for texts you index
})
if err == nil && emb.Data != nil {
	for _, r := range emb.Data.Results { // r.Index is the position in Input
		fmt.Println(r.Index, len(r.Embedding))
	}
}

// VL Embedding: POST /vl-embedding (text, images and video in one vector space; 1 to 20 items per call)
vl, err := client.VLEmbedding.Create(ctx, octen.VLEmbeddingParams{
	Model: "octen-vl-embedding", // or "octen-vl-embedding-large"
	Input: octen.VLEmbeddingInput{Contents: []octen.VLEmbeddingContent{
		octen.TextContent("Outdoor tent, 3-4 person"),
		octen.ImageContent("https://example.com/tent.jpg"), // a public URL or base64 data
	}},
	EnableFusion: octen.Bool(true), // one fused vector instead of one per item
})
if err == nil && vl.Data != nil {
	for _, r := range vl.Data.Results { // r.Type is "vl" (one per item, r.Index is its position) or "fusion"
		fmt.Println(r.Type, len(r.Embedding))
	}
}
```

`ResultType` (`result_type`) on Web Search and on Broad Search's `SearchOptions` is `standard` (the default) or `dynamic`; it is case-sensitive and the SDK sends only the value you set. It determines how results are returned: `standard` returns results as the fields you set specify, while `dynamic` returns only relevant results, up to `Count`, and adjusts highlight length per result. So with `dynamic`, `Count` is a maximum (fewer results, possibly none, can come back) and `Highlight.MaxTokens` is a cap that Octen may adjust per result. Web Search echoes the value used in `resp.Meta.ResultType`; Broad Search does not.

`UserLocation` (`user_location`) is the approximate location of the user, on Web Search, Web Search Premier, Broad Search's `SearchOptions` and Image Search: `&octen.UserLocation{Type: octen.String("approximate"), City: octen.String("San Francisco"), Country: octen.String("US")}`, with `Region` and `Timezone` as well. `Country` is a two-letter ISO 3166-1 alpha-2 code or a country name. `Type` is optional; its only accepted value is `approximate`. `UserLocation` is the same type as `PlaceUserLocation`.

In Place Search, `Places.Mode` is `standard` (the default) or `lite`, and `Places.Sort` is `relevance` (the default) or `distance`, which sorts from nearest to farthest and requires `Latitude` and `Longitude`.

Web Search Premier takes `SearchParams` and returns `*SearchResponse`, the same types as Web Search, so code written for one works with the other. Video Search is an invite-only beta; with a key that has no access the server refuses the call. In Design Search, `DesignFacts` and `Group.Master` are free-form maps decided by the server; set `Images.DesignFacts` or `Images.Snippet.Enable` to `false` to leave them out, and `Images.Enable` or `WebSearch.Enable` to `false` to skip a result list.

Extract notes: each URL gets its own result with a `Status`, so a call can succeed while some URLs fail (`Status` is `"failed"` with an `ErrorMessage`); failed URLs are not billed. Match results to your input by `URL` rather than by position. With `Query`, each result carries `Highlights` instead of `FullContent`. `Mode` is `standard` (the default), `advanced` (slower, more expensive, for pages that are hard to reach) or `auto` (picks one per URL); each result's `ResolvedMode` is the mode that URL is billed at, and `Meta.Usage.SuccessfulByMode` counts them. The body's `Timeout` (1 to 60 s, default 30) bounds each URL on the server; it is not the SDK's HTTP timeout, which Extract derives from it (see [Client options](#client-options)). `IncludeLinks` set to `&octen.ExtractLinksOptions{}` is sent as `{}` and returns links with the server defaults; `nil` leaves links out. `IncludeHTML` returns each successful page's HTML in `HTML.Content`. `Type` `"raw"` (the default; `&octen.ExtractHTMLOptions{}` is sent as `{}` and means the same) returns the HTML as fetched; `"sanitized"` removes scripts and script-related content such as inline event handlers and keeps everything else. Up to 10 MiB is returned per URL, cut from the end beyond that, and a request returns at most 50 MiB of HTML, after which the remaining URLs come back without it; a result without HTML has a nil `HTML`, and `Meta.Warning` names the URL and the reason. `IncludeBrand` set to `&octen.ExtractBrandOptions{}` is sent as `{}` and returns the brand information detected on each successful page in `Brand`: name, color scheme, logo, colors, fonts and the detection confidence. Detection can take longer, so raise `Timeout` accordingly. A successful result without a brand has a nil `Brand`, and `Meta.Warning` names the URL. HTML and brand information are not billed separately. The response is read into memory whole and `RawJSON()` keeps a copy of the body, so a batch with HTML can hold about twice its size. `PageStructure`, `Category`, `Title`, `FullContent`, `TimePublished`, `Favicon` and `CoverImage` are pointers that are `nil` when the server sends `null` or leaves them out.

Embedding notes: `Data.Results[i].Index` is the position in `Input`. `InputType` `"query"` adds a retrieval prompt (counted in `InputTokens`); use `"document"` or leave it unset for the texts you index. Texts longer than 10,000 characters are cut by the server, which says so in `Meta.Warning`. VL Embedding: `ImageContent` takes a public URL or base64 data, `VideoContent` a public URL; the server must be able to fetch the URL, otherwise it answers with a 400 (`ErrBadRequest`). A long video can take longer than the default 30 s timeout: pass `WithRequestTimeout` for that call. Each result's `Type` is `vl` or `fusion`.

`BusinessEntity` is a union of `Company` and `Person`, selected by the entity's `type`. For a `type` this version does not know, or a missing one, only `Type` and `Raw` are filled, so a new entity type never breaks decoding: always keep a `default` branch. `Raw` holds the entity's original JSON, and `json.Marshal` writes it back unchanged, so a decoded response can be stored and decoded again. An entity built by hand without `Raw` marshals as its `Company` or `Person`.

### Monitor API

A monitor watches a **topic** (new results for a search query) or up to 10 **pages** (changes to their content) on a schedule, and records an event when something worth knowing changes. Events reach you by webhook, by email, or by reading them with `ListEvents`. Each account can have up to 30 monitors.

```go
m, err := client.Monitors.Create(ctx, octen.MonitorCreateParams{
	Type:      "topic",
	Topic:     &octen.MonitorTopicOptions{Query: "solid-state battery breakthroughs"},
	Condition: octen.String("a substantive new development"),
	Schedule:  &octen.MonitorSchedule{Interval: octen.String("1d")},
})
if err != nil {
	log.Fatal(err)
}
id := m.Data.MonitorID

events, err := client.Monitors.ListEvents(ctx, id, octen.MonitorListEventsParams{Limit: octen.Int(20)})
if err == nil {
	for _, e := range events.Data.Events {
		fmt.Println(e.ChangeStatus, e.Title, e.URL)
	}
}

_, err = client.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Status: octen.String("paused")}) // stop scheduled runs
_, err = client.Monitors.Update(ctx, id, octen.MonitorUpdateParams{Status: octen.String("active")}) // resume them
_, err = client.Monitors.Delete(ctx, id)                                                            // can't be undone
```

A page monitor sets `Type: "page"` and `Page: &octen.MonitorPageOptions{URLs: []string{...}}` instead of `Topic`.

| Method | Endpoint |
|---|---|
| `Monitors.Create(ctx, params)` | `POST /monitors` |
| `Monitors.List(ctx, params)` | `GET /monitors` |
| `Monitors.Get(ctx, monitorID)` | `GET /monitors/{id}` |
| `Monitors.Update(ctx, monitorID, params)` | `PATCH /monitors/{id}` |
| `Monitors.Delete(ctx, monitorID)` | `DELETE /monitors/{id}` |
| `Monitors.Trigger(ctx, monitorID)` | `POST /monitors/{id}/trigger` |
| `Monitors.ListRuns(ctx, monitorID, params)` | `GET /monitors/{id}/runs` |
| `Monitors.GetRun(ctx, monitorID, runID)` | `GET /monitors/{id}/runs/{run_id}` |
| `Monitors.ListEvents(ctx, monitorID, params)` | `GET /monitors/{id}/events` |

List methods return `Data.NextCursor`; pass it as `Cursor` for the next page, and an empty value means the last page. `List` can page by number instead: with `PageNo`, `NextCursor` is always empty and `Data.Total` counts the matching monitors. `ListRuns` filters with `OnlyChanged` (runs with changes, `items_changed` > 0) and `OnlyNotified` (runs that generated events, `items_notified` > 0).

**`Update` sends only what you set.** Pointer fields left `nil` are not sent. `Name`, `Condition`, `Webhook`, `Email`, `Metadata`, every `Topic` field except `Query`, and `Page.OutputSchema` are `octen.Nullable` values with three states: the zero value leaves the field unchanged, `octen.Null[T]()` sends `null` to clear it (a `Topic` field goes back to its default, and a cleared `Name` is regenerated from the updated settings, as is `""`), and `octen.Value(v)` sets it. `Type` can't be changed: sending the current type has no effect, and a different one returns `400100`. `Webhook: octen.Value(octen.MonitorWebhookUpdate{RotateSecret: octen.Bool(true)})` rotates the signing secret without changing the URL; changing only the URL of an existing webhook keeps its secret and returns none. A replacement `Schedule` needs `Interval` or `Cron`.

**Writes are not retried after they may have been sent.** `Create`, `Update`, `Delete` and `Trigger` are retried only on HTTP 429 or a dial or DNS error: the API has no idempotency key, so a retried `Create` could leave two monitors. After a timeout or a 5xx on one of them, check with `Get` or `List` before trying again. They also refuse an `Idempotency-Key` or `X-Idempotency-Key` header with a `*ValidationError` (see [Retries and timeouts](#retries-and-timeouts)).

**Local checks** (`*ValidationError` before sending, with `Field` naming the path): `Type` is `"topic"` or `"page"` and has its settings; `Topic.Query` is not blank and is at most 500 characters; `Page.URLs` has 1 to 10 http(s) URLs of at most 2048 bytes, each with a host and no control characters; an output schema has at most 20 fields with valid names and types; `Name` is at most 256 and `Condition` at most 1000 characters; `Metadata` has at most 8 pairs, keys up to 16 and values up to 512 characters; `Email.To` has 1 to 5 addresses; a webhook URL is https; `Schedule` has `Interval` or `Cron`, not both; `Limit` is 1 to 100 (1 to 20 for events); `PageNo` is 1 to 10000 and not combined with `Cursor`; ids are not blank, `.`, `..` or invalid UTF-8, and are escaped in the path.

**Common error codes** (`APIError.Code`): `409101` a run is still in progress (`Trigger`), `409103` the monitor is paused (`Trigger`; resume it first), `409102` a concurrent update conflicted (safe to retry yourself), `429101` less than 3 seconds since the last manual trigger, `404101` the monitor does not exist.

**Verifying webhooks.** With a webhook, `Create` (or `Update` adding one, or rotating the secret) returns `Data.Webhook.Secret` once. Store it and verify each delivery against the raw request body:

```go
const maxBody = 10 << 20 // a run with full page content can be large; pick a limit that fits yours

http.HandleFunc("/octen/webhook", func(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(body) > maxBody { // a cut body can't match its signature, so refuse it instead
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err := octen.VerifyWebhook(body, r.Header, os.Getenv("OCTEN_WEBHOOK_SECRET")); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized) // errors.Is(err, octen.ErrWebhookVerification)
		return
	}
	var payload octen.MonitorWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "bad payload", http.StatusBadRequest)
		return
	}
	// One delivery per run: deduplicate on (payload.MonitorID, payload.RunID).
	w.WriteHeader(http.StatusNoContent)
})
```

`VerifyWebhook` checks `X-Octen-Signature` (HMAC-SHA256, compared in constant time) and rejects an `X-Octen-Timestamp` more than 300 seconds from now (`octen.WithWebhookTolerance` changes that). It needs no client or API key. `Data.Webhook.Secret` is an `octen.WebhookSecret`, which prints masked with `fmt` so it does not end up in logs; use `string(secret)` to store it. In run items and events, `Changed` maps each output schema field to its change; `Previous` and `Current` are `json.RawMessage` because they can be a JSON string, number or boolean.

### Search Agent API

The Search Agent answers a question with cited sources, as Markdown or as JSON that matches your schema. `Create` submits a task and returns its `TaskID` right away; `Get` reads the task until `Status` is `succeeded`, `failed` or `cancelled`.

```go
task, err := client.SearchAgent.Create(ctx, octen.SearchAgentCreateParams{
	Messages: []octen.SearchAgentMessage{{Role: "user", Content: "Who won the 2025 Nobel Prize in Physics?"}},
	Tier:     octen.String("low"),
})
if err != nil {
	log.Fatal(err)
}
result, err := client.SearchAgent.Get(ctx, task.TaskID)
for err == nil && (result.Status == "queued" || result.Status == "running") {
	time.Sleep(3 * time.Second)
	result, err = client.SearchAgent.Get(ctx, task.TaskID)
}
if err != nil {
	log.Fatal(err)
}
if result.Status == "succeeded" && len(result.Choices) > 0 && result.Choices[0].Message != nil {
	fmt.Println(result.Choices[0].Message.Content)
	for _, a := range result.Choices[0].Message.Annotations {
		if a.URLCitation != nil {
			fmt.Println(a.URLCitation.URL)
		}
	}
} else {
	fmt.Println(result.Status, result.Error)
}
```

- `Tier`: `auto` (the API default, billed by actual usage), `low`, `medium` or `high` (more search depth, cost and time in that order).
- `ResponseFormat: &octen.SearchAgentResponseFormat{Type: octen.String("json_schema"), Schema: schema}` returns the answer as JSON text in `Message.Content`; `Schema` must have a top-level `"type": "object"`.
- `PreviousTaskID: octen.String(task.TaskID)` asks a follow-up in the same conversation.
- `Content` is a string or a `[]octen.SearchAgentTextContentBlock`.
- `Create` is retried only on HTTP 429 or a dial or DNS error, since each call starts a new task. An unknown or expired task id returns an `*APIError` with `StatusCode` 404.

| Method | Endpoint |
|---|---|
| `SearchAgent.Create(ctx, params)` | `POST /v1/agent` |
| `SearchAgent.Get(ctx, taskID)` | `GET /v1/agent/{task_id}` |

### Local validation

Before sending anything the SDK checks that `Query` is not blank (surrounding whitespace does not count) and rejects `NaN` and `±Inf` anywhere in the params, because `encoding/json` cannot encode them; both are reported as a `*ValidationError` with the offending field. Image and Video Search instead need exactly one input in `Inputs` (`Field` is `inputs`) whose `Type` is `text` or `image` for Image Search and `text` for Video Search (`inputs[0].type`); a text input needs non-blank `Data` (`inputs[0].data`) and no `URL` (`inputs[0].url`), and an image input needs exactly one of a non-blank `URL` or base64 `Data` (`inputs[0]`); Design Search needs a non-blank `Query` or a non-blank `Images.GroupID` (`Field` is `query`). Extract needs 1 to 20 entries in `URLs` (`Field` is `urls`), each not blank and at most 2048 characters, counted as Unicode code points (`urls[1]` names the offending entry). Embedding needs 1 to 1000 entries in `Input` (`Field` is `input`), none blank (`input[2]`), because the server accepts and bills a blank text. VL Embedding needs a non-blank `Model` (`model`; its value is checked by the server) and 1 to 20 items in `Input.Contents` (`input.contents`), each with exactly one of `Text`, `Image` or `Video` set to a non-blank string (`input.contents[0]`), as the API reference says. Apart from the input `Type` and these limits, it does not check value ranges, lengths or enum values (for example `Count` or `TimeRange`); out-of-range values come back from the server as a 400 and match `ErrBadRequest`. For Extract, an out-of-range `IncludeLinks.MaxLinks` or `Query` (over 500 characters), or an unknown `Mode`, `Format`, `Scope` or `IncludeHTML.Type`, comes back as a 400; the server adjusts an out-of-range `Timeout` or `MaxAgeSeconds` to the nearest bound instead.

Slices are omitted from the request when they are empty, so an empty slice cannot be sent explicitly.

## Request options

Each method takes optional `octen.RequestOption` values after the params:

| Option | Meaning |
|---|---|
| `octen.WithRequestTimeout(d)` | Timeout of each attempt of this call. Precedence: this option, then an explicit client `WithTimeout`, then the endpoint default (120 s for Broad Search; for Extract, the body's per-URL `Timeout` plus 90 s; 30 s otherwise) |
| `octen.WithRequestHeader(name, value)` | Extra header for this call, replacing a client header of the same name. `x-api-key` is refused with a `*ValidationError`; the key only comes from `WithAPIKey` or the `OCTEN_API_KEY` environment variable |

There is no per-call cancellation option: pass a `context.Context` and cancel it.

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
resp, err := client.Search.Search(ctx, octen.SearchParams{Query: "hello"},
	octen.WithRequestTimeout(10*time.Second))
```

## Client options

```go
client, err := octen.NewClient(
	octen.WithAPIKey("sk-..."),                // default: $OCTEN_API_KEY; NewClient fails if neither is set
	octen.WithBaseURL("https://api.octen.ai"), // default shown
	octen.WithTimeout(60*time.Second),         // per attempt; applies to every endpoint once set, Extract included
	octen.WithMaxRetries(3),                   // default 3 (at most 4 requests)
	octen.WithHeader("X-Trace-Id", "abc"),     // sent with every request; must not be x-api-key
	octen.WithHTTPClient(myHTTPClient),        // default: a fresh http.Client
)
```

- The timeout counts each attempt and includes reading the response body. Once `WithTimeout` is set it applies to every endpoint, Broad Search and Extract included; without it, Broad Search defaults to 120 s (it runs many sub-queries), Extract to its per-URL `Timeout` plus 90 s, and every other endpoint to 30 s. `WithRequestTimeout` beats both.
- Extract's default: the body's `Timeout` bounds each URL on the server, and a batch of up to 20 URLs needs headroom beyond it, so the SDK waits the per-URL value (clamped to 1 to 60 s like the server does, 30 s when unset) plus 90 s: 120 s by default, 150 s with `Timeout: octen.Int(60)`. A `WithTimeout` shorter than that (for example 30 s set for the search endpoints) also applies to Extract and can abort it while the server is still working; pass `WithRequestTimeout` to Extract in that case. A deadline on the `context.Context` you pass still applies and wins when it is shorter.
- Only the `x-api-key` header carries credentials. Redirects are never followed (a redirect is reported as an `*APIError`), so the key cannot be forwarded to another host.
- The `User-Agent` is `octen-go-sdk/<version>`.
- `WithHeader` and `WithRequestHeader` can override `Content-Type`, `Accept` and `User-Agent`. Don't: the API expects JSON in both directions.
- `WithHTTPClient` does not modify the client you pass in: the SDK works on a copy and sets its own `CheckRedirect` on the copy. Leave `http.Client.Timeout` at 0 there; see [Retries and timeouts](#retries-and-timeouts).
- Invalid options (no key, a malformed `WithBaseURL` or one with `user:password@`, a query, a fragment or a port outside 1-65535, a timeout that is not greater than 0, a negative retry count, an invalid header name, a header value or API key with a control character other than tab, a nil `http.Client`) make `NewClient` return a `*ValidationError` whose `Field` names the option. A bad per-call option is returned by the method call the same way.

## Errors

The SDK defines four error types and five sentinels:

| Situation | Error |
|---|---|
| 401 | `*APIError`, `errors.Is(err, octen.ErrAuthentication)` |
| 403 (no permission, insufficient balance) | `*APIError`, `octen.ErrPermissionDenied` |
| 400, 422 | `*APIError`, `octen.ErrBadRequest` |
| 429 (retries used up, or `Retry-After` above 60 s) | `*APIError`, `octen.ErrRateLimit`; `RetryAfter` is set when the header was valid |
| 5xx (500, 502, 503, 504 once retries are used up, or a 503 whose `Retry-After` is above 60 s; any other 5xx at once) | `*APIError`, `octen.ErrServer` |
| Any other non-2xx; a 2xx that is not a usable result (see below) | `*APIError`, matches no sentinel |
| An attempt exceeded its timeout | `*TimeoutError` |
| Network error | `*ConnectionError` (the cause is in `Err`) |
| Rejected by the SDK before sending | `*ValidationError` (has `Field`) |
| Your own context was cancelled or hit its deadline | an error wrapping `context.Canceled` or `context.DeadlineExceeded` |

A 2xx response counts as a failure when the body is not a non-empty JSON object (HTML, an array, `{}`, an empty body) or when it carries a numeric `code` other than 0. A 2xx whose body is a successful envelope but cannot be decoded into the typed response (the server sent a type the OpenAPI spec does not describe) is also an `*APIError`, with a `Message` starting `decode response:` and the raw body in `Body`.

```go
resp, err := client.Search.Search(ctx, octen.SearchParams{Query: "hello"})
if err != nil {
	var apiErr *octen.APIError
	var timeoutErr *octen.TimeoutError
	var connErr *octen.ConnectionError
	switch {
	case errors.As(err, &timeoutErr):
		// Check this first: an SDK timeout also satisfies errors.Is(err, context.DeadlineExceeded).
		log.Println("attempt timed out after", timeoutErr.Timeout)
	case errors.As(err, &connErr):
		// Before the context check: on Go 1.23 and newer an http.Client.Timeout also satisfies context.DeadlineExceeded.
		log.Println("network error:", connErr.Err)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		// Your own context ended.
		log.Println("stopped:", err)
	case errors.Is(err, octen.ErrRateLimit):
		if errors.As(err, &apiErr) && apiErr.RetryAfter != nil {
			log.Println("slow down, retry after", *apiErr.RetryAfter)
		}
	case errors.As(err, &apiErr):
		// StatusCode, Code (*float64), Message, RequestID, Body (raw bytes).
		log.Println(apiErr.StatusCode, apiErr.Message, apiErr.RequestID)
	default:
		log.Fatal(err) // *ValidationError
	}
	return
}
_ = resp
```

Check for `*TimeoutError` with `errors.As` before anything else. `errors.Is(err, context.DeadlineExceeded)` is also true for it, and, on Go 1.23 and newer, for a `*ConnectionError` caused by a non-zero `http.Client.Timeout`; only the `*TimeoutError` and `*ConnectionError` targets tell those apart from the deadline of a context you passed in.

`APIError.Message` is taken from the response body's `msg`, `message`, `detail` or `error` field (the first non-empty string, in that order; when `error` is an object, the same keys are searched inside it), else the first 500 UTF-16 code units of the body (characters for most text), else `HTTP <status>`. A redirect (3xx) instead gets a message saying that redirects are not followed and to check the base URL. `RequestID` comes from the `x-request-id` header, else the body's `request_id`, and is empty when the response has neither; quote it when contacting support. `Error()` reads `octen: <status> <message>` for API errors.

## Retries and timeouts

**Retried automatically** (up to `WithMaxRetries` times, default 3):

- HTTP 408, 429, 500, 502, 503 and 504. Every other status, including the other 5xx such as 501 and 505, fails at once.
- Network errors that happen before the request is sent: a failure while dialling (a `*net.OpError` whose `Op` is `dial`) or a DNS error (`*net.DNSError`).

**Waiting between attempts:** `1 s * 2^(n-1)` before retry `n`, plus up to 25% random jitter, at most 60 s. A `Retry-After` header (whole seconds or an HTTP date) is honoured on 429 and 503 only; if it asks for more than 60 s the SDK stops and returns the error at once. `APIError.RetryAfter` is set for 429 responses only, rounded up to whole seconds.

**Not retried:**

- An SDK timeout (`*TimeoutError`). The server may have finished and billed the request by then, so a blind retry could bill twice. The caller decides whether to resend.
- Cancellation or a deadline of your own context: the SDK stops immediately.
- Network errors after the request was sent (a connection reset mid-response, an edge gateway recycling the connection) and any network error that is not a dial or DNS failure.
- Other 4xx statuses.
- For Monitor writes (`Create`, `Update`, `Delete`, `Trigger`), a 408 or 5xx: only a 429 or a dial or DNS error is retried. See [Monitor API](#monitor-api).

**Timeouts.** Each attempt gets its own timeout, which covers connecting, sending, and reading the whole response body. Precedence: `WithRequestTimeout`, then an explicit `WithTimeout`, then the endpoint default (30 s; 120 s for Broad Search; the per-URL `Timeout` plus 90 s for Extract). A shorter deadline on your context always wins.

**`http.Client.Timeout`.** If you pass a client with `WithHTTPClient`, leave its `Timeout` at 0 and use the SDK timeouts instead. A non-zero `Timeout` also applies on top of them; when it fires it surfaces as a `*ConnectionError`, not a `*TimeoutError`, it is never retried (not even while dialling), and on Go 1.23 and newer it also satisfies `errors.Is(err, context.DeadlineExceeded)`.

**Idempotency-Key.** Do not add an `Idempotency-Key` or `X-Idempotency-Key` header with `WithHeader` or `WithRequestHeader`. Go's `net/http` treats a POST that carries either one as replayable and may resend it on its own when a reused connection turns out to be broken, outside the SDK's retry rules. The API does not support idempotency keys, so such a replay can bill the request twice.

**Known residual risk of double billing.** The API has no idempotency keys yet, so these situations can bill a request twice or bill a request that looked like it failed:

1. An edge gateway or load balancer returns 408, 502, 503 or 504 after the backend already succeeded; the retry then runs and is billed again.
2. The server records the billing event but fails while writing the response (for example the connection is recycled mid-response). You see a network error, the SDK does not retry it, but the call was billed.
3. Over HTTP/2 on Go 1.22 to 1.26, `net/http` itself resends a request whose stream the server or a proxy resets with `PROTOCOL_ERROR` before answering, whatever the SDK's retry settings; Go 1.27 and newer don't, and the SDK relies on that there, so an older `golang.org/x/net/http2` transport passed with `WithHTTPClient` can still resend. On Go 1.22 to 1.26 the SDK blocks this resend for Monitor writes and `SearchAgent.Create` once their headers were sent; they then fail with a `*ConnectionError` (the request may still have taken effect; for a Monitor write, check with `Get` or `List`). The other endpoints can still be resent and billed again.

Extract follows the same policy and is billed per successful URL. With the default of 3 retries a call is sent up to 4 times. Every retry that can bill follows a response the server already sent (408, 429, 500, 502, 503 or 504); dial and DNS failures are retried too, but those requests never reached the server and are not billed. So in the first case above, the URLs that succeeded can be billed once per attempt: up to 4 times, which for a batch of 20 URLs at the `advanced` rate is up to 80 advanced URL charges. `octen.WithMaxRetries(0)` sends each call once.

For billing-sensitive jobs, use `octen.WithMaxRetries(0)` and handle retries yourself. Server-side idempotency keys are the proper fix and are not available yet.

## Differences from the Python SDK

Compared with `octen-py` 0.13.1:

| Area | `octen-py` | `octen-go` |
|---|---|---|
| Parameter validation | Checks value ranges (such as `count`) locally | Checks only the required inputs (a non-blank `Query`, one Image or Video Search input, 1 to 20 Extract `URLs`, the Embedding and VL Embedding items) and that numbers are finite; ranges are checked by the server (400) |
| Image Search input | `query=` or `image_url=` keyword (or a raw `inputs=` list) | One `ImageSearchInput` in `Inputs` |
| Video Search input | `query=` keyword | One `VideoSearchInput` in `Inputs` |
| Unknown keys in nested request objects | Top level rejected, nested `highlight` / `full_content` allowed | Not possible: requests are typed structs |
| Client timeout | Retried by default; with `retry_after_send=False` raised at once, except connect and pool timeouts, which never reached the server and are always retried | Not retried |
| `Retry-After` | 429 only | 429 and 503; above 60 s no retry |
| Network errors | Retried by default; with `retry_after_send=False` only errors before the request is sent (connect failures) are retried | Only errors before the request is sent (dial and DNS) |
| Opting out of re-sending after send | Keyword-only client option `retry_after_send` (default `True`) | No option; never re-sends after a timeout, a cancelled context or a connection dropped after sending |
| `request_sent` on errors | `OctenTimeoutError` and `OctenConnectionError` carry `request_sent` (`False`, `True` or `None`) | Not exposed |
| 2xx responses | Checks only the top-level fields each endpoint's model requires (always a `data` object); the contents of `data` are returned as plain dicts, not validated | Judged only by the rules under [Errors](#errors), plus decoding into the typed response |
| Error classes | Dedicated classes for 401 and 429 | Also 403, 400/422 and 5xx sentinels |
| Auth headers | `x-api-key` and `Authorization: Bearer` | `x-api-key` only |
| Deprecated `topic` parameter, and `html_snippet` on Image Search | Still present | Not exposed |
| Broad Search timeout | 30 s like every endpoint | 120 s, separate default, unless a client timeout is set explicitly |
| Extract call | `client.extract.extract(urls=[...], ...)` with keyword arguments, plus `simple_extract(url)` | `client.Extract.Extract(ctx, octen.ExtractParams{URLs: ...})`; no single-URL shortcut |
| Extract local checks | `urls` (1 to 20, each non-empty and at most 2048 characters), `query` length, `timeout` (1 to 60), `max_age_seconds` (not negative), `include_links.max_links` (1 to 1000) and the `mode`, `format` and `scope` values | `URLs` only (1 to 20, each non-blank and at most 2048 characters); the rest is left to the server, which rejects or adjusts it as described under [Local validation](#local-validation) |
| Extract HTTP timeout | The client's timeout (30 s by default) unless `request_timeout=` is passed; the docs suggest raising it for `advanced` / `auto` | Derived from the per-URL `Timeout`: 120 s by default, 150 s with `Timeout` 60, unless a client or per-request timeout is set |
| Extract response | `items` parses each result into a model (and raises on a malformed row); helpers such as `successful_by_mode`, `standard_urls`, `advanced_urls` | Typed structs; read `Data.Results` and `Meta.Usage` directly |
| Embedding call | `client.embedding.create(input=..., ...)` takes a single string or a list; also accepts `truncation`, which is not in the API reference and which the server ignores (sent only when passed); helpers `embed_query`, `embed_documents` and `get_embeddings()` | `client.Embedding.Create(ctx, octen.EmbeddingParams{Input: ...})` with the request body as in the API reference; `Input` is always a slice; no helpers |
| Embedding local checks | Non-blank items, the `model` and `input_type` values, `dimension` at least 1 | `Input` only (1 to 1000 non-blank items) |
| VL Embedding call | `client.vl_embedding.create(model=..., contents=[...], ...)`, with `contents` at the top level | `client.VLEmbedding.Create(ctx, octen.VLEmbeddingParams{Model: ..., Input: octen.VLEmbeddingInput{Contents: ...}})` as in the API reference |
| VL Embedding local checks | One of text, image or video per item, 1 to 20 items, at most 5 images and 1 video, the `model` value, `dimension` against the model's maximum, `fps` 0 to 1 | A non-blank `Model` and the items (1 to 20, each with exactly one non-blank text, image or video); the model name, counts and ranges are checked by the server |
| VL result `type` | `vl` or `fusion`; any other value fails validation | Returned as given |
| Search Agent call | `client.search_agent.create(messages, tier=..., response_format=..., previous_task_id=...)` with keyword arguments | `client.SearchAgent.Create(ctx, octen.SearchAgentCreateParams{...})` with the request body as in the API reference |

Because the Python SDK by default retries more situations (client timeouts and every network error), it carries the double-billing risks described above and more unless `retry_after_send=False` is set.

## Differences from the TypeScript SDK

Behaviour is aligned with `@octen.ai/sdk`. The differences are:

- A 2xx whose body is a successful envelope but does not decode into the typed response returns an `*APIError` (`decode response: ...`) that matches no sentinel. The call was billed, and the data is in `Body`, the raw response bytes; do not retry it. The TypeScript SDK does not check response structure and returns such a body untyped.
- The API key is trimmed of surrounding whitespace, and an empty or blank `WithAPIKey` falls back to `OCTEN_API_KEY`. The TypeScript SDK rejects an explicit empty key.
- Every network error while dialling is retried (a refused connection, a dial timeout of the transport's dialer, an unreachable network or host), and so is every DNS error. The TypeScript SDK retries only `ECONNREFUSED`, `ENOTFOUND` and `EAI_AGAIN`.
- Monitor `Update` takes `octen.Nullable` fields where the TypeScript SDK uses `null`, and a webhook secret is an `octen.WebhookSecret` that prints masked. `VerifyWebhook` is synchronous and returns an error; the TypeScript `verifyWebhook` returns a promise.
- A `Retry-After` HTTP date is parsed strictly with `http.ParseTime` (RFC 1123, RFC 850 or ANSI C format); anything else falls back to the normal backoff. The TypeScript SDK passes any value shaped like an HTTP date to `Date.parse`, which is more lenient.

Everything else that differs follows from Go: methods take a `context.Context` instead of an `AbortSignal`, errors are values matched with `errors.Is` and `errors.As`, and request fields are typed structs.

## Versioning and releasing

The SDK follows semantic versioning. Before 1.0, a minor release may contain incompatible changes; they are listed in [CHANGELOG.md](CHANGELOG.md). Published versions are permanent in the Go module proxy and cannot be deleted; a bad release is withdrawn by adding a `retract` directive to `go.mod` in a later release.

To release, tag `vX.Y.Z` on `main` after CI is green; the release workflow reruns the CI checks (including staticcheck on the latest Go) on Go 1.22 and the latest Go, checks the tag against `octen.Version` and that the commit is on `main`, then warms the module proxy.

## Development

```bash
go vet ./...
go test -race -count=1 ./...
OCTEN_LIVE=1 OCTEN_API_KEY=... go test -count=1 -run TestLive ./...   # real, billed calls
OCTEN_LIVE=1 OCTEN_LIVE_VIDEO=1 OCTEN_API_KEY=... go test -count=1 -run TestLive ./...   # also Video Search (beta access needed)
go run ./internal/tools/specdrift   # compares the live OpenAPI spec with testdata/openapi.json
```

`testdata/openapi.json` is a snapshot of the public OpenAPI spec that the contract test compares the types against. A weekly workflow runs `specdrift` and fails when the schemas of the thirteen endpoints change upstream, or the values the SDK relies on (the item bounds it checks, including Embedding's `input` and VL Embedding's `input.contents`, the one-value-per-item rule of VL content, the `urls` limits of Extract and its per-URL `timeout` default and range); it never rewrites the snapshot. [testdata/README.md](testdata/README.md) describes the snapshot and how to update it.

## License

MIT
