#!/usr/bin/env python3
"""Unit tests for ci_snapshot.py credibility guarantees."""
from __future__ import annotations

import json
import tempfile
import unittest
from unittest.mock import patch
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


START = "2026-01-01T00:00:00Z"
END = "2026-01-01T00:00:01Z"


def run(i=1, path="ci.yml"):
    return {"id": i, "created_at": datetime.now(timezone.utc).isoformat(), "name": "CI", "path": path}


def job(**changes):
    return {"name": "test", "status": "completed", "started_at": START, "completed_at": END,
            "steps": [], **changes}


def snapshot(*pages, runs=None, limit=25):
    payload = {"workflow_runs": [run()]} if runs is None else runs
    replies = [p if isinstance(p, tuple) else (0, json.dumps(p), "") for p in (payload, *pages)]
    with patch.object(snap, "run_cmd", side_effect=replies) as gh:
        data = snap.fetch_actions_telemetry("demo/repo", 30, 100, limit, Path("."))
        if gh.call_count != len(replies):
            raise AssertionError("unexpected page count")
        return data


class TestSampling(unittest.TestCase):
    def assert_unavailable(self, data, status):
        self.assertEqual(data["job_sampling"]["status"], status)
        self.assertFalse(data["job_sampling"]["jobs_available"])
        self.assertIsNone(data["sampled_total_job_sec"])
        self.assertIsNone(data["sampled_total_job_min"])
        self.assertFalse(data["reconciliation"]["exact_match"])

    def test_disabled(self):
        self.assert_unavailable(snapshot(limit=0), "not_sampled")

    def test_empty_window(self):
        data = snapshot(runs={"workflow_runs": [dict(run(), created_at="2000-01-01T00:00:00Z")]})
        self.assertEqual(data["job_sampling"]["status"], "empty_window")
        self.assertEqual(data["sampled_total_job_sec"], 0)

    def test_one_run_failed(self):
        data = snapshot((1, "", "403"), {"jobs": [job()]}, runs={"workflow_runs": [run(), run(2)]})
        self.assertEqual(data["job_sampling"]["status"], "partial")
        self.assertEqual(data["job_sampling"]["coverage_pct"], 50)
        self.assertEqual(data["sampled_total_job_sec"], 1)

    def test_sample_cap_and_runs_truncation(self):
        data = snapshot({"jobs": [job()]}, runs={"workflow_runs": [run(), run(2)], "total_count": 3}, limit=1)
        self.assertTrue(data["runs_truncated"])
        self.assertEqual(data["job_sampling"]["status"], "partial")
        self.assertEqual(data["job_sampling"]["coverage_pct"], 50)

    def test_fetches_job_101(self):
        pages = [{"jobs": [job(id=i) for i in range(100)], "total_count": 101},
                 {"jobs": [job(id=100)], "total_count": 101}]
        with patch.object(snap, "run_cmd", side_effect=[
            (0, json.dumps(p), "") for p in [{"workflow_runs": [run()]}, *pages]
        ]) as gh:
            data = snap.fetch_actions_telemetry("demo/repo", 30, 100, 1, Path("."))
        self.assertIn("&page=2", gh.call_args.args[0][-1])
        self.assertEqual(data["sampled_total_job_sec"], 101)
        self.assertEqual(data["job_sampling"]["status"], "ok")
        self.assertFalse(data["job_sampling"]["jobs_truncated"])

    def test_second_page_failure_or_repeat(self):
        first = {"jobs": [job(id=i) for i in range(100)], "total_count": 101}
        for second in ((1, "", "timeout"), first, {"jobs": [], "total_count": 101}):
            with self.subTest(second=type(second)):
                data = snapshot(first, second)
                sampling = data["job_sampling"]
                self.assertTrue(sampling["jobs_truncated"])
                self.assertLess(sampling["coverage_pct"], 100)
                self.assertEqual(sampling["status"], "partial")
                self.assertTrue(sampling["errors"])
                self.assertEqual(data["sampled_total_job_sec"], 100)

    def test_short_page_with_more_jobs_outstanding(self):
        data = snapshot({"jobs": [job()], "total_count": 101})
        self.assertTrue(data["job_sampling"]["jobs_truncated"])
        self.assertEqual(data["job_sampling"]["status"], "partial")
        self.assertEqual(data["job_sampling"]["coverage_pct"], 0)

    def test_inconsistent_empty_responses(self):
        self.assert_unavailable(snapshot(runs={"workflow_runs": [], "total_count": 1}), "failed")
        data = snapshot({"jobs": [], "total_count": 1})
        self.assert_unavailable(data, "failed")
        self.assertTrue(data["job_sampling"]["jobs_truncated"])

    def test_bad_run_responses(self):
        for payload in ((0, "{", ""), [], {}, {"workflow_runs": {}}, {"workflow_runs": [None]},
                        {"workflow_runs": [{}]}, {"workflow_runs": [dict(run(), created_at="bad")]}):
            with self.subTest(payload=payload):
                data = snapshot(runs=payload)
                self.assert_unavailable(data, "failed")
                self.assertFalse(data["available"])
                self.assertTrue(data["error"])

    def test_bad_job_responses(self):
        for payload in ((0, "bad", ""), [], {}, {"jobs": {}}, {"jobs": [42]},
                        {"jobs": [job(steps=[None])]}, {"jobs": [job(steps=[{"number": []}])]}):
            with self.subTest(payload=payload):
                data = snapshot(payload)
                self.assert_unavailable(data, "failed")
                self.assertTrue(data["job_sampling"]["errors"])


class TestAccounting(unittest.TestCase):
    def test_overlap_is_not_overhead(self):
        step = {"started_at": START, "completed_at": END}
        data = snapshot({"jobs": [job(steps=[step, step]), job()]})
        rec = data["reconciliation"]
        self.assertEqual(data["job_details"][0]["status"], "negative_residual")
        self.assertEqual(data["job_details"][0]["residual_sec"], -1)
        self.assertEqual(rec, dict(step_sum_sec=2, overhead_sec=1, overlap_sec=1,
                                   unreconciled_jobs=1, exact_match=False))
        self.assertEqual(rec["step_sum_sec"] + rec["overhead_sec"] - rec["overlap_sec"],
                         data["sampled_total_job_sec"])

    def test_in_progress_and_unknown(self):
        data = snapshot({"jobs": [job(status="in_progress", completed_at=None),
                                  job(started_at=None), job(completed_at="invalid"),
                                  job(started_at=END, completed_at=START)]})
        self.assertEqual([d["status"] for d in data["job_details"]],
                         ["in_progress"] + ["missing_timestamps"] * 3)
        self.assertIsNone(data["sampled_total_job_sec"])
        self.assertEqual(data["reconciliation"]["unreconciled_jobs"], 4)
        self.assertFalse(data["reconciliation"]["exact_match"])

    def test_missing_step_time_keeps_job_total_without_guessing_overhead(self):
        data = snapshot({"jobs": [job(steps=[{"name": "test", "started_at": START}])]})
        detail = data["job_details"][0]
        self.assertEqual(data["sampled_total_job_sec"], 1)
        self.assertEqual(detail["status"], "missing_timestamps")
        self.assertIsNone(detail["overhead_sec"])
        self.assertIsNone(detail["steps"][0]["total_sec"])
        self.assertFalse(data["reconciliation"]["exact_match"])

    def test_fractional_seconds_accumulate_before_output(self):
        step = {"started_at": START, "completed_at": "2026-01-01T00:00:00.012345Z"}
        data = snapshot({"jobs": [job(steps=[step], completed_at="2026-01-01T00:00:00.014Z")] * 10})
        self.assertEqual(data["sampled_total_job_sec"], 0.14)
        self.assertEqual(data["jobs"][0]["steps"][0]["total_sec"], 0.12345)
        self.assertEqual(data["reconciliation"]["overhead_sec"], 0.01655)
        self.assertTrue(data["reconciliation"]["exact_match"])

    def test_same_names_preserve_provenance(self):
        step = {"name": "test", "started_at": START, "completed_at": START}
        pages = [{"jobs": [job(id=i, steps=[dict(step, number=2), dict(step, number=4)])]}
                 for i in (10, 11)]
        data = snapshot(*pages, runs={"workflow_runs": [run(), run(2, "other.yml")]})
        self.assertEqual(len(data["jobs"]), 2)
        self.assertEqual(len(data["jobs"][0]["steps"]), 2)
        d = data["job_details"][1]
        self.assertEqual((d["run_id"], d["workflow_path"], d["job_id"]), (2, "other.yml", 11))
        self.assertEqual([s["step_number"] for s in d["steps"]], [2, 4])
        self.assertEqual(data["sampled_job_sec_by_workflow"], {"ci.yml": 1.0, "other.yml": 1.0})

    def test_sampled_job_sec_by_workflow_exact_sum(self):
        j1 = job(id=1, completed_at="2026-01-01T00:01:00Z")
        j2 = job(id=2, completed_at="2026-01-01T00:00:30Z")
        j3 = job(id=3, completed_at="2026-01-01T00:00:15Z")
        data = snapshot(
            {"jobs": [j1, j2]}, {"jobs": [j3]},
            runs={"workflow_runs": [run(1, "ci.yml"), run(2, "pages.yml")]},
        )
        self.assertEqual(data["sampled_job_sec_by_workflow"], {"ci.yml": 90.0, "pages.yml": 15.0})
        self.assertEqual(data["sampled_total_job_sec"], 105.0)

    def test_sampled_job_sec_by_workflow_preserves_subsecond_precision(self):
        step = {"started_at": START, "completed_at": "2026-01-01T00:00:00.014Z"}
        pages = [{"jobs": [job(id=i, steps=[step], completed_at="2026-01-01T00:00:00.014Z")]} for i in (1, 2, 3)]
        data = snapshot(*pages, runs={"workflow_runs": [run(1, "a.yml"), run(2, "b.yml"), run(3, "c.yml")]})
        self.assertEqual(data["sampled_total_job_sec"], 0.042)
        self.assertEqual(data["sampled_job_sec_by_workflow"], {"a.yml": 0.014, "b.yml": 0.014, "c.yml": 0.014})


class TestStaticChecks(unittest.TestCase):
    @patch.object(snap.shutil, "which", return_value="actionlint")
    def test_actionlint_invalid_output(self, _which):
        for out in ("", "invalid", "null", "{}", "1"):
            with self.subTest(out=out), patch.object(snap, "run_cmd", return_value=(1, out, "")):
                result = snap.run_actionlint(Path("."))
                self.assertFalse(result["parse_ok"])
                self.assertIsNone(result["finding_count"])

    @patch.object(snap.shutil, "which", return_value="actionlint")
    def test_actionlint_findings_on_nonzero_exit(self, _which):
        with patch.object(snap, "run_cmd", return_value=(1, "[{}]", "")):
            result = snap.run_actionlint(Path("."))
            self.assertTrue(result["parse_ok"])
            self.assertEqual(result["finding_count"], 1)

    @patch.object(snap.shutil, "which", return_value="zizmor")
    def test_zizmor_parses_sorts_by_severity_and_adds_one_to_row(self, _which):
        payload = json.dumps([
            {
                "ident": "artipacked", "desc": "persist creds", "ignored": False,
                "determinations": {"severity": "Low", "confidence": "Low"},
                "locations": [{"symbolic": {"kind": "Primary", "key": {"Local": {"verbatim_path": "./.github/workflows/ci.yml"}}, "annotation": "no persist-credentials"},
                               "concrete": {"location": {"start_point": {"row": 16}}}}],
            },
            {
                "ident": "unpinned-uses", "desc": "unpinned action", "ignored": False,
                "determinations": {"severity": "High", "confidence": "High"},
                "locations": [{"symbolic": {"kind": "Primary", "key": {"Local": {"verbatim_path": "./.github/workflows/ci.yml"}}, "annotation": "pin sha"},
                               "concrete": {"location": {"start_point": {"row": 20}}}}],
            },
            {"ident": "ignored-rule", "desc": "ignored", "ignored": True, "determinations": {"severity": "High"}, "locations": []},
        ])
        with patch.object(snap, "run_cmd", return_value=(14, payload, "")):
            res = snap.run_zizmor(Path("."), max_findings=1)
        self.assertTrue(res["available"])
        self.assertTrue(res["parse_ok"])
        self.assertEqual(res["finding_count"], 2)
        self.assertEqual(res["truncated_count"], 1)
        self.assertEqual(res["severity_counts"], {"Low": 1, "High": 1})
        self.assertEqual(res["findings"][0]["ident"], "unpinned-uses")
        self.assertEqual(res["findings"][0]["line"], 21)
        self.assertEqual(res["findings"][0]["file"], ".github/workflows/ci.yml")

    @patch.object(snap.shutil, "which", return_value="zizmor")
    def test_zizmor_error_exit_never_fakes_zero(self, _which):
        with patch.object(snap, "run_cmd", return_value=(2, "[]", "bad config")):
            res = snap.run_zizmor(Path("."))
        self.assertFalse(res["parse_ok"])
        self.assertIsNone(res["finding_count"])

    def test_build_parent_and_ignored_subtrees(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp) / "build/repo"
            for sub in ("src", "build", "src/vendor"):
                (repo / sub).mkdir(parents=True)
                (repo / sub / "foo_test.go").write_text("t.Skip()")
            result = snap.scan_test_smells(repo)
            self.assertEqual(result["test_files_scanned"], 1)
            self.assertEqual(result["skipped_samples"][0]["file"], "src/foo_test.go")
            self.assertEqual(result["read_error_count"], 0)

    def test_multiline_conditional_skip_and_test_dir_recognition(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)
            (repo / "test").mkdir()
            (repo / "test/app.js").write_text(
                'const run = process.env.SMOKE === "1"\n  ? test\n  : test.skip;\n'
            )
            (repo / "packages/test/src").mkdir(parents=True)
            (repo / "packages/test/src/assertion.ts").write_text("test.skip('not a test file')\n")
            res = snap.scan_test_smells(repo)
            self.assertEqual(res["test_files_scanned"], 1)
            self.assertEqual(res["skipped_count"], 1)
            self.assertEqual(res["skipped_samples"][0]["file"], "test/app.js")
            self.assertTrue(res["skipped_samples"][0]["conditional"])

    def test_scan_test_inventory_flags_unreferenced_dirs(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)
            (repo / ".github/workflows").mkdir(parents=True)
            (repo / "scripts").mkdir()
            (repo / "packages/core/tests").mkdir(parents=True)
            (repo / "native/macos-fixture/Tests").mkdir(parents=True)
            (repo / "native/windows-fixture/tests").mkdir(parents=True)
            (repo / ".github/workflows/ci.yml").write_text(
                "# Comment mentioning native/macos-fixture/Tests/a.test.mjs should be ignored\n"
                "jobs:\n  t:\n    steps:\n      - run: ./scripts/run.sh\n"
            )
            (repo / "scripts/run.sh").write_text(
                "for pkg in core; do npm --prefix packages/$pkg test; done\n"
            )
            (repo / "packages/core/tests/core.test.ts").write_text("test('ok', () => {})\n")
            (repo / "native/macos-fixture/Tests/a.test.mjs").write_text("test('a', () => {})\n")
            (repo / "native/windows-fixture/tests/b.test.mjs").write_text("test('b', () => {})\n")
            inv = snap.scan_test_inventory(repo)
            self.assertEqual(inv["total_test_files"], 3)
            self.assertEqual(inv["unreferenced_by_ci_count"], 2)
            self.assertEqual(
                [g["dir"] for g in inv["unreferenced_by_ci_groups"]],
                ["native/macos-fixture", "native/windows-fixture"],
            )

    def test_detect_repo_slug_allows_dots_and_pytest_scoping(self):
        for url, expected in (
            ("https://github.com/org/example.github.io.git", "org/example.github.io"),
            ("git@github.com:org/repo.name.git", "org/repo.name"),
            ("https://github.com/org/repo.name/", "org/repo.name"),
        ):
            with patch.object(snap, "run_cmd", return_value=(0, url + "\n", "")):
                self.assertEqual(snap.detect_repo_slug(Path(".")), expected)

        # pytest -q covers all python tests
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)
            (repo / ".github/workflows").mkdir(parents=True)
            (repo / "tests").mkdir()
            (repo / ".github/workflows/ci.yml").write_text("jobs:\n  t:\n    steps:\n      - run: pytest -q --tb=short\n")
            (repo / "tests/test_a.py").write_text("def test_a(): pass\n")
            (repo / "tests/test_b.py").write_text("def test_b(): pass\n")
            self.assertEqual(snap.scan_test_inventory(repo)["unreferenced_by_ci_count"], 0)

        # pytest tests/test_a.py must NOT mark sibling tests/test_b.py as referenced
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)
            (repo / ".github/workflows").mkdir(parents=True)
            (repo / "tests").mkdir()
            (repo / ".github/workflows/ci.yml").write_text("jobs:\n  t:\n    steps:\n      - run: pytest tests/test_a.py\n")
            (repo / "tests/test_a.py").write_text("def test_a(): pass\n")
            (repo / "tests/test_b.py").write_text("def test_b(): pass\n")
            inv = snap.scan_test_inventory(repo)
            self.assertEqual(inv["unreferenced_by_ci_files"], ["tests/test_b.py"])

    def test_read_error(self):
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "test_demo.py").touch()
            with patch.object(Path, "read_text", side_effect=PermissionError):
                result = snap.scan_test_smells(Path(tmp))
            self.assertEqual(result["test_files_scanned"], 0)
            self.assertEqual(result["read_error_count"], 1)

    def test_inline_events_and_job_timeout_scope(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / ".github/workflows"
            root.mkdir(parents=True)
            (root / "ci.yml").write_text("""on: [push, pull_request]
jobs:
  first:
    timeout-minutes: 10
  second:
    steps:
      - run: make test
        timeout-minutes: 1
""")
            workflows, _ = snap.audit_workflows(Path(tmp))
            w = workflows[0]
            self.assertTrue(w["heuristic"])
            self.assertEqual(w["triggers"], ["push", "pull_request"])
            self.assertFalse(w["has_timeout"])
            self.assertEqual(w["jobs_missing_timeout"], ["second"])

    def test_target_is_separate(self):
        events, _ = snap.workflow_hints("on:\n  pull_request_target:\n    branches: [main]")
        self.assertEqual(events, ["pull_request_target"])


if __name__ == "__main__":
    unittest.main()
