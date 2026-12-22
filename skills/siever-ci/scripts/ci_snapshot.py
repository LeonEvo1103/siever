#!/usr/bin/env python3
"""Read-only 30-day GitHub Actions & E2E CI snapshot for siever-ci."""
from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
from pathlib import Path

E2E_RE = re.compile(r"(e2e|playwright|cypress|surfaceloom|browser|desktop|fixture|integration|smoke|kind|recovery|selenium|puppeteer)", re.I)
SKIP_RE = re.compile(r"\b(t\.Skip|test\.skip|it\.skip|describe\.skip|pytest\.mark\.skip|pytest\.skip|xit\(|xdescribe\()")
SLEEP_RE = re.compile(r"(waitForTimeout\s*\(|time\.Sleep\s*\(|time\.sleep\s*\(|setTimeout\s*\([^,]+,\s*\d{3,})")
EMPTY_CATCH_RE = re.compile(r"catch\s*(?:\([^)]*\))?\s*\{\s*\}")
GO_SWALLOW_RE = re.compile(r"^\s*_\s*=\s*(json\.(?:Unmarshal|NewDecoder)|yaml\.Unmarshal|strconv\.|os\.(?:WriteFile|Mkdir|Remove)|exec\.Command|db\.|tx\.)")
TEST_FILE_RE = re.compile(r"(_test\.go$|\.(test|spec)\.(ts|tsx|js|jsx|mjs)$|(^|/)test_[^/]+\.py$|_test\.py$)")
SKIP_DIRS = {".git", "node_modules", "vendor", "dist", "build", ".next", "coverage", "__pycache__", ".venv"}


def run_cmd(cmd: list[str], cwd: Path, timeout: int = 30) -> tuple[int, str, str]:
    try:
        p = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=timeout)
        return p.returncode, p.stdout, p.stderr
    except Exception as exc:
        return -1, "", str(exc)


def detect_repo_slug(repo_dir: Path) -> str | None:
    rc, out, _ = run_cmd(["git", "remote", "get-url", "origin"], repo_dir, timeout=5)
    if rc != 0:
        return None
    url = out.strip()
    m = re.search(r"github\.com[:/]([^/]+/[^/.]+?)(?:\.git)?$", url)
    return m.group(1) if m else None


def audit_workflows(repo_dir: Path) -> tuple[list[dict], dict[str, list[str]]]:
    wf_dir = repo_dir / ".github/workflows"
    if not wf_dir.is_dir():
        return [], {}
    workflows = []
    cmd_sources: dict[str, list[str]] = defaultdict(list)
    for wf in sorted(list(wf_dir.glob("*.yml")) + list(wf_dir.glob("*.yaml"))):
        text = wf.read_text(errors="replace")
        rel = str(wf.relative_to(repo_dir))
        has_pr = bool(re.search(r"^\s*pull_request(_target)?\s*:", text, re.M))
        has_push = bool(re.search(r"^\s*push\s*:", text, re.M))
        has_concurrency = bool(re.search(r"^\s*concurrency\s*:", text, re.M))
        has_timeout = bool(re.search(r"^\s*timeout-minutes\s*:", text, re.M))
        has_paths = bool(re.search(r"^\s*paths(-ignore)?\s*:", text, re.M))
        cont_err = len(re.findall(r"continue-on-error\s*:\s*true", text, re.I))
        or_true = len(re.findall(r"(\|\|\s*true\b|;\s*true\s*$)", text, re.M))
        is_e2e = bool(E2E_RE.search(wf.name) or E2E_RE.search(text))

        smells = []
        if (has_pr or has_push) and not has_concurrency:
            smells.append("missing_concurrency")
        if not has_timeout:
            smells.append("missing_timeout_minutes")
        if (has_pr or has_push) and not has_paths:
            smells.append("missing_paths_filter")
        if cont_err:
            smells.append(f"continue_on_error_x{cont_err}")
        if or_true:
            smells.append(f"swallowed_exit_or_true_x{or_true}")

        for m in re.finditer(r"^\s*(?:-\s*)?run:\s*(.+)$", text, re.M):
            cmd = m.group(1).strip()
            if cmd and not cmd.startswith(("|", ">")) and len(cmd) >= 8:
                cmd_sources[cmd].append(rel)

        workflows.append({
            "file": rel, "is_e2e": is_e2e,
            "triggers": [t for t, ok in (("push", has_push), ("pull_request", has_pr)) if ok],
            "has_concurrency": has_concurrency, "has_timeout": has_timeout, "has_paths": has_paths,
            "smells": smells,
        })
    duplicates = {cmd: sorted(set(files)) for cmd, files in cmd_sources.items() if len(set(files)) > 1}
    return workflows, duplicates


def scan_test_smells(repo_dir: Path) -> dict:
    skips, sleeps, empty_catches, go_swallows = [], [], [], []
    scanned = 0
    for path in repo_dir.rglob("*"):
        if any(part in SKIP_DIRS for part in path.parts):
            continue
        if not path.is_file() or not TEST_FILE_RE.search(str(path)):
            continue
        scanned += 1
        rel = str(path.relative_to(repo_dir))
        is_e2e = bool(E2E_RE.search(rel))
        is_go_test = rel.endswith("_test.go")
        try:
            text = path.read_text(errors="replace")
        except Exception:
            continue
        for idx, line in enumerate(text.splitlines(), 1):
            if SKIP_RE.search(line):
                is_cond = bool(re.search(r"(\?.*skip|if\s*\(|env\.|process\.env)", line, re.I))
                skips.append({"file": rel, "line": idx, "is_e2e": is_e2e, "conditional": is_cond, "text": line.strip()[:120]})
            if SLEEP_RE.search(line):
                sleeps.append({"file": rel, "line": idx, "is_e2e": is_e2e, "text": line.strip()[:120]})
            if is_go_test and GO_SWALLOW_RE.search(line):
                go_swallows.append({"file": rel, "line": idx, "is_e2e": is_e2e, "text": line.strip()[:120]})
        for m in EMPTY_CATCH_RE.finditer(text):
            ln = text.count("\n", 0, m.start()) + 1
            empty_catches.append({"file": rel, "line": ln, "is_e2e": is_e2e})
    return {
        "test_files_scanned": scanned,
        "skipped_count": len(skips), "skipped_samples": skips[:25],
        "hardcoded_sleep_count": len(sleeps), "hardcoded_sleep_samples": sleeps[:25],
        "empty_catch_count": len(empty_catches), "empty_catch_samples": empty_catches[:25],
        "go_swallowed_err_count": len(go_swallows), "go_swallowed_err_samples": go_swallows[:25],
    }


def parse_iso(ts: str | None) -> datetime | None:
    if not ts:
        return None
    try:
        return datetime.fromisoformat(ts.replace("Z", "+00:00"))
    except Exception:
        return None


def fetch_actions_telemetry(repo_slug: str, days: int, max_runs: int, repo_dir: Path) -> dict:
    cutoff = datetime.now(timezone.utc) - timedelta(days=days)
    rc, out, err = run_cmd(
        ["gh", "api", f"repos/{repo_slug}/actions/runs?per_page={min(max_runs, 100)}"],
        repo_dir, timeout=30,
    )
    if rc != 0:
        return {"available": False, "error": err.strip()[:200]}
    runs = json.loads(out).get("workflow_runs", [])
    recent = []
    for r in runs:
        dt = parse_iso(r.get("created_at"))
        if dt and dt >= cutoff:
            recent.append(r)

    wf_stats = defaultdict(lambda: {
        "runs": 0, "push_runs": 0, "pr_runs": 0, "failed": 0, "cancelled": 0, "reruns": 0, "total_sec": 0.0, "is_e2e": False,
    })
    job_stats = defaultdict(lambda: {
        "runs": 0, "failed": 0, "total_sec": 0.0, "is_e2e": False, "workflow": "",
    })

    for r in recent:
        wname = r.get("name") or r.get("path") or "unknown"
        st = wf_stats[wname]
        st["runs"] += 1
        ev = r.get("event") or ""
        if ev == "push":
            st["push_runs"] += 1
        elif ev.startswith("pull_request"):
            st["pr_runs"] += 1
        st["is_e2e"] = st["is_e2e"] or bool(E2E_RE.search(wname) or E2E_RE.search(r.get("path") or ""))
        concl = r.get("conclusion") or ""
        if concl == "failure":
            st["failed"] += 1
        elif concl == "cancelled":
            st["cancelled"] += 1
        if int(r.get("run_attempt") or 1) > 1:
            st["reruns"] += 1
        t0, t1 = parse_iso(r.get("run_started_at") or r.get("created_at")), parse_iso(r.get("updated_at"))
        if t0 and t1 and t1 >= t0:
            st["total_sec"] += (t1 - t0).total_seconds()

    # Sample jobs from the most recent 25 runs for accurate per-job & E2E minutes breakdown
    sampled_runs = recent[:25]
    for r in sampled_runs:
        rc_j, out_j, _ = run_cmd(
            ["gh", "api", f"repos/{repo_slug}/actions/runs/{r['id']}/jobs?per_page=100"],
            repo_dir, timeout=20,
        )
        if rc_j != 0:
            continue
        wname = r.get("name") or "unknown"
        for j in json.loads(out_j).get("jobs", []):
            jname = f"{wname} :: {j.get('name', 'job')}"
            js = job_stats[jname]
            js["workflow"] = wname
            js["runs"] += 1
            js["is_e2e"] = js["is_e2e"] or bool(E2E_RE.search(jname))
            if j.get("conclusion") == "failure":
                js["failed"] += 1
            t0, t1 = parse_iso(j.get("started_at")), parse_iso(j.get("completed_at"))
            if t0 and t1 and t1 >= t0:
                js["total_sec"] += (t1 - t0).total_seconds()

    total_job_sec = sum(v["total_sec"] for v in job_stats.values())
    e2e_job_sec = sum(v["total_sec"] for v in job_stats.values() if v["is_e2e"])
    wf_list = sorted(
        [{"workflow": k, **{kk: (round(vv / 60, 2) if kk == "total_sec" else vv) for kk, vv in v.items()}}
         for k, v in wf_stats.items()],
        key=lambda x: x["total_sec"], reverse=True,
    )
    for w in wf_list:
        w["total_min"] = w.pop("total_sec")
    job_list = sorted(
        [{"job": k, "runs": v["runs"], "failed": v["failed"], "is_e2e": v["is_e2e"],
          "total_min": round(v["total_sec"] / 60, 2),
          "avg_sec": round(v["total_sec"] / max(1, v["runs"]), 1)}
         for k, v in job_stats.items()],
        key=lambda x: x["total_min"], reverse=True,
    )
    return {
        "available": True, "repo": repo_slug, "window_days": days,
        "runs_in_window": len(recent), "runs_sampled_for_jobs": len(sampled_runs),
        "sampled_total_job_min": round(total_job_sec / 60, 2),
        "sampled_e2e_job_min": round(e2e_job_sec / 60, 2),
        "sampled_e2e_share_pct": round((e2e_job_sec / total_job_sec) * 100, 1) if total_job_sec > 0 else 0.0,
        "workflows": wf_list,
        "top_jobs": job_list[:15],
    }


def main() -> None:
    ap = argparse.ArgumentParser(description="Read-only GitHub Actions & E2E CI snapshot.")
    ap.add_argument("--repo-dir", default=".", help="Path to local git repository")
    ap.add_argument("--repo", default="", help="GitHub owner/name override")
    ap.add_argument("--days", type=int, default=30, help="Lookback window in days")
    ap.add_argument("--max-runs", type=int, default=100, help="Max workflow runs to fetch")
    ap.add_argument("--offline", action="store_true", help="Skip gh api calls")
    args = ap.parse_args()

    repo_dir = Path(args.repo_dir).resolve()
    workflows, dup_cmds = audit_workflows(repo_dir)
    test_smells = scan_test_smells(repo_dir)
    slug = args.repo or detect_repo_slug(repo_dir)
    telemetry = {"available": False, "reason": "offline_or_no_remote"}
    if not args.offline and slug:
        telemetry = fetch_actions_telemetry(slug, args.days, args.max_runs, repo_dir)

    report = {
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "repo_dir": str(repo_dir),
        "repo_slug": slug,
        "workflows": workflows,
        "duplicate_run_commands": dup_cmds,
        "test_smells": test_smells,
        "actions_telemetry": telemetry,
    }
    print(json.dumps(report, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
