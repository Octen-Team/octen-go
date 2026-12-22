# testdata

## openapi.json

Snapshot of the public Octen OpenAPI spec.

- Source: https://docs.octen.ai/api-reference/openapi.json
- Downloaded: 2026-11-17, copied byte-for-byte from the TypeScript SDK's snapshot of the same day
- Extended: 2026-11-21, the `/search-premier` and `/design-search` operations and the `Design*` schemas were copied in from the live spec of that day; the rest of the file was left as it was
- Replaced: 2026-11-30, downloaded again from the live spec when the Monitor API was added; it matched a copy taken earlier that day
- Replaced: 2026-12-07, downloaded again from the live spec (Business Search records, Monitor run filters `only_changed` and `only_notified`, `pause_reason` on list items, `type` on update, `rule.unknown`; `places.max_reviews` is not in it)
- Replaced: 2026-12-14, downloaded again from the live spec (Extract `include_html` and `results[].html`, the Sense operation, `query` up to 1000 characters for Search and Broad Search, Image Search `count` up to 30, model `openai/gpt-6.3-astra`)
- Replaced: 2026-12-22, downloaded again from the live spec (Extract `include_brand`, `results[].brand` and `include_html.type` `sanitized`; Place Search `places.mode` and `places.sort`; `user_location` on Web Search, Web Search Premier and Image Search; video generation parameters)
- One edit: the `streamContentDelta` example in `/v1/messages` carried a Chinese weather sentence (`delta.text`); it was translated to English when the snapshot was taken (this repository is English-only). Since 2026-12-07 it reads "Beijing is cloudy turning sunny today, with a high of 32 degrees.", the same text as the other Octen SDKs. Re-apply that change after a re-download.

The contract test (`contract_test.go`) compares the request and response types of the search, Extract and Embedding endpoints and of the nine Monitor operations against this file.
The weekly spec-drift workflow (`internal/tools/specdrift`) compares it with the live spec and reports drift, but never overwrites it.
The `/extract` operation and the `Extract*` schemas were already in the 2026-11-17 download; on 2026-11-22 they still matched the live spec, so the file was not changed for Extract.
Update it by hand: download it again, update the date above, then fix the types or `known_diffs.json`.

## known_diffs.json

Fields the SDK has but the snapshot lacks. Each entry is `{ "path": "<SchemaName>.<dotted.path>", "reason": "..." }`
and must carry a non-empty reason. Array items are written `field[]`, union variants `field[]{tag}`.
An entry that no longer matches an SDK-only field fails the contract test and must be removed.

## error_cases.json

Shared with the TypeScript SDK, which holds an identical copy: each case is an HTTP status, headers and body,
and the expected outcome: success, or the error class, code, message, request ID and Retry-After. `envelope_test.go` runs every case
against the 2xx success judgement and error extraction. Change both copies together.
