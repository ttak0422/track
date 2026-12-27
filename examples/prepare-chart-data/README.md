# From feed entries to a daily chart

This offline example counts unique items in a synthetic bulletin. The producer
decides what counts as a publication and which days have complete coverage.
Track draws the daily totals and computes a two-row mean for this chart.

## Render the prepared data

From the Track repository root, run the following commands with `track` on
`PATH`. The chart reads [daily.jsonl](daily.jsonl) beside its spec.

```sh
example=examples/prepare-chart-data
out=$(mktemp -d)
track render --spec "$example/daily.viewspec.json" --out "$out/daily.svg" --renderer svg
```

## Reproduce the data

Use Python 3.9+ and [Track Lab's RSS converter](https://github.com/ttak0422/track-lab/blob/main/docs/spec/fetch.md#rss-and-atom).
The converter reads [a local XML file](feed.xml). It never needs to visit the
sample links. Run from the repository root in a shell with `track-fetch-rss`
and `track` on `PATH`.

```sh
set -eu
example=examples/prepare-chart-data
out=$(mktemp -d)
track-fetch-rss --url "$example/feed.xml" --entity bulletin --out "$out/events.jsonl"
python3 "$example/prepare.py" < "$out/events.jsonl" > "$out/daily.jsonl"
cmp "$example/daily.jsonl" "$out/daily.jsonl"
cp "$example/daily.viewspec.json" "$out/"
track render --spec "$out/daily.viewspec.json" --out "$out/daily.svg" --renderer svg
```

Expect six events, none skipped, and five plotted rows. `cmp` should print
nothing. In a real collection, investigate skipped entries and failed fetches
before declaring coverage complete.

## Check the calculation

[prepare.py](prepare.py) expects this single feed and a five-day reporting
period. [coverage.csv](coverage.csv) independently records which days were
fully collected. Each day runs from UTC midnight up to the next UTC midnight,
excluding the endpoint. The producer joins the daily counts to **every** day
in that calendar.

| October 2026 (UTC) | Unique entries seen | Coverage | Saved count | Two-row mean in the chart |
| --- | ---: | --- | ---: | ---: |
| 1 | 2 | Complete | 2 | — |
| 2 | 1 | Complete | 1 | 1.5 |
| 3 | 1 | Partial | Missing | — |
| 4 | 0 | Complete | 0 | — |
| 5 | 1 | Complete | 1 | 0.5 |

- The two “Park opens” entries have the same URL, title and instant. October 2
  at 01:30 in UTC+09:00 is October 1 at 16:30 UTC. Count the item once.
  The bridge announcement at exactly midnight belongs to October 2.
- The sample treats a URL as a unique publication ID. Conflicting versions
  fail the run. A different source may require an explicit revision key.
- The partial capture on October 3 gives no reliable total. The producer
  writes `null` with `missing_reason`. October 4 has confirmed coverage, so
  its count is zero.
- The [View Spec](daily.viewspec.json) draws a line for the counts and bars for
  the `window: 2` mean. Each average needs two adjacent numeric readings. The
  two means are isolated, so bars make both visible. Removing a missing day
  would change which readings are adjacent. The mean stays in the chart and
  leaves both JSONL files intact.

Run the example's checks with `python3 -B -m unittest discover -s examples/prepare-chart-data`.
