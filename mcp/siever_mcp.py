#!/usr/bin/env python3
"""Thin, zero-dependency stdio MCP server wrapping siever CLI and siever-ci.

Exposes 3 tools over MCP JSON-RPC 2.0 (NDJSON stdio):
  - siever_ci_snapshot: read-only GitHub Actions & test-smell snapshot (v3)
  - siever_prove_gap:   disposable-worktree mutation + 3x Red-Green proof on files
  - siever_audit_diff:  diff-scoped mutation + 3x Red-Green proof on base...head
"""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent
SNAPSHOT_SCRIPT = ROOT / "skills/siever-ci/scripts/ci_snapshot.py"
SERVER_INFO = {"name": "siever", "version": "0.2.0"}
PROTOCOL_VERSION = "2025-03-26"

TOOLS = [
    {
        "name": "siever_ci_snapshot",
        "description": "Collect a read-only GitHub Actions job/step timing snapshot (v3, microsecond-reconciled) plus static workflow and test-smell hints (skip, sleep, swallowed errors, optional actionlint).",
        "annotations": {"readOnlyHint": True, "destructiveHint": False, "idempotentHint": True},
        "inputSchema": {
            "type": "object",
            "additionalProperties": False,
            "required": ["repo_dir"],
            "properties": {
                "repo_dir": {"type": "string", "description": "Path to a local Git repository checkout."},
                "repo": {"type": "string", "description": "Optional GitHub owner/name override."},
                "days": {"type": "integer", "minimum": 1, "maximum": 90, "default": 7},
                "max_runs": {"type": "integer", "minimum": 1, "maximum": 100, "default": 100},
                "max_job_samples": {"type": "integer", "minimum": 0, "maximum": 100, "default": 25},
                "offline": {"type": "boolean", "default": False, "description": "Skip gh API calls and run static checks only."},
            },
        },
    },
    {
        "name": "siever_prove_gap",
        "description": "Challenge regression coverage on already-trusted files in disposable Git worktrees using frozen siever v0.2 (--prove 3x Green/Red for Go). Executes project build/test commands and generated test code.",
        "annotations": {"readOnlyHint": False},
        "inputSchema": {
            "type": "object",
            "additionalProperties": False,
            "required": ["repo_dir"],
            "properties": {
                "repo_dir": {"type": "string", "description": "Path to a local Git repository checkout."},
                "files": {"type": "string", "description": "Optional comma-separated repo-relative source files."},
                "target": {"type": "string", "description": "Optional repo-relative directory scope."},
                "provider": {"type": "string", "description": "Model provider (codex, claude, openai, anthropic, deepseek, openrouter, ollama, mock)."},
                "model": {"type": "string", "description": "Optional model override."},
                "count": {"type": "integer", "minimum": 1, "maximum": 16, "default": 4},
                "prove_runs": {"type": "integer", "minimum": 1, "maximum": 5, "default": 3},
                "test_cmd": {"type": "string", "description": "Optional test command override."},
                "lang": {"type": "string", "enum": ["en", "zh"], "default": "en"},
            },
        },
    },
    {
        "name": "siever_audit_diff",
        "description": "Run diff-scoped mutation and 3x Red-Green --prove checks restricted to changed lines between base and head in disposable Git worktrees. Executes project build/test commands and generated test code.",
        "annotations": {"readOnlyHint": False},
        "inputSchema": {
            "type": "object",
            "additionalProperties": False,
            "required": ["repo_dir"],
            "properties": {
                "repo_dir": {"type": "string", "description": "Path to a local Git repository checkout."},
                "base": {"type": "string", "default": "main", "description": "Base git ref for three-dot diff."},
                "head": {"type": "string", "default": "HEAD", "description": "Head git ref to inspect."},
                "files": {"type": "string", "description": "Optional comma-separated repo-relative files."},
                "provider": {"type": "string", "description": "Model provider override."},
                "model": {"type": "string", "description": "Optional model override."},
                "count": {"type": "integer", "minimum": 1, "maximum": 16, "default": 4},
                "prove_runs": {"type": "integer", "minimum": 1, "maximum": 5, "default": 3},
                "test_cmd": {"type": "string", "description": "Optional test command override."},
                "lang": {"type": "string", "enum": ["en", "zh"], "default": "en"},
            },
        },
    },
]


def _resolve_siever_cmd() -> list[str]:
    env_bin = os.environ.get("SIEVER_BIN", "").strip()
    if env_bin and Path(env_bin).is_file():
        return [env_bin]
    for cand in (shutil.which("siever"), str(ROOT / "siever")):
        if cand and Path(cand).is_file():
            return [cand]
    go_bin = shutil.which("go")
    if go_bin and (ROOT / "cmd/siever").is_dir():
        return [go_bin, "run", "./cmd/siever"]
    raise FileNotFoundError("siever binary not found; set SIEVER_BIN or build with `CGO_ENABLED=0 go build ./cmd/siever`")


def _validate_repo_dir(raw: Any) -> Path:
    if not isinstance(raw, str) or not raw.strip():
        raise ValueError("repo_dir must be a non-empty string")
    p = Path(raw).expanduser().resolve()
    if not p.is_dir():
        raise ValueError(f"repo_dir does not exist or is not a directory: {p}")
    return p


def _run_tool(name: str, args: dict[str, Any]) -> tuple[str, bool]:
    repo_dir = _validate_repo_dir(args.get("repo_dir"))
    if name == "siever_ci_snapshot":
        cmd = [sys.executable, str(SNAPSHOT_SCRIPT), "--repo-dir", str(repo_dir)]
        if args.get("repo"):
            cmd += ["--repo", str(args["repo"])]
        for flag, key in (("--days", "days"), ("--max-runs", "max_runs"), ("--max-job-samples", "max_job_samples")):
            if key in args and args[key] is not None:
                cmd += [flag, str(int(args[key]))]
        if args.get("offline"):
            cmd.append("--offline")
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=180)
        if proc.returncode != 0:
            return (proc.stderr.strip() or proc.stdout.strip() or f"exit {proc.returncode}"), True
        return proc.stdout.strip(), False

    if name in ("siever_prove_gap", "siever_audit_diff"):
        sub = "challenge" if name == "siever_prove_gap" else "diff"
        cmd = _resolve_siever_cmd() + [sub, "--repo", str(repo_dir), "--prove", "--format", "json"]
        if sub == "diff":
            if args.get("base"):
                cmd += ["--base", str(args["base"])]
            if args.get("head"):
                cmd += ["--head", str(args["head"])]
        elif args.get("target"):
            cmd += ["--target", str(args["target"])]
        for flag, key in (("--files", "files"), ("--provider", "provider"), ("--model", "model"), ("--test-cmd", "test_cmd"), ("--lang", "lang")):
            if args.get(key):
                cmd += [flag, str(args[key])]
        for flag, key in (("--count", "count"), ("--prove-runs", "prove_runs")):
            if key in args and args[key] is not None:
                cmd += [flag, str(int(args[key]))]
        proc = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True, timeout=420)
        out = proc.stdout.strip()
        if proc.returncode != 0 and not out:
            return (proc.stderr.strip() or f"siever {sub} exited {proc.returncode}"), True
        return out or proc.stderr.strip(), (proc.returncode != 0)

    raise KeyError(f"Unknown tool: {name}")


def handle_message(msg: dict[str, Any]) -> dict[str, Any] | None:
    req_id = msg.get("id")
    method = msg.get("method")
    params = msg.get("params") or {}
    if method == "notifications/initialized" or (req_id is None and isinstance(method, str) and method.startswith("notifications/")):
        return None
    if method == "initialize":
        return {"jsonrpc": "2.0", "id": req_id, "result": {
            "protocolVersion": PROTOCOL_VERSION,
            "capabilities": {"tools": {}},
            "serverInfo": SERVER_INFO,
        }}
    if method == "ping":
        return {"jsonrpc": "2.0", "id": req_id, "result": {}}
    if method == "tools/list":
        return {"jsonrpc": "2.0", "id": req_id, "result": {"tools": TOOLS}}
    if method == "tools/call":
        tname = params.get("name")
        targs = params.get("arguments") or {}
        if not isinstance(tname, str) or not isinstance(targs, dict):
            return {"jsonrpc": "2.0", "id": req_id, "error": {"code": -32602, "message": "Invalid tool call params"}}
        try:
            text, is_err = _run_tool(tname, targs)
            return {"jsonrpc": "2.0", "id": req_id, "result": {"content": [{"type": "text", "text": text}], "isError": is_err}}
        except KeyError as exc:
            return {"jsonrpc": "2.0", "id": req_id, "error": {"code": -32602, "message": str(exc)}}
        except Exception as exc:
            return {"jsonrpc": "2.0", "id": req_id, "result": {"content": [{"type": "text", "text": str(exc)}], "isError": True}}
    return {"jsonrpc": "2.0", "id": req_id, "error": {"code": -32601, "message": f"Method not found: {method}"}}


def main() -> int:
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except json.JSONDecodeError as exc:
            resp = {"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": f"Parse error: {exc}"}}
        else:
            resp = handle_message(msg) if isinstance(msg, dict) else {"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "Invalid Request"}}
        if resp is not None:
            sys.stdout.write(json.dumps(resp, ensure_ascii=False) + "\n")
            sys.stdout.flush()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
