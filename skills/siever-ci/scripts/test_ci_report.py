#!/usr/bin/env python3
"""Unit tests for ci_report.py (zero network calls)."""
from __future__ import annotations

import io
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import ci_report as rep


class _FakeHTTPResponse:
    def __init__(self, payload: dict) -> None:
        self._body = json.dumps(payload).encode("utf-8")

    def read(self) -> bytes:
        return self._body

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False


class TestCIReport(unittest.TestCase):
    def test_detect_provider_requires_key(self) -> None:
        with mock.patch.dict(os.environ, {}, clear=True):
            with self.assertRaises(RuntimeError):
                rep.detect_provider("auto")

    def test_openai_compatible_request_and_response(self) -> None:
        captured = {}

        def fake_urlopen(req, timeout=0):
            captured["url"] = req.full_url
            captured["auth"] = req.get_header("Authorization")
            captured["body"] = json.loads(req.data.decode("utf-8"))
            return _FakeHTTPResponse({"choices": [{"message": {"content": "# Audit OK"}}]})

        env = {"OPENAI_API_KEY": "sk-test", "OPENAI_BASE_URL": "https://api.example.com/v1"}
        with mock.patch.dict(os.environ, env, clear=True), mock.patch("urllib.request.urlopen", side_effect=fake_urlopen):
            out = rep.call_openai("sys", "usr", "deepseek-chat", 30)

        self.assertEqual(out, "# Audit OK")
        self.assertEqual(captured["url"], "https://api.example.com/v1/chat/completions")
        self.assertEqual(captured["auth"], "Bearer sk-test")
        self.assertEqual(captured["body"]["model"], "deepseek-chat")

    def test_anthropic_request_and_empty_error(self) -> None:
        def fake_ok(req, timeout=0):
            return _FakeHTTPResponse({"content": [{"type": "text", "text": "# Claude Audit"}]})

        def fake_empty(req, timeout=0):
            return _FakeHTTPResponse({"content": []})

        env = {"ANTHROPIC_API_KEY": "ant-test"}
        with mock.patch.dict(os.environ, env, clear=True):
            with mock.patch("urllib.request.urlopen", side_effect=fake_ok):
                self.assertEqual(rep.call_anthropic("sys", "usr", "", 30), "# Claude Audit")
            with mock.patch("urllib.request.urlopen", side_effect=fake_empty):
                with self.assertRaises(RuntimeError):
                    rep.call_anthropic("sys", "usr", "", 30)

    def test_workflow_snippet_loading_and_prompt(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            wf_dir = Path(td) / ".github/workflows"
            wf_dir.mkdir(parents=True)
            (wf_dir / "ci.yml").write_text("name: CI\non: [push]\n")
            snips = rep.load_workflow_snippets(Path(td))
            self.assertIn(".github/workflows/ci.yml", snips)
            sys_p, usr_p = rep.build_prompt("# Skill", '{"ok":true}', snips, "zh", max_items=12)
            self.assertIn("Chinese", sys_p)
            self.assertIn("UNVERIFIED", sys_p)
            self.assertIn("有测试证据", sys_p)
            self.assertIn("AT MOST 12 actionable items", sys_p)
            self.assertIn("MAX 12 ITEMS TOTAL", usr_p)
            self.assertIn("at most 12 items", usr_p)
            self.assertIn(".github/workflows/ci.yml", usr_p)

    def test_test_snippets_prioritize_swallows_dedupe_and_block_traversal(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            t1 = root / "a_test.go"
            t1.write_text("\n".join(f"line {i}" for i in range(1, 80)) + "\n")
            snap = {
                "test_smells": {
                    "empty_catch_samples": [{"file": "../escape.js", "line": 1}],
                    "go_swallowed_err_samples": [
                        {"file": "a_test.go", "line": 30},
                        {"file": "a_test.go", "line": 32},  # same +-25 bucket, deduped
                    ],
                    "hardcoded_sleep_samples": [{"file": "a_test.go", "line": 70}],
                    "skipped_samples": [
                        {"file": "a_test.go", "line": 10, "conditional": True},
                        {"file": "a_test.go", "line": 5, "conditional": False},
                    ],
                }
            }
            snips = rep.load_test_snippets(root, snap, max_items=5, radius=10)
            self.assertEqual([(s["kind"], s["line"]) for s in snips], [
                ("go_swallowed_err", 30),
                ("hardcoded_sleep", 70),
                ("skipped", 5),
            ])
            self.assertIn("  30: line 30", snips[0]["code"])

    def test_recent_git_hotspots_merge_commits_and_full_test_flag(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            self.assertFalse(rep.load_recent_git_hotspots(root)["available"])

            def run_git(*args: str) -> None:
                subprocess.run(["git", *args], cwd=root, check=True, capture_output=True, text=True)

            run_git("init", "-b", "main")
            run_git("config", "user.email", "test@example.com")
            run_git("config", "user.name", "Tester")
            (root / "base.go").write_text("package main\n")
            run_git("add", "base.go")
            run_git("commit", "-m", "chore: init")

            # Create a real merge commit touching 7 prod files + 1 test file (index > 6 display cap)
            run_git("checkout", "-b", "feat/merge-test")
            for i in range(1, 8):
                (root / f"a{i}.go").write_text(f"package main\n// {i}\n")
            (root / "z_extra_test.go").write_text("package main\n")
            run_git("add", ".")
            run_git("commit", "-m", "fix(core): harden handler")
            run_git("checkout", "main")
            run_git("merge", "--no-ff", "feat/merge-test", "-m", "Merge pull request #42: fix core")

            res = rep.load_recent_git_hotspots(root)
            self.assertTrue(res["available"])
            merge_entry = res["recent_commits"][0]
            self.assertIn("Merge pull request #42", merge_entry["subject"])
            # Merge commit must NOT have an empty file list
            self.assertEqual(merge_entry["total_files"], 8)
            self.assertEqual(len(merge_entry["files"]), rep.MAX_COMMIT_FILES_DISPLAY)
            self.assertEqual(merge_entry["files_truncated"], 2)
            # Test file is past index 6, yet touches_test must still be True
            self.assertNotIn("z_extra_test.go", merge_entry["files"])
            self.assertTrue(merge_entry["touches_test"])
            self.assertEqual(merge_entry["test_file_count"], 1)
            self.assertEqual(merge_entry["prod_file_count"], 7)
            self.assertEqual(len(res["recent_fix_commits"]), 1)
            self.assertTrue(res["recent_fix_commits"][0]["touches_test"])
            # test/app.js is a test file; packages/test/src/* and package.json are NOT
            self.assertTrue(rep.is_test_file("test/app.js"))
            self.assertTrue(rep.is_test_file("foo/test/helper.js"))
            self.assertFalse(rep.is_test_file("packages/test/src/assertion.ts"))
            self.assertFalse(rep.is_test_file("packages/test/package.json"))
            self.assertTrue(rep.is_test_file("packages/test/tests/assertion.test.ts"))
            self.assertTrue(rep.is_test_file("src/test/java/Foo.java"))

    def test_load_recent_prs_open_merged_and_unavailable(self) -> None:
        open_payload = [{
            "number": 93,
            "title": "docs(blog): add bad cases",
            "state": "OPEN",
            "headRefName": "docs/badcases",
            "updatedAt": "2026-12-22T08:00:00Z",
            "url": "https://github.com/org/repo/pull/93",
            "body": "Adds concrete public bad cases for human verification.",
            "files": [{"path": f"src/f{i:02d}.ts"} for i in range(1, 12)] + [{"path": "tests/z_case.test.ts"}],
        }]
        merged_payload = [
            {
                "number": 90,
                "title": "fix(ci): older merge",
                "state": "MERGED",
                "headRefName": "fix/pin",
                "updatedAt": "2026-12-21T08:00:00Z",
                "mergedAt": "2026-12-21T08:00:00Z",
                "url": "https://github.com/org/repo/pull/90",
                "body": "Pins action checkout SHA.",
                "files": [{"path": ".github/workflows/ci.yml"}],
            },
            {
                "number": 40,
                "title": "fix(core): old PR merged most recently",
                "state": "MERGED",
                "headRefName": "fix/old",
                "updatedAt": "2026-12-22T09:00:00Z",
                "mergedAt": "2026-12-22T09:00:00Z",
                "url": "https://github.com/org/repo/pull/40",
                "body": "Merged after #90.",
                "files": [{"path": "test/app.js"}],
            },
        ]

        seen_cmds: list[list[str]] = []

        def fake_gh(cmd, **kwargs):
            seen_cmds.append(cmd)
            state = cmd[cmd.index("--state") + 1]
            data = open_payload if state == "open" else merged_payload
            return mock.Mock(returncode=0, stdout=json.dumps(data), stderr="")

        with mock.patch("subprocess.run", side_effect=fake_gh):
            prs = rep.load_recent_prs(Path("."), repo_slug="org/repo")

        self.assertTrue(prs["available"])
        self.assertEqual(prs["status"], "ok")
        self.assertEqual(prs["open_count"], 1)
        self.assertEqual(prs["merged_count"], 2)
        # Merged query must sort by updatedAt desc and place #40 before #90
        merged_cmd = [c for c in seen_cmds if "merged" in c][0]
        self.assertIn("sort:updated-desc", merged_cmd)
        self.assertEqual([p["number"] for p in prs["merged_prs"]], [40, 90])
        self.assertTrue(prs["merged_prs"][0]["touches_test"])
        self.assertFalse(prs["merged_prs"][1]["touches_test"])
        pr93 = prs["open_prs"][0]
        self.assertEqual(pr93["number"], 93)
        self.assertIn("concrete public bad cases", pr93["body"])
        # Test file is at index 11 (> 10 display cap), yet touches_test must be True
        self.assertEqual(pr93["total_files"], 12)
        self.assertEqual(len(pr93["files"]), rep.MAX_PR_FILES_DISPLAY)
        self.assertEqual(pr93["files_truncated"], 2)
        self.assertTrue(pr93["touches_test"])
        self.assertEqual(pr93["test_file_count"], 1)

        _, usr_p = rep.build_prompt("# Skill", '{"ok":true}', {}, "zh", None, None, prs)
        self.assertIn('"number": 93', usr_p)
        self.assertIn("concrete public bad cases", usr_p)

        # Failure must explicitly report unavailable, never pretend 0 PRs
        fail_proc = mock.Mock(returncode=1, stdout="", stderr="gh: auth required")
        with mock.patch("subprocess.run", return_value=fail_proc):
            failed = rep.load_recent_prs(Path("."), repo_slug="org/repo")
        self.assertFalse(failed["available"])
        self.assertEqual(failed["status"], "unavailable")
        self.assertIsNone(failed["open_count"])
        self.assertEqual(len(failed["errors"]), 2)
        _, usr_fail = rep.build_prompt("# Skill", '{"ok":true}', {}, "zh", None, None, failed)
        self.assertIn('"status": "unavailable"', usr_fail)
        self.assertIn("gh: auth required", usr_fail)

        # Large PR (>100 changedFiles) with 0 test files in first 100 must NOT claim touches_test=False
        big_pr = [{
            "number": 99,
            "title": "refactor: huge",
            "state": "MERGED",
            "headRefName": "refactor/huge",
            "updatedAt": "2026-12-22T10:00:00Z",
            "mergedAt": "2026-12-22T10:00:00Z",
            "url": "https://github.com/org/repo/pull/99",
            "body": "Touches 150 files.",
            "changedFiles": 150,
            "files": [{"path": f"src/f{i}.go"} for i in range(100)],
        }]
        with mock.patch("subprocess.run", return_value=mock.Mock(returncode=0, stdout=json.dumps(big_pr), stderr="")):
            big_res = rep.load_recent_prs(Path("."), repo_slug="org/repo")
        self.assertTrue(big_res["merged_prs"][0]["files_incomplete"])
        self.assertIsNone(big_res["merged_prs"][0]["touches_test"])

        # Offline mode must never invoke subprocess and must report offline status
        with mock.patch("subprocess.run", side_effect=AssertionError("should not run gh in offline mode")):
            off = rep.load_recent_prs(Path("."), repo_slug="org/repo", offline=True)
        self.assertFalse(off["available"])
        self.assertEqual(off["status"], "offline")

    def test_check_repo_sync_detects_stale_and_marks_prompt(self) -> None:
        responses = [
            mock.Mock(returncode=0, stdout="aaaa111122223333\n", stderr=""),
            mock.Mock(returncode=0, stdout="docs/old-branch\n", stderr=""),
            mock.Mock(returncode=0, stdout="main\n", stderr=""),
            mock.Mock(returncode=0, stdout=json.dumps({
                "status": "diverged", "ahead_by": 2, "behind_by": 1,
                "base_commit": {"sha": "aaaa111122223333"},
                "commits": [{"sha": "bbbb999988887777"}],
            }), stderr=""),
        ]
        with mock.patch("subprocess.run", side_effect=responses):
            sync = rep.check_repo_sync(Path("."), repo_slug="org/repo")
        self.assertTrue(sync["checked"])
        self.assertTrue(sync["is_stale"])
        self.assertEqual(sync["behind_by"], 2)
        self.assertEqual(sync["remote_default_branch"], "main")
        sys_p, usr_p = rep.build_prompt("# Skill", '{"ok":true}', {}, "zh", None, None, None, sync)
        self.assertIn("CRITICAL STALE-CHECKOUT RULE", sys_p)
        self.assertIn("behind_by=2", sys_p)
        self.assertIn('"is_stale": true', usr_p)

        # Unpushed local commit (behind_by=0) must NOT be marked stale
        unpushed_responses = [
            mock.Mock(returncode=0, stdout="local11112222\n", stderr=""),
            mock.Mock(returncode=0, stdout="feat/local\n", stderr=""),
            mock.Mock(returncode=0, stdout="main\n", stderr=""),
            mock.Mock(returncode=1, stdout="", stderr="404 Not Found"),
            mock.Mock(returncode=0, stdout="remote99998888\n", stderr=""),
            mock.Mock(returncode=0, stdout="0\n", stderr=""),
        ]
        with mock.patch("subprocess.run", side_effect=unpushed_responses):
            ahead_sync = rep.check_repo_sync(Path("."), repo_slug="org/repo")
        self.assertFalse(ahead_sync["is_stale"])
        self.assertEqual(ahead_sync["behind_by"], 0)
        self.assertEqual(ahead_sync["status"], "ahead_local")

        # Timeout inside compare/commits must be caught cleanly (never crash)
        timeout_responses = [
            mock.Mock(returncode=0, stdout="local11112222\n", stderr=""),
            mock.Mock(returncode=0, stdout="main\n", stderr=""),
            mock.Mock(returncode=0, stdout="main\n", stderr=""),
            subprocess.TimeoutExpired(cmd=["gh"], timeout=15),
            subprocess.TimeoutExpired(cmd=["gh"], timeout=15),
        ]
        with mock.patch("subprocess.run", side_effect=timeout_responses):
            to_sync = rep.check_repo_sync(Path("."), repo_slug="org/repo")
        self.assertFalse(to_sync["is_stale"])
        self.assertEqual(to_sync["status"], "unknown")

    def test_truncation_guards_and_high_zizmor_preservation(self) -> None:
        # 1. SSE premature EOF without [DONE] must raise
        class _TruncSSE:
            headers = {"Content-Type": "text/event-stream"}
            def __iter__(self):
                return iter([b'data: {"choices":[{"delta":{"content":"# Half"}}]}\n'])
            def __enter__(self): return self
            def __exit__(self, *a): return False

        # 2. SSE finish_reason=length must raise
        class _LenSSE:
            headers = {"Content-Type": "text/event-stream"}
            def __iter__(self):
                return iter([
                    b'data: {"choices":[{"delta":{"content":"# Cut"},"finish_reason":"length"}]}\n',
                    b"data: [DONE]\n",
                ])
            def __enter__(self): return self
            def __exit__(self, *a): return False

        with mock.patch.dict(os.environ, {"OPENAI_API_KEY": "sk-test"}, clear=True):
            with mock.patch("urllib.request.urlopen", return_value=_TruncSSE()):
                with self.assertRaises(RuntimeError):
                    rep.call_openai("sys", "usr", "m", 30)
            with mock.patch("urllib.request.urlopen", return_value=_LenSSE()):
                with self.assertRaises(RuntimeError):
                    rep.call_openai("sys", "usr", "m", 30)
            with mock.patch("urllib.request.urlopen", return_value=_FakeHTTPResponse({"choices": [{"finish_reason": "length", "message": {"content": "cut"}}]})):
                with self.assertRaises(RuntimeError):
                    rep.call_openai("sys", "usr", "m", 30)

        with mock.patch.dict(os.environ, {"ANTHROPIC_API_KEY": "ant-test"}, clear=True):
            with mock.patch("urllib.request.urlopen", return_value=_FakeHTTPResponse({"stop_reason": "max_tokens", "content": [{"type": "text", "text": "cut"}]})):
                with self.assertRaises(RuntimeError):
                    rep.call_anthropic("sys", "usr", "m", 30)

        # 3. 45 actionlint findings must NOT evict the single High zizmor finding,
        #    and huge test_inventory must NEVER slice JSON or drop actions_telemetry
        huge_snap = {
            "actionlint": {"available": True, "parse_ok": True, "finding_count": 45, "truncated_count": 0,
                           "findings": [{"message": "x" * 200} for _ in range(45)]},
            "zizmor": {"available": True, "parse_ok": True, "finding_count": 1, "truncated_count": 0,
                       "findings": [{"ident": "unsound-ternary", "severity": "High", "desc": "real bug"}]},
            "test_inventory": {
                "ci_workflows_found": True,
                "unreferenced_by_ci_files": [f"dir_{i}/very_long_test_file_name_{i}.test.ts" for i in range(1500)],
                "unreferenced_truncated_count": 10,
            },
            "actions_telemetry": {"sampled_total_job_sec": 1234.5, "sampled_job_sec_by_workflow": {"ci.yml": 1234.5}},
        }
        compacted_str = rep.compact_snapshot_for_prompt(huge_snap)
        parsed = json.loads(compacted_str)  # must remain valid JSON (never raw-sliced)
        self.assertEqual(len(parsed["zizmor"]["findings"]), 1)
        self.assertEqual(parsed["zizmor"]["findings"][0]["ident"], "unsound-ternary")
        self.assertEqual(parsed["actions_telemetry"]["sampled_total_job_sec"], 1234.5)

        # 4. Truncated unreferenced list must mark unlisted snippet referenced_by_ci as None (unknown), not True
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            (root / "other_test.go").write_text("package p\nfunc TestX() { time.Sleep(500) }\n")
            snips = rep.load_test_snippets(root, {
                "test_inventory": {"ci_workflows_found": True, "unreferenced_by_ci_files": [], "unreferenced_truncated_count": 5},
                "test_smells": {"hardcoded_sleep_samples": [{"file": "other_test.go", "line": 2}]},
            })
            self.assertEqual(len(snips), 1)
            self.assertIsNone(snips[0]["referenced_by_ci"])

    def test_sse_streaming_and_compact_snapshot(self) -> None:
        class _FakeSSE:
            headers = {"Content-Type": "text/event-stream"}

            def __iter__(self):
                return iter([
                    b'data: {"choices":[{"delta":{"reasoning_content":"thinking"}}]}\n',
                    b'data: {"choices":[{"delta":{"content":"# Audit "}}]}\n',
                    b'data: {"choices":[{"delta":{"content":"Done"}}]}\n',
                    b"data: [DONE]\n",
                ])

            def __enter__(self):
                return self

            def __exit__(self, *args):
                return False

        env = {"OPENAI_API_KEY": "sk-test"}
        with mock.patch.dict(os.environ, env, clear=True), mock.patch("urllib.request.urlopen", return_value=_FakeSSE()):
            out = rep.call_openai("sys", "usr", "step-5", 30)
        self.assertEqual(out, "# Audit Done")

        compact = json.loads(rep.compact_snapshot_for_prompt({
            "actions_telemetry": {
                "job_details": [
                    {"status": "completed", "job": "ok1"},
                    {"status": "completed", "job": "ok2"},
                    {"status": "in_progress", "job": "running"},
                ]
            }
        }))
        self.assertEqual(compact["actions_telemetry"]["job_details_omitted_reconciled_count"], 2)
        self.assertEqual(len(compact["actions_telemetry"]["job_details"]), 1)
        self.assertEqual(compact["actions_telemetry"]["job_details"][0]["status"], "in_progress")

        big_zizmor = {
            "zizmor": {"available": True, "parse_ok": True, "finding_count": 30, "truncated_count": 0,
                       "findings": [{"ident": f"rule-{i}", "desc": "x" * 300} for i in range(30)]},
            "actionlint": {"available": True, "parse_ok": True, "finding_count": 0, "findings": []},
        }
        capped = json.loads(rep.compact_snapshot_for_prompt(big_zizmor))
        self.assertLessEqual(len(json.dumps(capped["zizmor"])), rep.MAX_STATIC_LINTER_BYTES)
        self.assertGreater(capped["zizmor"]["truncated_count"], 0)


if __name__ == "__main__":
    unittest.main()
