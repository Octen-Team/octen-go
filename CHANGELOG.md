# Changelog

## Unreleased

## 0.8.4

Request and response types now match the public API reference of 2026-12-22 (`testdata/openapi.json`).

### Added

- Extract `IncludeBrand` (`include_brand`): set it to `&octen.ExtractBrandOptions{}`, sent as `{}`, to get the brand information detected on each successful page in `ExtractResult.Brand`: name, color scheme, logo, colors, fonts and the detection confidence. A successful result without a brand has a nil `Brand`, and `Meta.Warning` names the URL. New types: `ExtractBrandOptions`, `ExtractBrand`, `ExtractBrandLogo`, `ExtractBrandColors`, `ExtractBrandFont` and `ExtractBrandConfidence`.
- Extract `ExtractHTMLOptions.Type` `"sanitized"`: the page's HTML without scripts and script-related content such as inline event handlers.
- Place Search `PlaceCardOptions.Mode` (`"standard"` or `"lite"`) and `PlaceCardOptions.Sort` (`"relevance"` or `"distance"`, nearest first, which requires `Latitude` and `Longitude`).

### Fixed

- `specdrift` compares request objects that have no properties, and a live schema it does not support no longer stops it from comparing the others. It still stops when it cannot read a request value the SDK relies on, such as Extract `urls`.

## 0.8.3

### Added

- `user_location` (the approximate location of the user) on Web Search, Web Search Premier, Broad Search (`search_options`) and Image Search: a `UserLocation` field on `SearchParams`, `WebSearchOptions` and `ImageSearchParams`, with `Type` (`"approximate"`), `City`, `Region`, `Country` (a two-letter ISO 3166-1 alpha-2 code or a country name) and `Timezone`. `UserLocation` is an alias of `PlaceUserLocation`, so a value built for Place Search can be reused as is. Request bodies without it do not change.

## 0.8.2

### Added

- Extract `IncludeHTML` (`include_html`): set it to `&octen.ExtractHTMLOptions{Type: octen.String("raw")}` (or `&octen.ExtractHTMLOptions{}`, sent as `{}`) to get each successful page's full HTML as fetched in `ExtractResult.HTML.Content`. Up to 10 MiB per URL is returned and a request returns at most 50 MiB; a page with no HTML has a nil `HTML` and the reason in `Meta.Warning`. New types: `ExtractHTMLOptions` and `ExtractHTML`.

## 0.8.1

### Fixed

- On Go 1.22 to 1.26, `net/http` no longer resends a Monitor write (`Create`, `Update`, `Delete`, `Trigger`) or `SearchAgent.Create` after its HTTP/2 headers were sent and the server or a proxy reset the stream with `PROTOCOL_ERROR`; the call fails with a `*ConnectionError` instead of possibly creating a second monitor or task. On these versions such a call also fails, rather than being resent, when the stream is refused (`REFUSED_STREAM`, or a `GOAWAY` that leaves it out) after its headers were sent, and, when the SDK can't see the request's own TLS (an `http://` base URL, or a custom dialer that hides it) and so can't tell HTTP/1.1 from HTTP/2, when a write on a reused connection fails. To cover the calls without a body, `Monitors.Delete` and `Monitors.Trigger` end their HTTP/2 request with an empty DATA frame and no `content-length`, and `Monitors.Trigger` over HTTP/1.1 sends an empty chunked body instead of `Content-Length: 0`. Go 1.27 and newer don't resend after `PROTOCOL_ERROR`, so nothing changes there, and their safe resends of refused streams stay.
- A value that contains itself (such as a map placed inside itself in `SearchAgentResponseFormat.Schema`) now returns a `*ValidationError` instead of crashing the process with a stack overflow.
- `SearchAgentResponseFormat.Schema["type"]` is checked by its JSON value, so a named string type or a `json.RawMessage` that encodes to `"object"` is accepted.

## 0.8.0

### Added

- `Client.SearchAgent`, the Search Agent API: `Create` (`POST /v1/agent`) submits a task with `Messages`, `Tier`, `ResponseFormat` and `PreviousTaskID`, and `Get` (`GET /v1/agent/{task_id}`) reads it. `Create` is retried only on HTTP 429 or a dial or DNS error, since each call starts a new task. Local checks: at least one message, a known `Role`, `Content` as a string or `SearchAgentTextContentBlock` items, a known `Tier`, and an object `Schema` for `json_schema`. New types: `SearchAgentCreateParams`, `SearchAgentMessage`, `SearchAgentTextContentBlock`, `SearchAgentResponseFormat`, `SearchAgentResponse` and `SearchAgentTask`.

## 0.7.0

Request and response types now match the public API reference of 2026-12-07 (`testdata/openapi.json`).

### Breaking

- `PlaceCardOptions.MaxReviews` (`places.max_reviews`) is removed: it is not part of the public API reference. Remove it from your calls; the response types never modelled the reviews it returned.
- `MonitorListRunsParams.OnlyChanges` (`only_changes`) is removed; the API no longer documents it. Use `OnlyChanged` (`only_changed`) for runs with changes (`items_changed` > 0), or `OnlyNotified` (`only_notified`) for runs that generated events (`items_notified` > 0). Until 2026-12-03 the server filtered `only_changes` the way `only_notified` does; since then it treats it as `only_changed`.
- `MonitorUpdateParams.Name` is now `octen.Nullable[string]` instead of `*string`, like `Condition`, so it can be sent as `null`. Replace `Name: octen.String("x")` with `Name: octen.Value("x")`.

### Added

- Business Search records: `BusinessSearchParams.Records` (`BusinessRecordOptions`: `Enable`, `Count` 1 to 20, `Sources` with `"edgar"`) and `BusinessSearchData.Records` (`BusinessRecord`, `BusinessRecordEntity`, `BusinessRecordIdentifiers`): passages from SEC filings. Records are on by default; set `Enable: octen.Bool(false)` to leave them out.
- `MonitorListRunsParams.OnlyChanged` and `OnlyNotified`.
- `MonitorUpdateParams.Type`. A monitor's type can't be changed: sending the current type has no effect, a different one returns `400100`.
- `MonitorUpdateParams.Name` set to `octen.Null[string]()` or `octen.Value("")` regenerates the name from the updated settings.
- `MonitorListItem.PauseReason` (`user`, `fetch_failed` or `insufficient_balance`, returned only when paused).
- `MonitorRunItemRule.Unknown`: why a measurable condition couldn't be evaluated (such as `missing_field` or `eval_error`).
- `MonitorFieldChange.Previous` and `Current` are documented as possibly `null` (on the first run, or when extraction failed); they are `json.RawMessage`, which holds `null` as is.

## 0.6.0

- New service: `Client.Monitors`, the Monitor API, with all nine operations: `Create` (`POST /monitors`), `List` (`GET /monitors`), `Get`, `Update` (`PATCH`), `Delete`, `Trigger` (`POST /monitors/{id}/trigger`), `ListRuns`, `GetRun` and `ListEvents`. Request, response and query parameter types are checked against the public OpenAPI spec; `testdata/known_diffs.json` records that `Update` may rotate a webhook secret without a URL, as the server allows.
- `octen.Nullable[T]` (`octen.Null`, `octen.Value`) gives `Update` three states per field: unchanged (not sent), cleared (`null`) and set. It also decodes from JSON (`null` as `Null`, a value as `Value`, an absent field unset), so a saved patch reads back unchanged; `MonitorUpdateParams` and its topic and page parts decode into a fresh value, so reusing one does not resend an earlier patch's fields. It is used for `Condition`, `Webhook`, `Email`, `Metadata`, the `Topic` fields other than `Query`, and `Page.OutputSchema` (an empty list removes every field). `MonitorCreateResponse` and `MonitorUpdateResponse` print without their raw body, which holds the unmasked secret; `RawJSON()` still returns it.
- Local checks for Monitor requests (topic and page settings, URL format and length, counts and lengths from the spec, `Limit` and `PageNo` ranges, ids that are not blank, `.`, `..` or invalid UTF-8) return a `*ValidationError` before sending. Ids are escaped in the path.
- New: `VerifyWebhook(body, header, secret, ...)` verifies Monitor webhook signatures (HMAC-SHA256, 300-second timestamp tolerance, `WithWebhookTolerance`); failures match the new `ErrWebhookVerification`. `MonitorWebhookPayload` types the payload, and `WebhookSecret` prints masked.
- Monitor writes (`Create`, `Update`, `Delete`, `Trigger`) are retried only on HTTP 429 or a dial or DNS error, because the API has no idempotency key. A failure while reading a response body is never retried, since the request was sent. The other endpoints keep their retry policy. They also refuse an `Idempotency-Key` or `X-Idempotency-Key` header, which would let `net/http` resend them on its own.
- GET and DELETE requests, and a POST without a body, are sent without a body or `Content-Type`.
- `APIError` masks webhook signing secrets (`octen_whsec_…`) in `Message` and `Body`, so an error built from a create or update response that could not be used does not carry the secret into logs. `WebhookSecret` and the create and update responses are masked for every `fmt` verb, `%d` and `%x` included.
- `specdrift` now also covers the Monitor operations, their query parameters and the webhook payload, followed from the webhook operation (38 schemas). `testdata/openapi.json` is the live spec of 2026-11-30.

## 0.5.0

- New services: `Client.Embedding` (`Create`, `POST /embedding`) and `Client.VLEmbedding` (`Create`, `POST /vl-embedding`), with request and response types checked against the public OpenAPI spec. `TextContent`, `ImageContent` and `VideoContent` build VL content items.
- Local checks: Embedding's `Input` must hold 1 to 1000 non-blank strings; VL Embedding's `Model` must be non-blank and its `Input.Contents` must hold 1 to 20 items, each with exactly one non-blank `Text`, `Image` or `Video`. Image and video counts, `Dimension` and `FPS` are left to the server, as other ranges are.
- Both use the client's default timeout (30 s). A long video can take longer: pass `WithRequestTimeout` for that call.
- `specdrift` now also covers the two endpoints, including the `input` item limit, the VL contents limit and the one-value-per-item rule of VL content.

## 0.4.1

- Tests and docs for `result_type` on Web Search (`SearchParams.ResultType`) and Broad Search (`WebSearchOptions.ResultType`), which the SDK already sent. The request bodies are pinned (top level on `/search`, inside `search_options` on `/broad-search`), and the live matrix checks the `Meta.ResultType` echo on Web Search, an HTTP 400 naming `result_type` for an invalid value on both endpoints, and a pass-or-skip comparison of `standard` and `dynamic` highlights on Broad Search. The README shows both, and no request body changes.

## 0.4.0

Breaking: Image, Video and Design Search move from `Client.Search` to their own services, like Place Search, so the method layout matches the Python and TypeScript SDKs. The requests sent, the parameters and the responses are unchanged; only the call sites change. The old methods are removed.

| Before | Now |
|---|---|
| `client.Search.ImageSearch(ctx, params)` | `client.ImageSearch.Search(ctx, params)` |
| `client.Search.VideoSearch(ctx, params)` | `client.VideoSearch.Search(ctx, params)` |
| `client.Search.DesignSearch(ctx, params)` | `client.DesignSearch.Search(ctx, params)` |

## 0.3.0

- `Extract.Extract` (`POST /extract`) with `ExtractParams` and `*ExtractResponse`, checked against the public OpenAPI spec. Results are per URL (`Status`, `ErrorMessage`, `ResolvedMode`), and `Meta.Usage.SuccessfulByMode` gives what the call is billed for. `IncludeLinks: &octen.ExtractLinksOptions{}` is sent as `{}` and uses the server defaults.
- Local checks for Extract, reported as `*ValidationError` before anything is sent: `URLs` must hold 1 to 20 URLs, each non-blank and at most 2048 characters (Unicode code points). Other ranges are left to the server, as for the other endpoints.
- Extract's default timeout is its per-URL `Timeout` (clamped to 1 to 60 s, default 30) plus 90 s, so 120 s by default; `WithRequestTimeout` or an explicit `WithTimeout` takes precedence, as for `BroadSearch`, and a shorter context deadline still wins. Retries follow the existing policy; the README states what a retry can cost on a per-URL billed call.
- The contract test and the spec-drift check cover Extract; spec-drift also compares the `urls` limits (item bounds, item lengths and the description that states them) and the per-URL `timeout` default and range, which the SDK's checks and default timeout rely on.

## 0.2.0

- `Search.SearchPremier` for Web Search Premier (`POST /search-premier`). It takes `SearchParams` and returns `*SearchResponse`, like `Search`.
- `Search.ImageSearch` (`POST /image-search`) with `ImageSearchParams`; `Inputs` must hold exactly one text input or one image input, given as a public `URL` or base64 `Data`.
- `Search.VideoSearch` (`POST /video-search`) with `VideoSearchParams`; `Inputs` must hold exactly one text input. Video Search is an invite-only beta.
- `Search.DesignSearch` (`POST /design-search`) with `DesignSearchParams`: design references as image results (type, screenshot, group, design facts, snippet) plus web results. `Query` is optional when `Images.GroupID` is set, which returns the images of that page or deck in order.
- Local checks for the new endpoints, reported as `*ValidationError` before anything is sent: Image and Video Search need exactly one input of a supported `Type` (`text` or `image`; `text` only for video), a text input needs non-blank `Data` and no `URL`, and an image input needs exactly one of a non-blank `URL` or `Data`; Design Search needs a non-blank `Query` or `Images.GroupID`.
- The contract test and the spec-drift check cover the four new endpoints.

## 0.1.0

Initial release.

- `octen.NewClient` with `Search.Search`, `Search.BroadSearch`, `Search.NewsSearch`, `Search.BusinessSearch`, `Search.PulseSearch` and `PlaceSearch.Search`.
- Request and response types for the six endpoints, checked against the public OpenAPI spec by a contract test; `RawJSON()` on every response returns the body as received.
- `BusinessEntity` decodes `company` and `person` entities and keeps `Type` and `Raw` for any other `type`; `json.Marshal` writes `Raw` back, so a decoded response survives a marshal and unmarshal round trip.
- Error types `*APIError`, `*TimeoutError`, `*ConnectionError` and `*ValidationError`, and the sentinels `ErrAuthentication`, `ErrPermissionDenied`, `ErrBadRequest`, `ErrRateLimit` and `ErrServer` for `errors.Is`. `*TimeoutError` also matches `context.DeadlineExceeded`.
- A 2xx response is a failure when the body is not a non-empty JSON object or its `code` is a non-zero number; a successful body that does not decode into the typed response returns an `*APIError` starting `decode response:`.
- Automatic retries for HTTP 408, 429, 500, 502, 503 and 504, and for network errors that happen before the request is sent (dial and DNS failures); SDK timeouts, cancellation of your context and later network errors are not retried. Other 5xx statuses fail at once.
- Backoff of `1 s * 2^(n-1)` with up to 25% jitter, at most 60 s; `Retry-After` is honoured on 429 and 503 only, and a value above 60 s stops retrying.
- Default timeout of 30 s per attempt and 120 s for `BroadSearch`; precedence is `WithRequestTimeout`, an explicit `WithTimeout`, then the endpoint default. The timeout includes reading the response body.
- Client options `WithAPIKey` (falls back to `OCTEN_API_KEY`), `WithBaseURL`, `WithTimeout`, `WithMaxRetries`, `WithHeader` and `WithHTTPClient`; request options `WithRequestTimeout` and `WithRequestHeader`. `WithHTTPClient` works on a copy of the client you pass in.
- Local checks reject a blank query, `NaN` and infinite numbers, `x-api-key` in custom headers, invalid header names, header values and API keys with a control character other than tab, and a base URL with credentials, a query, a fragment or a port outside 1-65535.
- Redirects are not followed, so the API key is only ever sent to the configured base URL.
- Pointer helpers `Ptr`, `Int`, `String`, `Bool` and `Float64` for optional request fields.
- No dependencies outside the standard library; requires Go 1.22 or newer.
