"""Count the synthetic bulletin's distinct publications for five UTC days."""

import csv
import json
import sys
from collections import Counter
from datetime import date, datetime, timezone
from pathlib import Path


def daily_counts(events, calendar):
    days = [date(2026, 10, day) for day in range(1, 6)]
    coverage = {}
    for row in calendar:
        day = date.fromisoformat(row["day"])
        if day in coverage or row["coverage"] not in ("complete", "partial"):
            raise ValueError(f"duplicate day or unknown coverage for {day}")
        coverage[day] = row["coverage"]
    if set(coverage) != set(days):
        raise ValueError("expected exactly one coverage row per reporting day")

    publications = {}
    for event in events:
        if event["entity"] != "bulletin" or not event.get("url"):
            raise ValueError("expected a bulletin event with a URL")
        stamp = datetime.fromisoformat(event["time"].replace("Z", "+00:00"))
        if stamp.tzinfo is None:
            raise ValueError("event time needs a UTC offset")
        instant = stamp.astimezone(timezone.utc)
        if instant.date() not in coverage:
            raise ValueError(f"event outside reporting period: {instant}")
        # In this feed, one URL identifies one publication.
        key = event["url"]
        item = (instant, event["title"])
        if key in publications and publications[key] != item:
            raise ValueError(f"conflicting versions of {key}")
        publications[key] = item

    counts = Counter(instant.date() for instant, _ in publications.values())
    for day in days:
        complete = coverage[day] == "complete"
        sample = {
            "version": 1,
            "name": "published_items",
            "entity": "bulletin",
            "time": day.isoformat(),
            "value": counts[day] if complete else None,
            "unit": "items",
            "coverage": coverage[day],
        }
        if not complete:
            sample["missing_reason"] = "Incomplete feed capture"
        yield sample


if __name__ == "__main__":
    events = (json.loads(line) for line in sys.stdin if line.strip())
    with Path(__file__).with_name("coverage.csv").open(encoding="utf-8", newline="") as calendar:
        for sample in daily_counts(events, csv.DictReader(calendar)):
            print(json.dumps(sample, separators=(",", ":")))
