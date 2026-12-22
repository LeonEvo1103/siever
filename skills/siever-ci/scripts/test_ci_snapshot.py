#!/usr/bin/env python3
"""Unit tests for ci_snapshot.py credibility guarantees."""
from __future__ import annotations

import json
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path

import ci_snapshot as snap


class TestCISnapshotCredibility(unittest.TestCase):
    def test_all_job_fetches_failed_never_reports_zero_minutes(self) -> None:
        now = datetime.now(timezone.utc).isoformat()
        runs = [{"id": i, "name": "CI", "event": "pull_request", "created_at": now, "updated_at": now, "run_attempt": 1} for i in range(10)]
        orig = snap.run_cmd
        try:
            def fake_run(cmd, cwd, timeout=30):
                if "/jobs?" in cmd[-1]:
                    return 1, "", "HTTP 403 rate limit"
                return 0, json.dumps({"workflow_runs": runs}), ""
            snap.run_cmd = fake_run
            res = snap.fetch_actions_telemetry("demo/repo", 30, 100, 10, Path("."))
        finally:
            snap.run_cmd = orig

        self.assertTrue(res["available"])
        self.assertFalse(res["job_sampling"]["jobs_available"])
        self.assertEqual(res["job_sampling"]["fetched_failed"], 10)
        self.assertEqual(res["job_sampling"]["fetched_ok"], 0)
        self.assertIsNone(res["sampled_total_job_min"])
        self.assertIsNone(res["sampled_total_job_sec"])
        self.assertEqual(res["jobs"], [])

    def test_step_timings_and_overhead_reconcile_without_regex_e2e(self) -> None:
        now_t0 = "2026-12-22T00:00:00Z"
        now_t1 = "2026-12-22T00:02:00Z"  # 120s job
        run_created = datetime.now(timezone.utc).isoformat()
        runs = [{"id": 42, "name": "Contract CI", "event": "push", "created_at": run_created, "updated_at": run_created, "run_attempt": 2}]
        jobs_payload = {
            "jobs": [{
                "name": "Composite Job", "conclusion": "success", "run_attempt": 2,
                "started_at": now_t0, "completed_at": now_t1,
                "steps": [
                    {"name": "Install deps", "conclusion": "success", "started_at": "2026-12-22T00:00:05Z", "completed_at": "2026-12-22T00:00:35Z"},
                    {"name": "Run tests", "conclusion": "success", "started_at": "2026-12-22T00:00:35Z", "completed_at": "2026-12-22T00:01:55Z"},
                ],
            }]
        }
        orig = snap.run_cmd
        try:
            def fake_run(cmd, cwd, timeout=30):
                if "/jobs?" in cmd[-1]:
                    return 0, json.dumps(jobs_payload), ""
                return 0, json.dumps({"workflow_runs": runs}), ""
            snap.run_cmd = fake_run
            res = snap.fetch_actions_telemetry("demo/repo", 30, 100, 25, Path("."))
        finally:
            snap.run_cmd = orig

        self.assertTrue(res["job_sampling"]["jobs_available"])
        self.assertEqual(res["sampled_total_job_sec"], 120.0)
        self.assertEqual(len(res["jobs"]), 1)
        job = res["jobs"][0]
        self.assertNotIn("is_e2e", job)
        self.assertEqual(job["step_sum_sec"], 110.0)
        self.assertEqual(job["overhead_sec"], 10.0)
        self.assertAlmostEqual(job["step_sum_sec"] + job["overhead_sec"], job["total_sec"])
        self.assertEqual(res["workflows"][0]["runs_with_rerun"], 1)

    def test_offline_workflow_audit_has_no_is_e2e(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            wf_dir = Path(td) / ".github/workflows"
            wf_dir.mkdir(parents=True)
            (wf_dir / "ci.yml").write_text("on:\n  pull_request:\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n")
            wfs, _ = snap.audit_workflows(Path(td))
            self.assertEqual(len(wfs), 1)
            self.assertNotIn("is_e2e", wfs[0])
            self.assertIn("missing_timeout_minutes", wfs[0]["smells"])


if __name__ == "__main__":
    unittest.main()
