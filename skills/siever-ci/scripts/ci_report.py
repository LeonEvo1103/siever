#!/usr/bin/env python3
"""Optional zero-dependency LLM API reporter for siever-ci in headless CI.

Reads an objective `ci_snapshot.py` JSON report, `SKILL.md`, and repository
`.github/workflows/*.yml` files, then calls either:
  - Any OpenAI-compatible Chat Completions API (`OPENAI_API_KEY`, optional `OPENAI_BASE_URL`), or
  - Anthropic Messages API (`ANTHROPIC_API_KEY`).

Uses Python stdlib only (`urllib.request`). Never fabricates output on failure.
"""
from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

DEFAULT_OPENAI_BASE = "https://api.openai.com/v1"
DEFAULT_OPENAI_MODEL = "gpt-5.4-mini"
DEFAULT_ANTHROPIC_URL = "https://api.anthropic.com/v1/messages"
DEFAULT_ANTHROPIC_MODEL = "claude-sonnet-4-5"
MAX_WORKFLOW_BYTES = 40_000
MAX_SNAPSHOT_BYTES = 120_000


def load_workflow_snippets(repo_dir: Path | None) -> dict[str, str]:
    if not repo_dir:
        return {}
    wf_dir = repo_dir / ".github/workflows"
    if not wf_dir.is_dir():
        return {}
    out: dict[str, str] = {}
    used = 0
    for wf in sorted(list(wf_dir.glob("*.yml")) + list(wf_dir.glob("*.yaml"))):
        rel = str(wf.relative_to(repo_dir))
        try:
            text = wf.read_text(errors="replace")
        except OSError:
            continue
        if used + len(text) > MAX_WORKFLOW_BYTES:
            remain = max(0, MAX_WORKFLOW_BYTES - used)
            if remain > 200:
                out[rel] = text[:remain] + "\n# [truncated]"
            break
        out[rel] = text
        used += len(text)
    return out


def build_prompt(skill_text: str, snapshot_text: str, workflows: dict[str, str], lang: str) -> tuple[str, str]:
    if len(snapshot_text) > MAX_SNAPSHOT_BYTES:
        snapshot_text = snapshot_text[:MAX_SNAPSHOT_BYTES] + "\n/* snapshot truncated for prompt budget */"
    system = (
        "You are a strict, read-only CI & test-trustworthiness auditor following siever-ci.\n"
        "Never fabricate numbers, never claim 100% coverage when sampling is partial/truncated, "
        "never call workflow reruns proven flaky tests, and never recommend auto-deleting unit tests.\n"
        f"Write the final report in {'concise Chinese' if lang == 'zh' else 'concise English'} Markdown."
    )
    user_parts = [
        "## Skill Specification (`SKILL.md`)\n" + skill_text.strip(),
        "## Objective Snapshot JSON (`siever-ci-snapshot-v3`)\n```json\n" + snapshot_text.strip() + "\n```",
    ]
    if workflows:
        wf_blocks = [f"### `{name}`\n```yaml\n{body.strip()}\n```" for name, body in workflows.items()]
        user_parts.append("## Repository Workflows\n" + "\n\n".join(wf_blocks))
    user_parts.append(
        "## Task\nProduce a concise periodic CI & test-trustworthiness audit digest covering:\n"
        "1. Sampled CI time, coverage/truncation state, and Step-level bucket attribution (`e2e`, `integration`, `unit`, `build_release`, `static_policy`, `other`, using `other/mixed` whenever inseparable).\n"
        "2. Verified workflow issues & redundancy candidates for PR 1 (CI Slimming) with exact file/line references and rejected false positives.\n"
        "3. Suspected fake-green / skipped / sleep-based test smells for human sign-off (never auto-delete).\n"
        "4. Top 3–5 concrete core hardening or E2E handoff candidates for PR 2."
    )
    return system, "\n\n".join(user_parts)


def detect_provider(explicit: str) -> str:
    if explicit and explicit != "auto":
        return explicit
    if os.environ.get("OPENAI_API_KEY"):
        return "openai"
    if os.environ.get("ANTHROPIC_API_KEY"):
        return "anthropic"
    raise RuntimeError("No API key found: set OPENAI_API_KEY (or OpenAI-compatible OPENAI_BASE_URL) or ANTHROPIC_API_KEY")


def call_openai(system: str, user: str, model: str, timeout: int) -> str:
    api_key = os.environ.get("OPENAI_API_KEY", "").strip()
    if not api_key:
        raise RuntimeError("OPENAI_API_KEY is not set")
    base = (os.environ.get("OPENAI_BASE_URL") or DEFAULT_OPENAI_BASE).rstrip("/")
    url = base if base.endswith("/chat/completions") else f"{base}/chat/completions"
    payload = {
        "model": model or os.environ.get("SIEVER_CI_MODEL") or DEFAULT_OPENAI_MODEL,
        "temperature": 0.1,
        "messages": [
            {"role": "system", "content": system},
            {"role": "user", "content": user},
        ],
    }
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json", "Authorization": f"Bearer {api_key}"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        data = json.loads(resp.read().decode("utf-8"))
    choices = data.get("choices") or []
    if not choices or not isinstance(choices[0], dict):
        raise RuntimeError(f"Unexpected OpenAI-compatible response shape: {list(data.keys())}")
    content = (choices[0].get("message") or {}).get("content")
    if not isinstance(content, str) or not content.strip():
        raise RuntimeError("OpenAI-compatible API returned empty content")
    return content.strip()


def call_anthropic(system: str, user: str, model: str, timeout: int) -> str:
    api_key = os.environ.get("ANTHROPIC_API_KEY", "").strip()
    if not api_key:
        raise RuntimeError("ANTHROPIC_API_KEY is not set")
    url = os.environ.get("ANTHROPIC_API_URL") or DEFAULT_ANTHROPIC_URL
    payload = {
        "model": model or os.environ.get("SIEVER_CI_MODEL") or DEFAULT_ANTHROPIC_MODEL,
        "max_tokens": 4096,
        "system": system,
        "messages": [{"role": "user", "content": user}],
    }
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Content-Type": "application/json",
            "x-api-key": api_key,
            "anthropic-version": "2023-06-01",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        data = json.loads(resp.read().decode("utf-8"))
    blocks = data.get("content") or []
    texts = [b.get("text", "") for b in blocks if isinstance(b, dict) and b.get("type") == "text"]
    combined = "\n".join(t for t in texts if t).strip()
    if not combined:
        raise RuntimeError(f"Anthropic API returned empty text content: {list(data.keys())}")
    return combined


def main() -> int:
    ap = argparse.ArgumentParser(description="Generate a periodic siever-ci audit digest via OpenAI-compatible or Anthropic API.")
    ap.add_argument("--snapshot", required=True, help="Path to ci_snapshot.py JSON output")
    ap.add_argument("--skill", default=str(Path(__file__).resolve().parent.parent / "SKILL.md"), help="Path to SKILL.md")
    ap.add_argument("--repo-dir", default="", help="Optional repository dir to include .github/workflows/*.yml")
    ap.add_argument("--provider", default="auto", choices=("auto", "openai", "anthropic"), help="API provider")
    ap.add_argument("--model", default="", help="Model override (or set SIEVER_CI_MODEL)")
    ap.add_argument("--lang", default="en", choices=("en", "zh"), help="Output report language")
    ap.add_argument("--timeout", type=int, default=120, help="HTTP timeout in seconds")
    ap.add_argument("--out", default="", help="Optional output markdown file path")
    ap.add_argument("--dry-run", action="store_true", help="Validate inputs and print prompt stats without calling an API")
    args = ap.parse_args()

    snapshot_text = Path(args.snapshot).read_text(encoding="utf-8")
    json.loads(snapshot_text)  # validate JSON early
    skill_text = Path(args.skill).read_text(encoding="utf-8")
    workflows = load_workflow_snippets(Path(args.repo_dir).resolve()) if args.repo_dir else {}
    system, user = build_prompt(skill_text, snapshot_text, workflows, args.lang)

    if args.dry_run:
        print(json.dumps({
            "dry_run": True,
            "workflows_included": sorted(workflows.keys()),
            "system_chars": len(system),
            "user_chars": len(user),
        }, indent=2))
        return 0

    try:
        provider = detect_provider(args.provider)
        if provider == "openai":
            report = call_openai(system, user, args.model, args.timeout)
        else:
            report = call_anthropic(system, user, args.model, args.timeout)
    except (RuntimeError, urllib.error.URLError, json.JSONDecodeError) as exc:
        print(f"ci_report error: {exc}", file=sys.stderr)
        return 1

    if args.out:
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(report + "\n", encoding="utf-8")
    else:
        print(report)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
