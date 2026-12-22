#!/usr/bin/env python3
"""End-to-end stdio JSON-RPC tests for mcp/siever_mcp.py."""
from __future__ import annotations

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SERVER = Path(__file__).resolve().parent / "siever_mcp.py"


def send_session(messages: list[dict]) -> list[dict]:
    payload = "\n".join(json.dumps(m) for m in messages) + "\n"
    proc = subprocess.run([sys.executable, str(SERVER)], input=payload, capture_output=True, text=True, timeout=30)
    if proc.returncode != 0:
        raise AssertionError(f"server exited {proc.returncode}: {proc.stderr}")
    return [json.loads(line) for line in proc.stdout.splitlines() if line.strip()]


class TestSieverMCP(unittest.TestCase):
    def test_initialize_list_and_offline_snapshot_call(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            wf_dir = Path(td) / ".github/workflows"
            wf_dir.mkdir(parents=True)
            (wf_dir / "ci.yml").write_text("name: CI\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n")
            responses = send_session([
                {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-03-26", "capabilities": {}, "clientInfo": {"name": "test", "version": "1"}}},
                {"jsonrpc": "2.0", "method": "notifications/initialized"},
                {"jsonrpc": "2.0", "id": 2, "method": "ping"},
                {"jsonrpc": "2.0", "id": 3, "method": "tools/list"},
                {"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": {"name": "siever_ci_snapshot", "arguments": {"repo_dir": td, "offline": True}}},
            ])

        self.assertEqual([r["id"] for r in responses], [1, 2, 3, 4])
        self.assertEqual(responses[0]["result"]["serverInfo"]["name"], "siever")
        tools_by_name = {t["name"]: t for t in responses[2]["result"]["tools"]}
        self.assertEqual(list(tools_by_name.keys()), ["siever_ci_snapshot", "siever_prove_gap", "siever_audit_diff"])
        self.assertTrue(tools_by_name["siever_ci_snapshot"]["annotations"]["readOnlyHint"])
        self.assertFalse(tools_by_name["siever_prove_gap"]["annotations"]["readOnlyHint"])
        self.assertFalse(tools_by_name["siever_audit_diff"]["annotations"]["readOnlyHint"])
        self.assertNotIn("destructiveHint", tools_by_name["siever_prove_gap"]["annotations"])
        self.assertNotIn("destructiveHint", tools_by_name["siever_audit_diff"]["annotations"])
        call_res = responses[3]["result"]
        self.assertFalse(call_res["isError"])
        snap = json.loads(call_res["content"][0]["text"])
        self.assertEqual(snap["schema_version"], "siever-ci-snapshot-v3")
        self.assertEqual(len(snap["workflows"]), 1)

    def test_invalid_repo_and_unknown_tool_errors(self) -> None:
        responses = send_session([
            {"jsonrpc": "2.0", "id": 10, "method": "tools/call", "params": {"name": "siever_ci_snapshot", "arguments": {"repo_dir": "/nonexistent/path/siever-test", "offline": True}}},
            {"jsonrpc": "2.0", "id": 11, "method": "tools/call", "params": {"name": "no_such_tool", "arguments": {"repo_dir": "."}}},
        ])
        self.assertTrue(responses[0]["result"]["isError"])
        self.assertIn("does not exist", responses[0]["result"]["content"][0]["text"])
        self.assertEqual(responses[1]["error"]["code"], -32602)


if __name__ == "__main__":
    unittest.main()
