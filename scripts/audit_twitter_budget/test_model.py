"""Offline experiment checks distinguish real invariants from modeled recall claims."""

import unittest
import json
from datetime import datetime, timedelta, timezone
from pathlib import Path

from model import captured_feed_report, simulate, synthetic_report


def events(count):
    """Create simultaneous searchable events with the usual one-minute debounce."""
    start = datetime(2026,9,15,tzinfo=timezone.utc)
    return [dict(id=str(i),seen_at=start.isoformat(),started_at=(start+timedelta(seconds=60)).isoformat(),removed_at=None) for i in range(count)]


class ModelTests(unittest.TestCase):
    """Pin scheduling deadlines, quota accounting, and constructed feed counterexamples."""

    def test_unpressured_final_search(self):
        """The two-minute policy searches at 1,3,...,15 minutes, not fifteen times."""
        row = simulate(events(1),"fixed_2m_window",1)
        self.assertEqual(row["search_count_min"],8)
        self.assertEqual(row["final_deadlines_missed"],0)

    def test_original_search_budget(self):
        """Unpressured current behavior still completes fifteen successful searches."""
        row = simulate(events(1),"current_15",1)
        self.assertEqual(row["search_count_min"],15)
        self.assertEqual(row["denied_attempts"],0)

    def test_fractional_start_does_not_double_final(self):
        """A final sweep is not preceded by a redundant search milliseconds earlier."""
        rows=events(1)
        rows[0]["started_at"]="2026-09-15T00:00:59.900000+00:00"
        result=simulate(rows,"fixed_2m_window",1)
        self.assertEqual(result["search_count_min"],8)

    def test_adaptive_reserves_without_assuming_future_arrivals(self):
        """The heuristic stays within its modeled quota even under overload."""
        result=simulate(events(5),"adaptive_window",1)
        self.assertEqual(result["denied_attempts"],0)
        self.assertEqual(result["final_deadlines_missed"],0)

    def test_pacing_does_not_create_capacity(self):
        """Scheduling eliminates simulated denials, not overload or deadline misses."""
        row = simulate(events(20),"paced_window",4)
        self.assertEqual(row["denied_attempts"],0)
        self.assertGreater(row["final_deadlines_missed"],0)

    def test_same_feed_independent_histories(self):
        """Quiet feeds retain content; rapid feeds need more depth when cadence slows."""
        cases=synthetic_report()
        self.assertEqual(cases["quiet"]["60"]["missed"],[])
        self.assertEqual(cases["quiet"]["120"]["missed"],[])
        self.assertGreater(len(cases["busy_same_cap"]["120"]["missed"]),len(cases["busy_same_cap"]["60"]["missed"]))
        self.assertEqual(cases["busy_deeper_cap"]["120"]["missed"],[])

    def test_known_stop_is_not_complete_recall(self):
        """Even a previously complete prefix does not prove late indexing cannot insert below it."""
        cases=synthetic_report()
        self.assertIn("late",cases["late_index_below_known"]["60"]["missed"])

    def test_transient_visibility_matters(self):
        """Fewer observations can miss content that disappears between searches."""
        cases=synthetic_report()
        self.assertNotIn("brief",cases["briefly_visible"]["60"]["missed"])
        self.assertIn("brief",cases["briefly_visible"]["120"]["missed"])

    def test_captured_prefix_preserves_pre_fix_baseline(self):
        """Keep the historical 13-versus-15 result; repaired Go-handler tests now require fifteen."""
        records = [json.loads(line) for line in Path("testdata/reference.ndjson").read_text().splitlines()]
        result = captured_feed_report(records)
        self.assertEqual(result["all_observed_scans"]["candidates"], 13)
        self.assertEqual(result["alternate_plus_final"]["candidates"], 15)


if __name__ == "__main__":
    unittest.main()
