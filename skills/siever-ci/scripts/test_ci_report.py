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
            self.assertIn(".github/workflows/ci.yml", usr_p)


if __name__ == "__main__":
    unittest.main()
