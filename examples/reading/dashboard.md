# Reading dashboard

```dashboard
title: Reading
```

## Reading log

| Book | Author | Pages | Status |
| --- | --- | ---: | --- |
| The Tale of X | Alice Napier | 320 | Done |
| Notes on Y | Bo Kimura | 192 | Done |
| The Craft of Z | Alice Napier | 448 | Reading |
| A Field Guide | Car O'Neil | 256 | Done |
| Unfinished W | Dai Sato | 288 | Unread |

## Pages by genre

```viewspec
{ "version": 2, "mark": "treemap", "title": "Pages by genre",
  "data": { "kind": "metric", "source": "genre-pages.jsonl" },
  "encoding": {
    "x": { "field": "name", "type": "nominal", "title": "Genre" },
    "size": { "field": "value", "title": "Pages" },
    "color": { "field": "value", "title": "Pages" } } }
```

## Pages by author

```viewspec
{
  "version": 2,
  "mark": "bar",
  "title": "Pages by author (ranking)",
  "data": { "kind": "metric",
    "records": [
      { "name": "Alice Napier",  "time": "2026-01-01", "value": 768 },
      { "name": "Dai Sato",      "time": "2026-01-01", "value": 288 },
      { "name": "Car O'Neil",    "time": "2026-01-01", "value": 256 },
      { "name": "Bo Kimura",     "time": "2026-01-01", "value": 192 }
    ] },
  "encoding": {
    "x": { "field": "value", "title": "Pages" },
    "y": [ { "field": "name", "type": "nominal", "title": "Author", "sort": "-value" } ]
  }
}
```
