import unittest
from measure import summarize


class ReportTest(unittest.TestCase):
    def test_tail_recovery(self):
        rows = [dict(sent=i/10, completed=i/10+.01, result="accepted") for i in range(10)]
        rows[4]["result"] = "503"
        result = summarize(rows, 1)
        self.assertAlmostEqual(result["recovered_at_s"], .51)
        self.assertAlmostEqual(result["p95_ms"], 10)
        self.assertEqual(result["error_pct"], 10)
        self.assertEqual(result["accepted_per_second"], 9)
        self.assertEqual(result["skipped"], 0)
        self.assertIsNone(summarize(rows[:-1], 1)["recovered_at_s"])

    def test_slow_failure_delays_recovery(self):
        rows = [dict(sent=i/10, completed=i/10+.01, result="accepted") for i in range(9)]
        rows.append(dict(sent=0, completed=2, result="transport"))
        self.assertIsNone(summarize(rows, 1)["recovered_at_s"])
        self.assertEqual(summarize(rows, 1)["p95_ms"], 2000)

    def test_no_requests(self):
        summary = summarize([], 1)
        self.assertIsNone(summary["error_pct"])
        self.assertIsNone(summary["p95_ms"])
        self.assertEqual(summary["skipped"], 10)
