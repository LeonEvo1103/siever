#!/usr/bin/env python3
"""Read-only GitHub Actions & test smell snapshot for siever-ci (Option B+).

Design rules:
- Objective telemetry only: NEVER guess E2E/unit/integration via brittle regexes.
- Never report fake 0.0 totals when job API calls fail; surface explicit failure counts & coverage.
- Capture both job-level totals and step-level durations from the same /jobs response (0 extra API calls).
- Optional actionlint integration when installed locally.
"""
from __future__ import annotations

import argparse
import json
import re
import shutil
import subprocess
from collections import defaultdict
from datetime import datetime, timedelta, timezone
from pathlib import Path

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
    m = re.search(r"github\.com[:/]([^/]+/[^/.]+?)(?:\.git)?$", out.strip())
    return m.group(1) if m else None


def run_actionlint(repo_dir: Path) -> dict:
    binary = shutil.which("actionlint")
    if not binary:
        return {"available": False, "note": "actionlint not installed; skipped"}
    rc, out, err = run_cmd([binary, "-format", "{{json .}}"], repo_dir, timeout=30)
    try:
        findings = json.loads(out) if out.strip() else []
    except Exception:
        findings = []
    return {
        "available": True, "exit_code": rc,
        "finding_count": len(findings), "findings": findings[:50],
        "stderr": err.strip()[:300] if err.strip() else "",
    }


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

        run_cmds = []
        for m in re.finditer(r"^\s*(?:-\s*)?run:\s*(.+)$", text, re.M):
            cmd = m.group(1).strip()
            if cmd and not cmd.startswith(("|", ">")) and len(cmd) >= 8:
                run_cmds.append(cmd[:140])
                cmd_sources[cmd].append(rel)

        workflows.append({
            "file": rel,
            "triggers": [t for t, ok in (("push", has_push), ("pull_request", has_pr)) if ok],
            "has_concurrency": has_concurrency, "has_timeout": has_timeout, "has_paths": has_paths,
            "smells": smells, "inline_run_commands": run_cmds[:20],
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
        is_go_test = rel.endswith("_test.go")
        try:
            text = path.read_text(errors="replace")
        except Exception:
            continue
        for idx, line in enumerate(text.splitlines(), 1):
            if SKIP_RE.search(line):
                is_cond = bool(re.search(r"(\?.*skip|if\s*\(|env\.|process\.env)", line, re.I))
                skips.append({"file": rel, "line": idx, "conditional": is_cond, "text": line.strip()[:120]})
            if SLEEP_RE.search(line):
                sleeps.append({"file": rel, "line": idx, "text": line.strip()[:120]})
            if is_go_test and GO_SWALLOW_RE.search(line):
                go_swallows.append({"file": rel, "line": idx, "text": line.strip()[:120]})
        for m in EMPTY_CATCH_RE.finditer(text):
            empty_catches.append({"file": rel, "line": text.count("\n", 0, m.start()) + 1})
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


def fetch_actions_telemetry(repo_slug: str, days: int, max_runs: int, max_job_samples: int, repo_dir: Path) -> dict:
    cutoff = datetime.now(timezone.utc) - timedelta(days=days)
    per_page = min(max_runs, 100)
    rc, out, err = run_cmd(
        ["gh", "api", f"repos/{repo_slug}/actions/runs?per_page={per_page}"],
        repo_dir, timeout=30,
    )
    if rc != 0:
        return {"available": False, "error": err.strip()[:250]}
    raw_runs = json.loads(out).get("workflow_runs", [])
    recent = [r for r in raw_runs if (dt := parse_iso(r.get("created_at"))) and dt >= cutoff]
    truncated = len(raw_runs) >= per_page and len(recent) == len(raw_runs)

    wf_stats = defaultdict(lambda: {
        "runs": 0, "push_runs": 0, "pr_runs": 0,
        "failed": 0, "cancelled": 0, "runs_with_rerun": 0, "total_sec": 0.0,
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
        concl = r.get("conclusion") or ""
        if concl == "failure":
            st["failed"] += 1
        elif concl == "cancelled":
            st["cancelled"] += 1
        if int(r.get("run_attempt") or 1) > 1:
            st["runs_with_rerun"] += 1
        t0, t1 = parse_iso(r.get("run_started_at") or r.get("created_at")), parse_iso(r.get("updated_at"))
        if t0 and t1 and t1 >= t0:
            st["total_sec"] += (t1 - t0).total_seconds()

    sampled_runs = recent[:max_job_samples]
    job_fetch_ok = 0
    job_fetch_failed = 0
    job_fetch_errors: list[str] = []
    job_stats = defaultdict(lambda: {
        "workflow": "", "runs": 0, "failed": 0, "reruns": 0,
        "total_sec": 0.0, "step_sum_sec": 0.0, "overhead_sec": 0.0,
        "steps": defaultdict(lambda: {"runs": 0, "failed": 0, "total_sec": 0.0}),
    })

    for r in sampled_runs:
        rc_j, out_j, err_j = run_cmd(
            ["gh", "api", f"repos/{repo_slug}/actions/runs/{r['id']}/jobs?per_page=100"],
            repo_dir, timeout=20,
        )
        if rc_j != 0:
            job_fetch_failed += 1
            if len(job_fetch_errors) < 5:
                job_fetch_errors.append(f"run {r.get('id')}: {err_j.strip()[:120]}")
            continue
        job_fetch_ok += 1
        wname = r.get("name") or r.get("path") or "unknown"
        for j in json.loads(out_j).get("jobs", []):
            jname = f"{wname} :: {j.get('name', 'job')}"
            js = job_stats[jname]
            js["workflow"] = wname
            js["runs"] += 1
            if j.get("conclusion") == "failure":
                js["failed"] += 1
            if int(j.get("run_attempt") or 1) > 1:
                js["reruns"] += 1
            jt0, jt1 = parse_iso(j.get("started_at")), parse_iso(j.get("completed_at"))
            jsec = (jt1 - jt0).total_seconds() if (jt0 and jt1 and jt1 >= jt0) else 0.0
            js["total_sec"] += jsec
            ssum = 0.0
            for s in j.get("steps") or []:
                sname = s.get("name") or "unnamed_step"
                st0, st1 = parse_iso(s.get("started_at")), parse_iso(s.get("completed_at"))
                ssec = (st1 - st0).total_seconds() if (st0 and st1 and st1 >= st0) else 0.0
                ssum += ssec
                st_rec = js["steps"][sname]
                st_rec["runs"] += 1
                if s.get("conclusion") == "failure":
                    st_rec["failed"] += 1
                st_rec["total_sec"] += ssec
            js["step_sum_sec"] += ssum
            js["overhead_sec"] += max(0.0, jsec - ssum)

    jobs_available = (len(sampled_runs) == 0) or (job_fetch_ok > 0)
    total_job_sec = sum(v["total_sec"] for v in job_stats.values()) if jobs_available else None

    wf_list = sorted(
        [{
            "workflow": k, "runs": v["runs"], "push_runs": v["push_runs"], "pr_runs": v["pr_runs"],
            "failed": v["failed"], "cancelled": v["cancelled"], "runs_with_rerun": v["runs_with_rerun"],
            "total_min": round(v["total_sec"] / 60, 2),
        } for k, v in wf_stats.items()],
        key=lambda x: x["total_min"], reverse=True,
    )
    job_list = []
    if jobs_available:
        for k, v in sorted(job_stats.items(), key=lambda kv: kv[1]["total_sec"], reverse=True):
            steps_out = sorted(
                [{"step": sk, "runs": sv["runs"], "failed": sv["failed"],
                  "total_sec": round(sv["total_sec"], 1), "total_min": round(sv["total_sec"] / 60, 2)}
                 for sk, sv in v["steps"].items()],
                key=lambda x: x["total_sec"], reverse=True,
            )
            job_list.append({
                "job": k, "runs": v["runs"], "failed": v["failed"], "reruns": v["reruns"],
                "total_sec": round(v["total_sec"], 1), "total_min": round(v["total_sec"] / 60, 2),
                "avg_sec": round(v["total_sec"] / max(1, v["runs"]), 1),
                "step_sum_sec": round(v["step_sum_sec"], 1),
                "overhead_sec": round(v["overhead_sec"], 1),
                "steps": steps_out,
            })

    return {
        "available": True, "repo": repo_slug, "window_days": days,
        "runs_in_window": len(recent), "runs_truncated": truncated,
        "job_sampling": {
            "requested": len(sampled_runs), "fetched_ok": job_fetch_ok, "fetched_failed": job_fetch_failed,
            "coverage_pct": round((job_fetch_ok / len(recent)) * 100, 1) if recent else 100.0,
            "jobs_available": jobs_available, "errors": job_fetch_errors,
        },
        "sampled_total_job_sec": round(total_job_sec, 1) if total_job_sec is not None else None,
        "sampled_total_job_min": round(total_job_sec / 60, 2) if total_job_sec is not None else None,
        "workflows": wf_list,
        "jobs": job_list,
    }


def main() -> None:
    ap = argparse.ArgumentParser(description="Read-only GitHub Actions & test smell snapshot (Option B+).")
    ap.add_argument("--repo-dir", default=".", help="Path to local git repository")
    ap.add_argument("--repo", default="", help="GitHub owner/name override")
    ap.add_argument("--days", type=int, default=30, help="Lookback window in days")
    ap.add_argument("--max-runs", type=int, default=100, help="Max workflow runs to fetch (<=100 per call)")
    ap.add_argument("--max-job-samples", type=int, default=25, help="Recent runs to expand into job+step timings")
    ap.add_argument("--offline", action="store_true", help="Skip gh api calls")
    ap.add_argument("--out", default="", help="Optional path to save JSON snapshot")
    args = ap.parse_args()

    repo_dir = Path(args.repo_dir).resolve()
    workflows, dup_cmds = audit_workflows(repo_dir)
    test_smells = scan_test_smells(repo_dir)
    actionlint_res = run_actionlint(repo_dir)
    slug = args.repo or detect_repo_slug(repo_dir)
    telemetry = {"available": False, "reason": "offline_or_no_remote"}
    if not args.offline and slug:
        telemetry = fetch_actions_telemetry(slug, args.days, args.max_runs, args.max_job_samples, repo_dir)

    report = {
        "schema_version": "siever-ci-snapshot-v2",
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "repo_dir": str(repo_dir),
        "repo_slug": slug,
        "actionlint": actionlint_res,
        "workflows": workflows,
        "duplicate_run_commands": dup_cmds,
        "test_smells": test_smells,
        "actions_telemetry": telemetry,
    }
    payload = json.dumps(report, indent=2, ensure_ascii=False)
    if args.out:
        out_path = Path(args.out)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(payload + "\n")
    else:
        print(payload)


if __name__ == "__main__":
    main()
