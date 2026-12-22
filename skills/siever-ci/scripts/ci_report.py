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
import http.client
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from collections import Counter
from pathlib import Path

DEFAULT_OPENAI_BASE = "https://api.openai.com/v1"
DEFAULT_OPENAI_MODEL = "gpt-5.4-mini"
DEFAULT_ANTHROPIC_URL = "https://api.anthropic.com/v1/messages"
DEFAULT_ANTHROPIC_MODEL = "claude-sonnet-4-5"
MAX_WORKFLOW_BYTES = 32_000
MAX_SNAPSHOT_BYTES = 60_000
MAX_STATIC_LINTER_BYTES = 6_000
MAX_TEST_SNIPPET_BYTES = 16_000
MAX_TEST_SNIPPETS = 5
TEST_SNIPPET_RADIUS = 25
MAX_PR_BYTES = 14_000
MAX_PR_BODY_CHARS = 500
MAX_PR_FILES_DISPLAY = 10
MAX_COMMIT_FILES_DISPLAY = 6
FIX_SUBJ_RE = re.compile(r"(^[^a-zA-Z]*\b(fix|bug)\b|\bfix(es|ed)?\b)", re.I)
TEST_FILE_RE = re.compile(
    r"(_test\.go$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]+\.py$|_test\.py$|_spec\.rb$|Test\.java$|Tests\.cs$|(^|/)(__tests__|tests|src/test)/)",
    re.I,
)


def is_test_file(path: str) -> bool:
    return bool(TEST_FILE_RE.search(path))


def _cap_static_linters(compact: dict, budget: int = MAX_STATIC_LINTER_BYTES) -> None:
    """Keep combined actionlint + zizmor payload under budget so runtime telemetry is never truncated."""
    def size_of() -> int:
        return sum(len(json.dumps(compact.get(k) or {}, ensure_ascii=False)) for k in ("actionlint", "zizmor"))

    while size_of() > budget:
        trimmed = False
        for key in ("zizmor", "actionlint"):
            sec = compact.get(key)
            if isinstance(sec, dict) and isinstance(sec.get("findings"), list) and sec["findings"]:
                sec["findings"].pop()
                sec["truncated_count"] = int(sec.get("truncated_count") or 0) + 1
                trimmed = True
                if size_of() <= budget:
                    break
        if not trimmed:
            break


def compact_snapshot_for_prompt(snapshot_obj: dict) -> str:
    """Keep 100% of aggregates, sampling, reconciliation, smells, and unreconciled rows while trimming bulky reconciled job_details."""
    compact = json.loads(json.dumps(snapshot_obj))
    _cap_static_linters(compact)
    at = compact.get("actions_telemetry")
    if isinstance(at, dict) and isinstance(at.get("job_details"), list):
        details = at["job_details"]
        unreconciled = [d for d in details if isinstance(d, dict) and d.get("status") != "completed"]
        at["job_details_omitted_reconciled_count"] = len(details) - len(unreconciled)
        at["job_details"] = unreconciled[:15]
    text = json.dumps(compact, indent=2, ensure_ascii=False)
    if len(text) > MAX_SNAPSHOT_BYTES:
        text = json.dumps(compact, separators=(",", ":"), ensure_ascii=False)
    if len(text) > MAX_SNAPSHOT_BYTES:
        text = text[:MAX_SNAPSHOT_BYTES] + "\n/* snapshot truncated for prompt budget */"
    return text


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


def load_test_snippets(
    repo_dir: Path | None,
    snapshot_obj: dict,
    max_items: int = MAX_TEST_SNIPPETS,
    radius: int = TEST_SNIPPET_RADIUS,
    max_bytes: int = MAX_TEST_SNIPPET_BYTES,
) -> list[dict]:
    if not repo_dir:
        return []
    smells = snapshot_obj.get("test_smells") or {}
    ordered: list[tuple[str, dict]] = []
    for kind, key in (
        ("empty_catch", "empty_catch_samples"),
        ("go_swallowed_err", "go_swallowed_err_samples"),
        ("hardcoded_sleep", "hardcoded_sleep_samples"),
        ("skipped", "skipped_samples"),
    ):
        for item in smells.get(key) or []:
            if kind == "skipped" and item.get("conditional"):
                continue
            ordered.append((kind, item))

    root = repo_dir.resolve()
    seen_buckets: set[tuple[str, int]] = set()
    out: list[dict] = []
    used = 0
    for kind, item in ordered:
        if len(out) >= max_items:
            break
        rel = str(item.get("file") or "")
        line = int(item.get("line") or 0)
        if not rel or line <= 0:
            continue
        bucket = (rel, line // max(1, radius))
        if bucket in seen_buckets:
            continue
        try:
            target = (root / rel).resolve()
            target.relative_to(root)
            if not target.is_file():
                continue
            lines = target.read_text(errors="replace").splitlines()
        except Exception:
            continue
        start = max(1, line - radius)
        end = min(len(lines), line + radius)
        body = "\n".join(f"{ln:4d}: {lines[ln - 1]}" for ln in range(start, end + 1))
        if used + len(body) > max_bytes:
            continue
        seen_buckets.add(bucket)
        used += len(body)
        out.append({"kind": kind, "file": rel, "line": line, "start_line": start, "end_line": end, "code": body})
    return out


def _summarize_files(files: list[str], display_limit: int) -> dict:
    """Compute test/prod flags over the FULL file list before truncating display files."""
    deduped = list(dict.fromkeys(f for f in files if f))
    test_count = sum(1 for f in deduped if is_test_file(f))
    return {
        "touches_test": test_count > 0,
        "test_file_count": test_count,
        "prod_file_count": len(deduped) - test_count,
        "total_files": len(deduped),
        "files": deduped[:display_limit],
        "files_truncated": max(0, len(deduped) - display_limit),
    }


def load_recent_git_hotspots(repo_dir: Path | None, limit: int = 40) -> dict:
    if not repo_dir:
        return {"available": False, "note": "repo_dir not provided"}
    try:
        p = subprocess.run(
            ["git", "log", "--first-parent", "-m", f"-n{limit}", "--name-only", "--format=COMMIT\t%h\t%s"],
            cwd=repo_dir, capture_output=True, text=True, timeout=10,
        )
    except Exception as exc:
        return {"available": False, "note": str(exc)[:120]}
    if p.returncode != 0 or not p.stdout.strip():
        return {"available": False, "note": (p.stderr.strip() or "git log empty")[:120]}

    commits: list[dict] = []
    by_sha: dict[str, dict] = {}
    cur: dict | None = None
    for raw_line in p.stdout.splitlines():
        if raw_line.startswith("COMMIT\t"):
            parts = raw_line.split("\t", 2)
            sha = parts[1]
            subj = parts[2] if len(parts) > 2 else ""
            if sha in by_sha:
                cur = by_sha[sha]
            else:
                cur = {"sha": sha, "subject": subj, "files": []}
                by_sha[sha] = cur
                commits.append(cur)
        elif cur is not None and raw_line.strip():
            f = raw_line.strip()
            if f not in cur["files"]:
                cur["files"].append(f)

    churn: Counter[str] = Counter()
    recent_fixes = []
    recent_commits = []
    for idx, c in enumerate(commits):
        for f in c["files"]:
            if not is_test_file(f):
                churn[f] += 1
        entry = {"sha": c["sha"], "subject": c["subject"][:100], **_summarize_files(c["files"], MAX_COMMIT_FILES_DISPLAY)}
        if idx < 10:
            recent_commits.append(entry)
        if FIX_SUBJ_RE.search(c["subject"]) and len(recent_fixes) < 10:
            recent_fixes.append(entry)

    return {
        "available": True,
        "commits_inspected": len(commits),
        "shallow_note": "limited git history (<10 commits; fetch-depth may be shallow)" if len(commits) < 10 else "",
        "top_churn_files": [{"file": f, "touches": n} for f, n in churn.most_common(10)],
        "recent_commits": recent_commits,
        "recent_fix_commits": recent_fixes,
    }


def _clean_pr_body(body: str | None, max_chars: int = MAX_PR_BODY_CHARS) -> str:
    if not body:
        return ""
    compact = re.sub(r"\r\n?", "\n", body).strip()
    compact = re.sub(r"\n{3,}", "\n\n", compact)
    if len(compact) > max_chars:
        return compact[:max_chars].rstrip() + " ... [truncated]"
    return compact


def _trim_prs_to_budget(payload: dict, budget: int = MAX_PR_BYTES) -> dict:
    """Keep open & merged PR metadata under budget by shortening bodies or dropping oldest merged PRs first."""
    def size_of() -> int:
        return len(json.dumps(payload, ensure_ascii=False))

    if size_of() <= budget:
        return payload
    for key in ("merged_prs", "open_prs"):
        for pr in payload.get(key) or []:
            if len(pr.get("body") or "") > 180:
                pr["body"] = pr["body"][:180].rstrip() + " ... [truncated]"
                if size_of() <= budget:
                    return payload
    for key in ("merged_prs", "open_prs"):
        items = payload.get(key) or []
        while items and size_of() > budget:
            items.pop()
            payload["truncated_prs_count"] = int(payload.get("truncated_prs_count") or 0) + 1
    return payload


def load_recent_prs(
    repo_dir: Path | None,
    repo_slug: str = "",
    open_limit: int = 10,
    merged_limit: int = 10,
    offline: bool = False,
) -> dict:
    if offline:
        return {
            "available": False,
            "status": "offline",
            "note": "PR data not fetched (offline mode); write 'PR 数据未获取' / 'PR data unavailable' and do NOT guess PRs.",
            "open_prs": [],
            "merged_prs": [],
            "errors": [],
        }
    if not repo_dir and not repo_slug:
        return {
            "available": False,
            "status": "unavailable",
            "note": "PR data not fetched (neither repo_dir nor repo_slug provided); do NOT guess PRs.",
            "open_prs": [],
            "merged_prs": [],
            "errors": ["repo_dir and repo_slug missing"],
        }

    fields = "number,title,state,url,body,files,headRefName,updatedAt"
    results: dict[str, list[dict]] = {"open": [], "merged": []}
    ok_map: dict[str, bool] = {"open": False, "merged": False}
    errors: list[str] = []

    for state, lim in (("open", open_limit), ("merged", merged_limit)):
        cmd = ["gh", "pr", "list", "--state", state, "--limit", str(lim), "--json", fields]
        if repo_slug:
            cmd.extend(["-R", repo_slug])
        try:
            p = subprocess.run(cmd, cwd=repo_dir if repo_dir else None, capture_output=True, text=True, timeout=20)
        except Exception as exc:
            errors.append(f"{state}: {str(exc)[:140]}")
            continue
        if p.returncode != 0:
            err = (p.stderr or p.stdout or f"exit {p.returncode}").strip().splitlines()[0]
            errors.append(f"{state}: {err[:140]}")
            continue
        try:
            raw_items = json.loads(p.stdout or "[]")
        except json.JSONDecodeError as exc:
            errors.append(f"{state}: invalid json ({exc})")
            continue
        if not isinstance(raw_items, list):
            errors.append(f"{state}: unexpected JSON type")
            continue

        ok_map[state] = True
        parsed: list[dict] = []
        for item in raw_items:
            if not isinstance(item, dict):
                continue
            file_paths = [
                str(f.get("path"))
                for f in (item.get("files") or [])
                if isinstance(f, dict) and f.get("path")
            ]
            parsed.append({
                "number": item.get("number"),
                "title": str(item.get("title") or "")[:140],
                "state": str(item.get("state") or state.upper()),
                "head_ref": str(item.get("headRefName") or ""),
                "updated_at": str(item.get("updatedAt") or ""),
                "url": str(item.get("url") or ""),
                "body": _clean_pr_body(item.get("body")),
                **_summarize_files(file_paths, MAX_PR_FILES_DISPLAY),
            })
        results[state] = parsed

    if ok_map["open"] and ok_map["merged"]:
        status, available, note = "ok", True, ""
    elif ok_map["open"] or ok_map["merged"]:
        missing = "merged" if not ok_map["merged"] else "open"
        status = "partial"
        available = True
        note = f"{missing} PRs unavailable ({'; '.join(errors)}); report unavailable and do NOT guess missing PRs."
    else:
        status = "unavailable"
        available = False
        note = f"PR data unavailable ({'; '.join(errors)}); explicitly write 'PR 数据未获取' / 'PR data unavailable' and do NOT guess PRs."

    payload = {
        "available": available,
        "status": status,
        "repo": repo_slug or None,
        "open_count": len(results["open"]) if ok_map["open"] else None,
        "merged_count": len(results["merged"]) if ok_map["merged"] else None,
        "open_prs": results["open"],
        "merged_prs": results["merged"],
        "truncated_prs_count": 0,
        "errors": errors,
        "note": note,
    }
    return _trim_prs_to_budget(payload)


def build_prompt(
    skill_text: str,
    snapshot_text: str,
    workflows: dict[str, str],
    lang: str,
    test_snippets: list[dict] | None = None,
    git_hotspots: dict | None = None,
    recent_prs: dict | None = None,
) -> tuple[str, str]:
    if len(snapshot_text) > MAX_SNAPSHOT_BYTES:
        snapshot_text = snapshot_text[:MAX_SNAPSHOT_BYTES] + "\n/* snapshot truncated for prompt budget */"
    labels_rule = (
        "Every entry in the CI Protection & Contract Map MUST cite concrete evidence "
        "(PR #N, `file:line`, workflow/job name, or commit SHA) and carry EXACTLY ONE of these 3 labels: "
        "`有测试证据` / `没找到测试` / `需要人确认`. "
        if lang == "zh"
        else "Every entry in the CI Protection & Contract Map MUST cite concrete evidence "
        "(PR #N, `file:line`, workflow/job name, or commit SHA) and carry EXACTLY ONE of these 3 labels: "
        "`TEST_EVIDENCE` / `NO_TEST_FOUND` / `NEEDS_HUMAN_CONFIRMATION`. "
    )
    system = (
        "You are a strict, read-only CI & test-trustworthiness auditor following siever-ci.\n"
        "Never fabricate numbers, never claim 100% coverage when sampling is partial/truncated, "
        "never call workflow reruns proven flaky tests, and never recommend auto-deleting unit tests.\n"
        "If PR data is unavailable or partial, explicitly report it ('PR 数据未获取' / 'PR data unavailable') and NEVER guess PRs.\n"
        "Strict evidence discipline: if you do not have concrete evidence from the supplied JSON/workflows/snippets/PRs, DO NOT write the claim. "
        "Touching a test file (`touches_test: true`) does NOT prove a behavior is locked—it only shows test files were edited.\n"
        + labels_rule
        + "\nIn headless API mode you have NOT executed tests or injected faults: label every fake-green "
        "or hotspot finding strictly as a high-priority candidate requiring human or local coding-agent 3x Red-Green proof.\n"
        f"Write the final report in {'concise Chinese' if lang == 'zh' else 'concise English'} Markdown."
    )
    user_parts = [
        "## Skill Specification (`SKILL.md`)\n" + skill_text.strip(),
        "## Objective Snapshot JSON (`siever-ci-snapshot-v3`)\n```json\n" + snapshot_text.strip() + "\n```",
    ]
    if workflows:
        wf_blocks = [f"### `{name}`\n```yaml\n{body.strip()}\n```" for name, body in workflows.items()]
        user_parts.append("## Repository Workflows\n" + "\n\n".join(wf_blocks))
    if test_snippets:
        snip_blocks = [
            f"### `{s['file']}:{s['line']}` ({s['kind']}, lines {s['start_line']}-{s['end_line']})\n```\n{s['code']}\n```"
            for s in test_snippets
        ]
        user_parts.append("## Prioritized Test Smell Snippets (Bounded Context)\n" + "\n\n".join(snip_blocks))
    if recent_prs is not None:
        user_parts.append("## Recent Pull Requests (Open & Merged)\n```json\n" + json.dumps(recent_prs, indent=2, ensure_ascii=False) + "\n```")
    if git_hotspots and git_hotspots.get("available"):
        user_parts.append("## Recent Git Churn & `fix:` Commits\n```json\n" + json.dumps(git_hotspots, indent=2, ensure_ascii=False) + "\n```")
    user_parts.append(
        "## Task\nProduce a concise periodic CI & test-trustworthiness audit digest covering:\n"
        "1. Sampled CI time, coverage/truncation state, and Step-level bucket attribution (`e2e`, `integration`, `unit`, `build_release`, `static_policy`, `other`, using `other/mixed` whenever inseparable).\n"
        "2. **CI Protection & Contract Map** — EVERY item MUST cite concrete evidence (`PR #N`, `file:line`, workflow/job name, or commit SHA) and be tagged with one of the 3 labels (`有测试证据` / `没找到测试` / `需要人确认` for zh, or `TEST_EVIDENCE` / `NO_TEST_FOUND` / `NEEDS_HUMAN_CONFIRMATION` for en). Omit anything lacking evidence. Never equate `touches_test: true` with 'behavior proven locked':\n"
        "   - What CI currently runs/guards (exact workflow jobs & commands vs. skipped/unobserved blind spots; note that without reading full test code, CI command presence != behavior lock).\n"
        "   - Open & recently merged PRs (citing PR #N, status, description intent, and full-file `touches_test` status; if PR data is unavailable, state 'PR 数据未获取' / 'PR data unavailable' and do not guess) whose behaviors are unpinned or need human contract sign-off *before* locking with tests.\n"
        "   - Evidence-backed cross-links between workflows, triggers/path filters, env flags, PRs, and test suites.\n"
        "3. Verified workflow issues & redundancy candidates for PR 1 (CI Slimming) with exact file/line references and rejected false positives.\n"
        "4. High-priority fake-green / skipped / sleep-based test candidates for human or local-agent verification (never claim runtime-proven, never auto-delete).\n"
        "5. Top 3–5 concrete core hardening or E2E handoff candidates for PR 2 (state the contract to confirm with a human before adding any regression lock)."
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
        "stream": True,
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
        ctype = (getattr(resp, "headers", None) or {}).get("Content-Type", "")
        if "text/event-stream" in ctype.lower():
            chunks: list[str] = []
            for raw_line in resp:
                line = raw_line.decode("utf-8", errors="replace").strip()
                if not line.startswith("data:"):
                    continue
                body = line[5:].strip()
                if not body or body == "[DONE]":
                    continue
                try:
                    ev = json.loads(body)
                except json.JSONDecodeError:
                    continue
                for ch in ev.get("choices") or []:
                    delta = ch.get("delta") or {}
                    piece = delta.get("content")
                    if isinstance(piece, str) and piece:
                        chunks.append(piece)
            content = "".join(chunks).strip()
            if not content:
                raise RuntimeError("OpenAI-compatible SSE stream returned empty content")
            return content

        raw_body = resp.read().decode("utf-8")
        # Some gateways stream SSE without setting text/event-stream header
        if raw_body.lstrip().startswith("data:"):
            chunks = []
            for line in raw_body.splitlines():
                line = line.strip()
                if not line.startswith("data:"):
                    continue
                body = line[5:].strip()
                if not body or body == "[DONE]":
                    continue
                try:
                    ev = json.loads(body)
                except json.JSONDecodeError:
                    continue
                for ch in ev.get("choices") or []:
                    piece = (ch.get("delta") or {}).get("content")
                    if isinstance(piece, str) and piece:
                        chunks.append(piece)
            content = "".join(chunks).strip()
            if not content:
                raise RuntimeError("OpenAI-compatible stream returned empty content")
            return content

        data = json.loads(raw_body)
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
    ap.add_argument("--repo-dir", default="", help="Optional repository dir to include .github/workflows/*.yml, recent git hotspots, and PRs")
    ap.add_argument("--repo", default="", help="Optional owner/repo slug for gh pr list (defaults to snapshot repo_slug)")
    ap.add_argument("--offline", action="store_true", help="Skip live gh pr list lookup and mark PR data as unavailable")
    ap.add_argument("--include-test-snippets", action="store_true", help="Opt-in: attach up to 5 bounded (+-25 line) test code snippets around top test smells")
    ap.add_argument("--provider", default="auto", choices=("auto", "openai", "anthropic"), help="API provider")
    ap.add_argument("--model", default="", help="Model override (or set SIEVER_CI_MODEL)")
    ap.add_argument("--lang", default="en", choices=("en", "zh"), help="Output report language")
    ap.add_argument("--timeout", type=int, default=120, help="HTTP timeout in seconds")
    ap.add_argument("--out", default="", help="Optional output markdown file path")
    ap.add_argument("--dry-run", action="store_true", help="Validate inputs and print prompt stats without calling an API")
    args = ap.parse_args()

    snapshot_text = Path(args.snapshot).read_text(encoding="utf-8")
    snapshot_obj = json.loads(snapshot_text)  # validate JSON early
    compact_text = compact_snapshot_for_prompt(snapshot_obj)
    skill_text = Path(args.skill).read_text(encoding="utf-8")
    repo_path = Path(args.repo_dir).resolve() if args.repo_dir else None
    repo_slug = str(args.repo or snapshot_obj.get("repo_slug") or "")
    workflows = load_workflow_snippets(repo_path)
    test_snippets = load_test_snippets(repo_path, snapshot_obj) if (args.include_test_snippets and repo_path) else []
    git_hotspots = load_recent_git_hotspots(repo_path) if repo_path else None
    recent_prs = load_recent_prs(repo_path, repo_slug=repo_slug, offline=args.offline)
    system, user = build_prompt(skill_text, compact_text, workflows, args.lang, test_snippets, git_hotspots, recent_prs)

    if args.dry_run:
        print(json.dumps({
            "dry_run": True,
            "workflows_included": sorted(workflows.keys()),
            "test_snippets_included": [f"{s['file']}:{s['line']} ({s['kind']})" for s in test_snippets],
            "git_hotspots_available": bool(git_hotspots and git_hotspots.get("available")),
            "recent_prs_status": recent_prs.get("status"),
            "recent_prs_open_count": recent_prs.get("open_count"),
            "recent_prs_merged_count": recent_prs.get("merged_count"),
            "compact_snapshot_chars": len(compact_text),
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
    except (RuntimeError, urllib.error.URLError, http.client.HTTPException, OSError, json.JSONDecodeError) as exc:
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
