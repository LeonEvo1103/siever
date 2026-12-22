#!/usr/bin/env python3
"""Unit tests for ci_report.py (zero network calls)."""
from __future__ import annotations

import io
import json
import os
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
            sys_p, usr_p = rep.build_prompt("# Skill", '{"ok":true}', snips, "zh")
            self.assertIn("Chinese", sys_p)
            self.assertIn("high-priority candidate", sys_p)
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

    def test_recent_git_hotspots_graceful_degrade_and_parse(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            res = rep.load_recent_git_hotspots(Path(td))
            self.assertFalse(res["available"])

        fake_log = "COMMIT\tabc123\tfix(poll): dedup merged\nserver/poll.go\nserver/poll_test.go\nCOMMIT\tdef456\tfeat: add metric\nserver/poll.go\n"
        fake_proc = mock.Mock(returncode=0, stdout=fake_log, stderr="")
        with mock.patch("subprocess.run", return_value=fake_proc):
            res = rep.load_recent_git_hotspots(Path("."))
        self.assertTrue(res["available"])
        self.assertEqual(res["commits_inspected"], 2)
        self.assertEqual(res["top_churn_files"][0], {"file": "server/poll.go", "touches": 2})
        self.assertEqual(len(res["recent_commits"]), 2)
        self.assertEqual(len(res["recent_fix_commits"]), 1)
        self.assertEqual(res["recent_fix_commits"][0]["sha"], "abc123")
        _, usr_p = rep.build_prompt("# Skill", '{"ok":true}', {}, "zh", None, res)
        self.assertIn("CI Protection & Contract Map", usr_p)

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
