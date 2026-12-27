# 0089. Keep indexed body search and verify references beyond the first page

## Status

Accepted for v1.

## Decision

Keep the existing SQL and Go search paths. Do not add ripgrep as a Track runtime
dependency. The three implementations recovered the same documents in the
comparison below. The current SQLite path was faster for each query here and
already participates in Track's consistent read snapshot. File traversal alone
would still need to handle document identity, skipped files, legacy footers,
metadata and ranking across vaults.

Preserve the [title, body and filename order](../spec/agent-workflows.md)
and the shared result limit. A caller that already knows the target should take
a more direct route.

1. Use an explicit vault, ID, version or section supplied with a reference.
   For a filename or an ID, use `search --scope path` or read that ID with
   `cite`. Preserve the vault name since two vaults can use the same ID.
2. Resolve a known title with `resolve --term` and verify the returned document.
   Use a title search for discovery when the spelling is uncertain.
3. For an asserted passage, run a body search and verify the original text.
   One result represents one document. The snippet can show only one line,
   even when several passages match. Relevance and recency cannot establish
   whether a document is the intended source.

A negative conclusion requires enough coverage. If `truncated` is true and
the answer still depends on unseen candidates, choose the relevant scope,
vault or kind first. Use another distinguishing term only if the evidence
requires it. If the result is still capped, raise `--limit` and check the
new response. A larger limit reruns from the beginning. Never assume that
a fixed second limit is exhaustive. Stop when the requested evidence has been
verified or report the remaining gap. An exact total needs the full set.

Handle `cache_pending`, partial reads and unavailable vaults separately.
Refresh an uninitialized cache and check the reported files or vaults
before retrying an incomplete read. Raising the limit cannot repair a failed
read. See the [CLI contract](../spec/agent-workflows.md) for the response fields.

## What the first 50 results can hide

The test generated 363 pages containing `承認済み`. Exactly 33 had that text
on a line by itself. The other 330 repeated `承認済み一覧` three times. BM25
ranked all 33 exact lines outside the first 50 results. The CLI indicated
`truncated: true`. Retrying with the full candidate count recovered every
ID in the same order, and checking line boundaries recovered all 33 pages.

The CLI implements substring search. Whole-line matching here is a stricter
consumer requirement. Filtering only the first page would have lost **every**
exact line despite complete recall from the underlying index. Check the full
candidate set before concluding that no exact line exists.

## Reproduce the comparison

With Go and ripgrep on PATH, run these commands from the repository root.
The opt-in test uses a fresh temporary vault, config and cache. It clears
inherited Track overrides, including vault registrations.

```sh
work=$(mktemp -d)
go build -o "$work/track" ./cmd/track
TRACK_COMPARE_CLI="$work/track" go test -count=1 -v ./internal/track/search -run '^TestBodySearchComparison$'
```

The fixture contains 1,024 UTF-8 Markdown pages with varying lengths and
1,700,976 body bytes. IDs increase with modification time. The generator
records the expected IDs as it inserts matches and distractors. All queries
use literal, uncased Japanese with LF line endings. Each backend returns one
ID per matching document from the same bodies.

- SQLite uses the production bigram and trigram FTS5 paths. A single
  character cannot form either token, so `京` uses SQLite `instr`.
  Whole-line verification reads every substring candidate from that snapshot.
- Go scans the same cached bodies with Track's scan predicate or the same
  whole-line check. It orders by recency.
- ripgrep runs once per query on just the Markdown directory. It uses fixed
  strings, includes ignored and hidden files, and uses `--line-regexp` for
  the whole-line case. The harness sorts its unordered file IDs by recency.

## Local measurements

The run used macOS 27.3 on Apple M6, Go 1.27.5 and ripgrep 15.2.0. Durations
are medians in milliseconds over 11 runs after one warm-up. Each backend
column measures the full result set. SQLite and Go run in process. The
ripgrep measurement includes child startup and parsing. The last column
measures a separate `track search --cached --scope body` process, including
startup, the default first page, snippets and JSON decoding.

| Query and requirement | Expected pages | SQLite | Go scan | ripgrep | Cached CLI |
| --- | ---: | ---: | ---: | ---: | ---: |
| `京` inside `東京都` | 256 | 2.35 | 7.95 | 12.24 | 33.54 |
| `検索` inside `検索の条件` | 204 | 0.36 | 7.66 | 10.60 | 21.60 |
| `備忘録` inside `日次備忘録の共有` | 113 | 0.22 | 8.54 | 11.66 | 22.47 |
| `承認済み` as a whole line | 33 | 2.05 | 2.34 | 11.23 | 21.66¹ |
| `未発見` absent | 0 | 0.05 | 7.57 | 10.87 | 20.02 |

¹ The CLI column measures retrieval of the first 50 substring candidates only.
The three backend columns include whole-line verification.

All three full result sets had zero missing or extra IDs for every query.
The SQLite top ten shared 10, 0, 1 and 4 IDs respectively with the ten newest
matches for the four positive cases. The CLI's initial page agreed with the
SQLite prefix in every case. Overlap measures how ranking changes the visible
set. The synthetic corpus cannot measure a reader's relevance preferences.

### Index cost

An initial `track search --refresh-only` took 421 ms. The main database was
4,415,488 bytes, including metadata and other indexes. An unchanged refresh
took 73 ms and a refresh after one edit took 442 ms at the median. The edit
timing excludes the write. The test verifies each newly published marker.
A changed file triggers a full reconciliation, so a single edit can cost about
as much as initial population. These are whole-CLI costs shared by both cached
paths. They do not isolate FTS maintenance. ripgrep builds no persistent index
and instead visits the files on each query.

The measurements cover a warm synthetic corpus on one machine. Revisit this
decision if real vaults show a different bottleneck. Profile reconciliation
and process startup separately before attributing their cost to matching.
