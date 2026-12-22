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
    r"(_test\.go$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]+\.py$|_test\.py$|_spec\.rb$|Test\.java$|Tests\.cs$|Tests\.swift$)",
    re.I,
)
TEST_CODE_EXT_RE = re.compile(r"\.(go|ts|tsx|js|jsx|mjs|cjs|py|rb|java|cs|swift|rs)$", re.I)
MONOREPO_PKG_TEST_RE = re.compile(r"(^|/)(packages|pkgs|libs|crates|modules)/test/", re.I)


def is_test_file(path: str) -> bool:
    norm = path.replace("\\", "/")
    if TEST_FILE_RE.search(norm):
        return True
    if not TEST_CODE_EXT_RE.search(norm):
        return False
    if re.search(r"(^|/)(__tests__|tests|src/test)/", norm, re.I):
        return True
    if re.search(r"(^|/)test/", norm, re.I):
        if MONOREPO_PKG_TEST_RE.search(norm) or re.search(r"(^|/)test/(?:.*/)?src/", norm, re.I):
            return False
        return True
    return False


def _cap_static_linters(compact: dict, budget: int = MAX_STATIC_LINTER_BYTES) -> None:
    """Keep combined actionlint + zizmor payload under budget while preserving High/Medium zizmor findings first."""
    def size_of() -> int:
        return sum(len(json.dumps(compact.get(k) or {}, ensure_ascii=False)) for k in ("actionlint", "zizmor"))

    def drop_from(key: str, *, only_low_zizmor: bool = False) -> bool:
        sec = compact.get(key)
        if not (isinstance(sec, dict) and isinstance(sec.get("findings"), list) and sec["findings"]):
            return False
        if only_low_zizmor:
            last = sec["findings"][-1]
            sev = str((last.get("severity") if isinstance(last, dict) else "") or "").lower()
            if sev in ("high", "medium", "critical"):
                return False
        sec["findings"].pop()
        sec["truncated_count"] = int(sec.get("truncated_count") or 0) + 1
        return True

    # Phase 1: trim lower-priority actionlint + low/info zizmor before ever touching High/Medium zizmor
    while size_of() > budget:
        if drop_from("actionlint"):
            continue
        if drop_from("zizmor", only_low_zizmor=True):
            continue
        if drop_from("zizmor", only_low_zizmor=False):
            continue
        break


def compact_snapshot_for_prompt(snapshot_obj: dict) -> str:
    """Keep aggregates, sampling, reconciliation, High zizmor findings, and telemetry intact via field-level trimming (never raw-slicing JSON)."""
    compact = json.loads(json.dumps(snapshot_obj))
    _cap_static_linters(compact)
    at = compact.get("actions_telemetry")
    if isinstance(at, dict) and isinstance(at.get("job_details"), list):
        details = at["job_details"]
        unreconciled = [d for d in details if isinstance(d, dict) and d.get("status") != "completed"]
        at["job_details_omitted_reconciled_count"] = len(details) - len(unreconciled)
        at["job_details"] = unreconciled[:15]

    def dump_compact() -> str:
        t = json.dumps(compact, indent=2, ensure_ascii=False)
        return t if len(t) <= MAX_SNAPSHOT_BYTES else json.dumps(compact, separators=(",", ":"), ensure_ascii=False)

    text = dump_compact()
    if len(text) <= MAX_SNAPSHOT_BYTES:
        return text

    # Structured field-level trimming order (preserves actions_telemetry aggregates & High zizmor)
    inv = compact.get("test_inventory")
    if isinstance(inv, dict):
        if isinstance(inv.get("unreferenced_by_ci_files"), list) and len(inv["unreferenced_by_ci_files"]) > 25:
            extra = len(inv["unreferenced_by_ci_files"]) - 25
            inv["unreferenced_by_ci_files"] = inv["unreferenced_by_ci_files"][:25]
            inv["unreferenced_truncated_count"] = int(inv.get("unreferenced_truncated_count") or 0) + extra
        if isinstance(inv.get("unreferenced_by_ci_groups"), list):
            for grp in inv["unreferenced_by_ci_groups"]:
                if isinstance(grp, dict) and isinstance(grp.get("files"), list) and len(grp["files"]) > 5:
                    grp["files"] = grp["files"][:5]
        if isinstance(inv.get("traced_ci_files"), list) and len(inv["traced_ci_files"]) > 15:
            inv["traced_ci_files"] = inv["traced_ci_files"][:15]
    text = dump_compact()
    if len(text) <= MAX_SNAPSHOT_BYTES:
        return text

    if isinstance(at, dict) and isinstance(at.get("job_details"), list) and at["job_details"]:
        at["job_details_omitted_for_budget"] = len(at["job_details"])
        at["job_details"] = []
    smells = compact.get("test_smells")
    if isinstance(smells, dict):
        for k in ("skipped_samples", "hardcoded_sleep_samples", "empty_catch_samples", "go_swallowed_err_samples"):
            if isinstance(smells.get(k), list) and len(smells[k]) > 8:
                smells[k] = smells[k][:8]
    for wf in compact.get("workflows") or []:
        if isinstance(wf, dict) and isinstance(wf.get("inline_run_commands"), list) and len(wf["inline_run_commands"]) > 5:
            wf["inline_run_commands"] = wf["inline_run_commands"][:5]
    text = dump_compact()
    if len(text) <= MAX_SNAPSHOT_BYTES:
        return text

    # Trim per-job step arrays while keeping job-level totals, sampled_total_job_sec, and sampled_job_sec_by_workflow
    if isinstance(at, dict) and isinstance(at.get("jobs"), list):
        for j in at["jobs"]:
            if isinstance(j, dict) and isinstance(j.get("steps"), list) and len(j["steps"]) > 5:
                j["steps_omitted_for_budget"] = len(j["steps"]) - 5
                j["steps"] = j["steps"][:5]
    _cap_static_linters(compact, budget=2_500)
    return dump_compact()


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
    inv = snapshot_obj.get("test_inventory") or {}
    ci_wf_found = bool(inv.get("ci_workflows_found"))
    unreferenced_set = set(inv.get("unreferenced_by_ci_files") or [])
    unreferenced_truncated = int(inv.get("unreferenced_truncated_count") or 0) > 0
    ordered_in_ci: list[tuple[str, dict, bool | None]] = []
    ordered_unreferenced: list[tuple[str, dict, bool | None]] = []
    for kind, key in (
        ("empty_catch", "empty_catch_samples"),
        ("go_swallowed_err", "go_swallowed_err_samples"),
        ("hardcoded_sleep", "hardcoded_sleep_samples"),
        ("skipped", "skipped_samples"),
    ):
        for item in smells.get(key) or []:
            if kind == "skipped" and item.get("conditional"):
                continue
            rel_norm = str(item.get("file") or "").replace("\\", "/")
            if not ci_wf_found:
                in_ci: bool | None = None
            elif rel_norm in unreferenced_set:
                in_ci = False
            elif unreferenced_truncated:
                in_ci = None
            else:
                in_ci = True
            (ordered_in_ci if in_ci is not False else ordered_unreferenced).append((kind, item, in_ci))
    ordered = ordered_in_ci + ordered_unreferenced

    root = repo_dir.resolve()
    seen_buckets: set[tuple[str, int]] = set()
    out: list[dict] = []
    used = 0
    for kind, item, in_ci in ordered:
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
        out.append({
            "kind": kind, "file": rel, "line": line, "start_line": start, "end_line": end,
            "referenced_by_ci": in_ci, "code": body,
        })
    return out


def _summarize_files(files: list[str], display_limit: int, *, total_changed: int | None = None) -> dict:
    """Compute test/prod flags over the FULL file list before truncating display files.
    When total_changed > len(files) (e.g., GitHub PR files API caps at 100), never falsely assert touches_test=False.
    """
    deduped = list(dict.fromkeys(f for f in files if f))
    test_count = sum(1 for f in deduped if is_test_file(f))
    incomplete = total_changed is not None and total_changed > len(deduped)
    touches_test: bool | None = True if test_count > 0 else (None if incomplete else False)
    return {
        "touches_test": touches_test,
        "test_file_count": test_count,
        "prod_file_count": len(deduped) - test_count,
        "total_files": total_changed if (total_changed is not None and total_changed >= len(deduped)) else len(deduped),
        "files_incomplete": incomplete,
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


def check_repo_sync(repo_dir: Path | None, repo_slug: str = "", offline: bool = False) -> dict:
    """Compare local HEAD against remote default branch to prevent stale-checkout false positives."""
    if not repo_dir:
        return {"checked": False, "is_stale": False, "note": "repo_dir not provided"}
    try:
        head_p = subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo_dir, capture_output=True, text=True, timeout=5)
        br_p = subprocess.run(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=repo_dir, capture_output=True, text=True, timeout=5)
    except Exception as exc:
        return {"checked": False, "is_stale": False, "note": str(exc)[:120]}
    if head_p.returncode != 0 or not head_p.stdout.strip():
        return {"checked": False, "is_stale": False, "note": "not a git repository"}
    local_head = head_p.stdout.strip()
    local_branch = br_p.stdout.strip() if br_p.returncode == 0 else ""

    if offline or not repo_slug:
        return {
            "checked": False, "is_stale": False, "local_head": local_head[:12], "local_branch": local_branch,
            "note": "remote sync not checked (offline or missing repo_slug)",
        }

    try:
        def_p = subprocess.run(
            ["gh", "api", f"repos/{repo_slug}", "--jq", ".default_branch"],
            cwd=repo_dir, capture_output=True, text=True, timeout=15,
        )
    except Exception as exc:
        return {"checked": False, "is_stale": False, "local_head": local_head[:12], "local_branch": local_branch, "note": str(exc)[:120]}
    if def_p.returncode != 0 or not def_p.stdout.strip():
        return {
            "checked": False, "is_stale": False, "local_head": local_head[:12], "local_branch": local_branch,
            "note": (def_p.stderr.strip() or "failed to resolve default_branch")[:140],
        }
    default_branch = def_p.stdout.strip()

    try:
        cmp_p = subprocess.run(
            ["gh", "api", f"repos/{repo_slug}/compare/{local_head}...{default_branch}"],
            cwd=repo_dir, capture_output=True, text=True, timeout=15,
        )
    except Exception as exc:
        cmp_p = None
        cmp_err = str(exc)[:120]
    else:
        cmp_err = ""

    if cmp_p is not None and cmp_p.returncode == 0:
        try:
            cmp_data = json.loads(cmp_p.stdout)
            # compare/{local_head}...{default_branch}: ahead_by = commits default_branch is ahead of local_head
            behind_by = int(cmp_data.get("ahead_by") or 0)
            ahead_by = int(cmp_data.get("behind_by") or 0)
            commits = cmp_data.get("commits") or []
            remote_sha = (commits[-1].get("sha") if commits else (cmp_data.get("base_commit") or {}).get("sha")) or ""
            is_stale = behind_by > 0
            status = "behind" if (behind_by > 0 and ahead_by == 0) else (
                "diverged" if (behind_by > 0 and ahead_by > 0) else (
                    "ahead_local" if ahead_by > 0 else "identical"
                )
            )
            return {
                "checked": True,
                "is_stale": is_stale,
                "status": status,
                "local_branch": local_branch,
                "local_head": local_head[:12],
                "remote_default_branch": default_branch,
                "remote_default_sha": remote_sha[:12],
                "behind_by": behind_by,
                "ahead_by": ahead_by,
            }
        except (ValueError, KeyError, TypeError):
            pass

    # Fallback when local_head is unpushed: fetch default branch tip SHA directly
    remote_sha = ""
    try:
        tip_p = subprocess.run(
            ["gh", "api", f"repos/{repo_slug}/commits/{default_branch}", "--jq", ".sha"],
            cwd=repo_dir, capture_output=True, text=True, timeout=15,
        )
        if tip_p.returncode == 0:
            remote_sha = tip_p.stdout.strip()
    except Exception as exc:
        cmp_err = cmp_err or str(exc)[:120]

    behind_by: int | None = None
    if remote_sha:
        if remote_sha.startswith(local_head):
            behind_by = 0
        else:
            try:
                cnt_p = subprocess.run(
                    ["git", "rev-list", "--count", f"HEAD..{remote_sha}"],
                    cwd=repo_dir, capture_output=True, text=True, timeout=5,
                )
                if cnt_p.returncode == 0 and cnt_p.stdout.strip().isdigit():
                    behind_by = int(cnt_p.stdout.strip())
            except Exception:
                behind_by = None

    # Only mark stale when behind_by is confirmed > 0 (never mark unpushed local commits with behind_by==0 as stale)
    if behind_by is not None and behind_by > 0:
        is_stale, status = True, "behind_or_diverged"
    elif behind_by == 0:
        is_stale, status = False, ("identical" if remote_sha.startswith(local_head) else "ahead_local")
    else:
        is_stale, status = False, "unknown"
    return {
        "checked": behind_by is not None,
        "is_stale": is_stale,
        "status": status,
        "local_branch": local_branch,
        "local_head": local_head[:12],
        "remote_default_branch": default_branch,
        "remote_default_sha": remote_sha[:12],
        "behind_by": behind_by,
        "ahead_by": None,
        **({"note": cmp_err} if cmp_err else {}),
    }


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

    fields = "number,title,state,url,body,files,changedFiles,headRefName,updatedAt,mergedAt"
    results: dict[str, list[dict]] = {"open": [], "merged": []}
    ok_map: dict[str, bool] = {"open": False, "merged": False}
    errors: list[str] = []

    for state, lim in (("open", open_limit), ("merged", merged_limit)):
        cmd = ["gh", "pr", "list", "--state", state, "--limit", str(lim), "--json", fields]
        if state == "merged":
            cmd.extend(["--search", "sort:updated-desc"])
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
            changed_files_total = item.get("changedFiles")
            parsed.append({
                "number": item.get("number"),
                "title": str(item.get("title") or "")[:140],
                "state": str(item.get("state") or state.upper()),
                "head_ref": str(item.get("headRefName") or ""),
                "updated_at": str(item.get("updatedAt") or ""),
                "merged_at": str(item.get("mergedAt") or ""),
                "url": str(item.get("url") or ""),
                "body": _clean_pr_body(item.get("body")),
                **_summarize_files(
                    file_paths, MAX_PR_FILES_DISPLAY,
                    total_changed=int(changed_files_total) if isinstance(changed_files_total, int) else None,
                ),
            })
        if state == "merged":
            parsed.sort(key=lambda r: r.get("merged_at") or r.get("updated_at") or "", reverse=True)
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
    repo_sync: dict | None = None,
    max_items: int = 5,
) -> tuple[str, str]:
    if len(snapshot_text) > MAX_SNAPSHOT_BYTES:
        # Caller passed pre-serialized oversized text; re-compact structurally instead of slicing JSON
        try:
            snapshot_text = compact_snapshot_for_prompt(json.loads(snapshot_text))
        except Exception:
            pass
    labels_rule = (
        "Every entry in the CI Protection & Contract Map MUST cite concrete evidence "
        "(PR #N, `file:line`, workflow/job name, or commit SHA) and carry EXACTLY ONE of these 3 labels: "
        "`有测试证据` / `没找到测试` / `需要人确认`. "
        if lang == "zh"
        else "Every entry in the CI Protection & Contract Map MUST cite concrete evidence "
        "(PR #N, `file:line`, workflow/job name, or commit SHA) and carry EXACTLY ONE of these 3 labels: "
        "`TEST_EVIDENCE` / `NO_TEST_FOUND` / `NEEDS_HUMAN_CONFIRMATION`. "
    )
    stale_rule = ""
    if repo_sync and repo_sync.get("is_stale"):
        behind = repo_sync.get("behind_by")
        br = repo_sync.get("remote_default_branch") or "default branch"
        stale_rule = (
            f"CRITICAL STALE-CHECKOUT RULE: Local HEAD ({repo_sync.get('local_head')}) differs from remote `{br}` "
            f"({repo_sync.get('remote_default_sha')}, behind_by={behind}). "
            "On the VERY FIRST LINE of the report, write a bold warning stating how many commits behind local HEAD is, "
            "and DO NOT claim any merged PR is 'not implemented', 'reverted', or 'conflicting' with local files.\n"
        )
    system = (
        "You are a strict, read-only CI & test-trustworthiness auditor following siever-ci.\n"
        + stale_rule
        + "Never fabricate numbers or do sloppy mental arithmetic: cite pre-computed `sampled_total_job_sec` and `sampled_job_sec_by_workflow` directly.\n"
        "Never claim 100% coverage when sampling is partial/truncated, never call workflow reruns proven flaky tests, "
        "and never recommend auto-deleting unit tests.\n"
        "If PR data is unavailable or partial, explicitly report it ('PR 数据未获取' / 'PR data unavailable') and NEVER guess PRs.\n"
        "Strict evidence discipline: if you do not have concrete evidence from the supplied JSON/workflows/snippets/PRs, DO NOT write the claim. "
        "Touching a test file (`touches_test: true`) does NOT prove a behavior is locked.\n"
        "If a test snippet has `referenced_by_ci: false`, NEVER claim it flakes under CI load—report it under unreferenced test files instead.\n"
        + labels_rule
        + "\nIn headless API mode you have NOT reverted fixes, executed tests, or injected faults: "
        "NEVER rank unverified `fix:` commits as 'recommend adding tests' or assign priority—label any unexecuted check strictly as `待查` / `UNVERIFIED`.\n"
        "KEEP THE REPORT SHORT AND ACTIONABLE: include AT MOST "
        f"{max_items} actionable items total that a maintainer would actually act on "
        "(collapse repetitive same-class low-severity findings such as unpinned action tags into a single grouped item).\n"
        f"Write the final report in {'concise Chinese' if lang == 'zh' else 'concise English'} Markdown."
    )
    user_parts = [
        "## Skill Specification (`SKILL.md`)\n" + skill_text.strip(),
        "## Objective Snapshot JSON (`siever-ci-snapshot-v3`)\n```json\n" + snapshot_text.strip() + "\n```",
    ]
    if repo_sync is not None:
        user_parts.append("## Repository Sync State (Local HEAD vs Remote Default Branch)\n```json\n" + json.dumps(repo_sync, indent=2, ensure_ascii=False) + "\n```")
    if workflows:
        wf_blocks = [f"### `{name}`\n```yaml\n{body.strip()}\n```" for name, body in workflows.items()]
        user_parts.append("## Repository Workflows\n" + "\n\n".join(wf_blocks))
    if test_snippets:
        snip_blocks = [
            f"### `{s['file']}:{s['line']}` ({s['kind']}, referenced_by_ci={s.get('referenced_by_ci')}, lines {s['start_line']}-{s['end_line']})\n```\n{s['code']}\n```"
            for s in test_snippets
        ]
        user_parts.append("## Prioritized Test Smell Snippets (Bounded Context)\n" + "\n\n".join(snip_blocks))
    if recent_prs is not None:
        user_parts.append("## Recent Pull Requests (Open & Merged, merged sorted by updatedAt desc)\n```json\n" + json.dumps(recent_prs, indent=2, ensure_ascii=False) + "\n```")
    if git_hotspots and git_hotspots.get("available"):
        user_parts.append("## Recent Git Churn & `fix:` Commits\n```json\n" + json.dumps(git_hotspots, indent=2, ensure_ascii=False) + "\n```")
    user_parts.append(
        f"## Task\nProduce a concise, maintainer-actionable periodic CI audit digest (HARD CAP: **at most {max_items} actionable items total** across the whole report—drop low-value filler and collapse repetitive same-class low-severity findings into 1 grouped item):\n"
        "0. If `repo_sync.is_stale` is true, start line 1 with `⚠️ 本地代码落后远端 ...` (or English equivalent) and make zero 'not implemented / conflicting' claims against merged PRs.\n"
        "1. **CI Snapshot & Attribution (Brief)**: sampling status, `sampled_total_job_sec`, exact pre-computed `sampled_job_sec_by_workflow` (do NOT mis-sum in your head), reconciliation gaps, and `other/mixed` share.\n"
        "2. **What CI Guards vs. Blind Spots**:\n"
        "   - Explicitly list candidate test files/directories in `test_inventory.unreferenced_by_ci_groups` (describe strictly as '静态未发现 CI 引用' / 'no static CI reference found', NOT absolute 'NO CI job runs') with exact paths & counts.\n"
        "   - Cite evidence (`PR #N`, `file:line`, job name) and one of the 3 labels (`有测试证据` / `没找到测试` / `需要人确认` for zh; `TEST_EVIDENCE` / `NO_TEST_FOUND` / `NEEDS_HUMAN_CONFIRMATION` for en) for key open/merged PRs and env-gated suites.\n"
        f"3. **Actionable Findings (MAX {max_items} ITEMS TOTAL — ONLY items worth acting on)**:\n"
        f"   - Combine workflow fixes (PR 1, incl. zizmor/actionlint) and concrete CI-executed test issues (e.g. hardcoded sleeps, unguarded skips) into ONE prioritized list of **at most {max_items} items**.\n"
        "   - Do NOT recommend already-implemented changes. Do NOT assign priority or '建议补测试' to unverified `fix:` commits (if noted at all, place in a separate 1–2 line `待查 / UNVERIFIED` note stating fix-revert was not run)."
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
            saw_done = False
            finish_reason = None
            for raw_line in resp:
                line = raw_line.decode("utf-8", errors="replace").strip()
                if not line.startswith("data:"):
                    continue
                body = line[5:].strip()
                if not body:
                    continue
                if body == "[DONE]":
                    saw_done = True
                    continue
                try:
                    ev = json.loads(body)
                except json.JSONDecodeError:
                    continue
                for ch in ev.get("choices") or []:
                    if ch.get("finish_reason"):
                        finish_reason = ch.get("finish_reason")
                    delta = ch.get("delta") or {}
                    piece = delta.get("content")
                    if isinstance(piece, str) and piece:
                        chunks.append(piece)
            if finish_reason == "length":
                raise RuntimeError("OpenAI-compatible SSE response truncated (finish_reason=length)")
            if not saw_done and finish_reason not in ("stop", "end_turn"):
                raise RuntimeError(f"OpenAI-compatible SSE stream ended prematurely (EOF before [DONE], finish_reason={finish_reason})")
            content = "".join(chunks).strip()
            if not content:
                raise RuntimeError("OpenAI-compatible SSE stream returned empty content")
            return content

        raw_body = resp.read().decode("utf-8")
        # Some gateways stream SSE without setting text/event-stream header
        if raw_body.lstrip().startswith("data:"):
            chunks = []
            saw_done = False
            finish_reason = None
            for line in raw_body.splitlines():
                line = line.strip()
                if not line.startswith("data:"):
                    continue
                body = line[5:].strip()
                if not body:
                    continue
                if body == "[DONE]":
                    saw_done = True
                    continue
                try:
                    ev = json.loads(body)
                except json.JSONDecodeError:
                    continue
                for ch in ev.get("choices") or []:
                    if ch.get("finish_reason"):
                        finish_reason = ch.get("finish_reason")
                    piece = (ch.get("delta") or {}).get("content")
                    if isinstance(piece, str) and piece:
                        chunks.append(piece)
            if finish_reason == "length":
                raise RuntimeError("OpenAI-compatible stream truncated (finish_reason=length)")
            if not saw_done and finish_reason not in ("stop", "end_turn"):
                raise RuntimeError(f"OpenAI-compatible stream ended prematurely (EOF before [DONE], finish_reason={finish_reason})")
            content = "".join(chunks).strip()
            if not content:
                raise RuntimeError("OpenAI-compatible stream returned empty content")
            return content

        data = json.loads(raw_body)
    choices = data.get("choices") or []
    if not choices or not isinstance(choices[0], dict):
        raise RuntimeError(f"Unexpected OpenAI-compatible response shape: {list(data.keys())}")
    if choices[0].get("finish_reason") == "length":
        raise RuntimeError("OpenAI-compatible response truncated (finish_reason=length)")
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
    if data.get("stop_reason") == "max_tokens":
        raise RuntimeError("Anthropic API response truncated (stop_reason=max_tokens)")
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
    ap.add_argument("--max-items", type=int, default=5, help="Max actionable findings in the digest (default 5 for weekly triage; e.g. 12-15 for initial deep repo sweeps)")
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
    repo_sync = check_repo_sync(repo_path, repo_slug=repo_slug, offline=args.offline)
    max_items = max(1, min(30, int(args.max_items)))
    system, user = build_prompt(skill_text, compact_text, workflows, args.lang, test_snippets, git_hotspots, recent_prs, repo_sync, max_items=max_items)

    if args.dry_run:
        print(json.dumps({
            "dry_run": True,
            "workflows_included": sorted(workflows.keys()),
            "test_snippets_included": [f"{s['file']}:{s['line']} ({s['kind']}, in_ci={s.get('referenced_by_ci')})" for s in test_snippets],
            "git_hotspots_available": bool(git_hotspots and git_hotspots.get("available")),
            "repo_sync": repo_sync,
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
