import csv
import json
import unittest
from pathlib import Path

from prepare import daily_counts

HERE = Path(__file__).parent


class DailyCountsTest(unittest.TestCase):
    def setUp(self):
        with (HERE / "coverage.csv").open(encoding="utf-8", newline="") as calendar:
            self.days = list(csv.DictReader(calendar))
        self.park = {
            "entity": "bulletin",
            "url": "https://example.invalid/park",
            "title": "Park opens",
            "time": "2026-10-02T01:30:00+09:00",
        }

    def test_duplicates_midnight_and_partial_coverage(self):
        events = [
            self.park,
            dict(self.park, time="2026-10-01T16:30:00Z"),
            dict(self.park, url="library", time="2026-10-01T23:00:00Z"),
            dict(self.park, url="bridge", time="2026-10-02T00:00:00Z"),
            dict(self.park, url="market", time="2026-10-03T10:00:00Z"),
            dict(self.park, url="concert", time="2026-10-05T08:00:00Z"),
        ]
        expected = (HERE / "daily.jsonl").read_text(encoding="utf-8").splitlines()
        actual = list(daily_counts(reversed(events), reversed(self.days)))
        self.assertEqual(actual, [json.loads(line) for line in expected])

    def test_rejects_incomplete_or_duplicate_calendar(self):
        for days in (self.days[1:], self.days + self.days[:1]):
            with self.assertRaises(ValueError):
                list(daily_counts([self.park], days))

    def test_rejects_ambiguous_input(self):
        for other in (
            dict(self.park, title="Revision"),
            dict(self.park, url="naive", time="2026-10-01T16:30:00"),
            dict(self.park, url="late", time="2026-10-06T00:00:00Z"),
        ):
            with self.assertRaises(ValueError):
                list(daily_counts([self.park, other], self.days))


if __name__ == "__main__":
    unittest.main()
