#!/usr/bin/env python3
"""Read-only GitHub Actions & test smell snapshot for siever-ci (Option B+).

Design rules:
- Objective telemetry only: NEVER guess E2E/unit/integration via brittle regexes.
- Never report fake 0.0 totals when job API calls fail; surface explicit failure counts & coverage.
- Capture both job-level totals and step-level durations from the same /jobs pages.
- Optional actionlint integration when installed locally.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
from collections import defaultdict
from datetime import datetime, timedelta, timezone
from pathlib import Path

SKIP_RE = re.compile(r"\b(t\.Skip|test\.skip|it\.skip|describe\.skip|pytest\.mark\.skip|pytest\.skip|xit\(|xdescribe\()")
COND_SKIP_RE = re.compile(r"(\?.*skip|\?\s*[\w$.]+\s*:|if\s*\(|env\.|process\.env|os\.Getenv|os\.environ|skipIf)", re.I)
SLEEP_RE = re.compile(r"(waitForTimeout\s*\(|time\.Sleep\s*\(|time\.sleep\s*\(|setTimeout\s*\([^,]+,\s*\d{3,})")
EMPTY_CATCH_RE = re.compile(r"catch\s*(?:\([^)]*\))?\s*\{\s*\}")
GO_SWALLOW_RE = re.compile(r"^\s*_\s*=\s*(json\.(?:Unmarshal|NewDecoder)|yaml\.Unmarshal|strconv\.|os\.(?:WriteFile|Mkdir|Remove)|exec\.Command|db\.|tx\.)")
TEST_FILE_RE = re.compile(r"(_test\.go$|\.(test|spec)\.(ts|tsx|js|jsx|mjs|cjs)$|(^|/)test_[^/]+\.py$|_test\.py$|_spec\.rb$|Test\.java$|Tests\.cs$|Tests\.swift$)")
TEST_CODE_EXT_RE = re.compile(r"\.(go|ts|tsx|js|jsx|mjs|cjs|py|rb|java|cs|swift|rs)$", re.I)
MONOREPO_PKG_TEST_RE = re.compile(r"(^|/)(packages|pkgs|libs|crates|modules)/test/", re.I)
SKIP_DIRS = {".git", "node_modules", "vendor", "dist", "build", ".build", ".next", "coverage", "__pycache__", ".venv", "target", "bin", "obj"}


def is_test_file(rel: str) -> bool:
    norm = rel.replace("\\", "/")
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
    m = re.search(r"github\.com[:/]([^/\s]+/[^/\s]+?)(?:\.git)?/?$", out.strip())
    return m.group(1) if m else None


def run_actionlint(repo_dir: Path) -> dict:
    binary = shutil.which("actionlint")
    if not binary:
        return {"available": False, "parse_ok": None, "finding_count": None,
                "note": "actionlint not installed; skipped"}
    rc, out, err = run_cmd([binary, "-format", "{{json .}}"], repo_dir, timeout=30)
    try:
        findings = json.loads(out)
    except ValueError:
        findings = None
    valid = isinstance(findings, list)
    return {
        "available": True, "exit_code": rc,
        "parse_ok": valid, "finding_count": len(findings) if valid else None,
        "findings": findings[:50] if valid else None,
        "stderr": err.strip()[:300] if err.strip() else "",
    }


ZIZMOR_SEVERITY_ORDER = {"High": 0, "Medium": 1, "Low": 2, "Informational": 3}


def run_zizmor(repo_dir: Path, max_findings: int = 20) -> dict:
    binary = shutil.which("zizmor")
    if not binary:
        return {"available": False, "parse_ok": None, "finding_count": None,
                "note": "zizmor not installed; skipped"}
    rc, out, err = run_cmd([binary, "--offline", "--format=json-v1", "--no-progress", "."], repo_dir, timeout=30)
    try:
        raw = json.loads(out) if out.strip() else None
    except ValueError:
        raw = None
    # zizmor exits 0 (clean) or 11-14 (findings by max severity); 1-3 or -1 indicate execution error.
    valid = isinstance(raw, list) and rc in (0, 11, 12, 13, 14)
    if not valid:
        return {
            "available": True, "exit_code": rc, "parse_ok": False,
            "finding_count": None, "severity_counts": None, "truncated_count": None,
            "findings": None, "stderr": err.strip()[:300] if err.strip() else "",
        }
    active = [f for f in raw if isinstance(f, dict) and not f.get("ignored")]
    sev_counts: dict[str, int] = {}
    parsed = []
    for f in active:
        det = f.get("determinations") if isinstance(f.get("determinations"), dict) else {}
        sev = str(det.get("severity") or "Unknown")
        conf = str(det.get("confidence") or "Unknown")
        sev_counts[sev] = sev_counts.get(sev, 0) + 1
        locs = f.get("locations") if isinstance(f.get("locations"), list) else []
        primary = next((l for l in locs if isinstance(l, dict) and (l.get("symbolic") or {}).get("kind") == "Primary"), locs[0] if locs else {})
        sym = primary.get("symbolic") if isinstance(primary, dict) and isinstance(primary.get("symbolic"), dict) else {}
        key_local = (sym.get("key") or {}).get("Local") if isinstance(sym.get("key"), dict) else {}
        rel_file = str((key_local or {}).get("verbatim_path") or "")
        if rel_file.startswith("./"):
            rel_file = rel_file[2:]
        conc = primary.get("concrete") if isinstance(primary, dict) and isinstance(primary.get("concrete"), dict) else {}
        sp = (conc.get("location") or {}).get("start_point") if isinstance(conc.get("location"), dict) else {}
        row = sp.get("row") if isinstance(sp, dict) else None
        line_no = int(row) + 1 if isinstance(row, int) and row >= 0 else None
        parsed.append({
            "ident": str(f.get("ident") or ""),
            "severity": sev, "confidence": conf,
            "file": rel_file, "line": line_no,
            "desc": str(f.get("desc") or "")[:140],
            "annotation": str(sym.get("annotation") or "")[:140],
        })
    parsed.sort(key=lambda x: (ZIZMOR_SEVERITY_ORDER.get(x["severity"], 9), x["file"], x["line"] or 0, x["ident"]))
    kept = parsed[:max_findings]
    return {
        "available": True, "exit_code": rc, "parse_ok": True,
        "finding_count": len(parsed),
        "severity_counts": sev_counts,
        "truncated_count": max(0, len(parsed) - len(kept)),
        "findings": kept,
        "stderr": err.strip()[:300] if err.strip() else "",
    }


def workflow_hints(text: str) -> tuple[list[str], dict[str, bool]]:
    """Read common block mappings and event lists, without claiming YAML validation."""
    events = set()
    timeouts = {}
    stack = []
    for line in text.splitlines():
        content = line.split("#", 1)[0].rstrip()
        if not content:
            continue
        indent = len(content) - len(content.lstrip())
        key, _, value = content.strip().partition(":")
        key = key.strip("'\"")
        while stack and stack[-1][0] >= indent:
            stack.pop()
        parents = [name for _, name in stack]
        if not parents and key == "on":
            events.update(s.strip(" '\"") for s in value.strip().strip("[]").split(","))
        elif parents == ["on"]:
            events.add(key.removeprefix("- ").strip("'\""))
        elif parents == ["jobs"]:
            timeouts[key] = False
        elif len(parents) == 2 and parents[0] == "jobs" and key == "timeout-minutes":
            timeouts[parents[1]] = bool(value.strip())
        stack.append((indent, key))
    return [e for e in ("push", "pull_request", "pull_request_target") if e in events], timeouts


def audit_workflows(repo_dir: Path) -> tuple[list[dict], dict[str, list[str]]]:
    wf_dir = repo_dir / ".github/workflows"
    if not wf_dir.is_dir():
        return [], {}
    workflows = []
    cmd_sources: dict[str, list[str]] = defaultdict(list)
    for wf in sorted(list(wf_dir.glob("*.yml")) + list(wf_dir.glob("*.yaml"))):
        rel = str(wf.relative_to(repo_dir))
        try:
            text = wf.read_text(errors="replace")
        except OSError as exc:
            workflows.append({"file": rel, "error": str(exc)})
            continue
        triggers, timeouts = workflow_hints(text)
        missing = [job for job, present in timeouts.items() if not present]
        has_concurrency = bool(re.search(r"^\s*concurrency\s*:", text, re.M))
        has_paths = bool(re.search(r"^\s*paths(-ignore)?\s*:", text, re.M))
        cont_err = len(re.findall(r"continue-on-error\s*:\s*true", text, re.I))
        or_true = len(re.findall(r"(\|\|\s*true\b|;\s*true\s*$)", text, re.M))

        smells = []
        if triggers and not has_concurrency:
            smells.append("missing_concurrency")
        if missing:
            smells.append("missing_timeout_minutes")
        if triggers and not has_paths:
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
            "triggers": triggers, "heuristic": True,
            "jobs_missing_timeout": missing, "has_timeout": bool(timeouts) and not missing,
            "has_concurrency": has_concurrency, "has_paths": has_paths,
            "smells": smells, "inline_run_commands": run_cmds[:20],
        })
    duplicates = {cmd: sorted(set(files)) for cmd, files in cmd_sources.items() if len(set(files)) > 1}
    return workflows, duplicates


def scan_test_smells(repo_dir: Path) -> dict:
    skips, sleeps, empty_catches, go_swallows = [], [], [], []
    scanned = read_errors = 0

    def count_error(_exc: OSError) -> None:
        nonlocal read_errors
        read_errors += 1

    for root, dirs, files in os.walk(repo_dir, onerror=count_error):
        dirs[:] = sorted(d for d in dirs if d not in SKIP_DIRS)
        for name in sorted(files):
            path = Path(root) / name
            rel = str(path.relative_to(repo_dir))
            if not is_test_file(rel):
                continue
            is_go_test = rel.endswith("_test.go")
            try:
                text = path.read_text(errors="replace")
            except OSError as exc:
                count_error(exc)
                continue
            scanned += 1
            lines = text.splitlines()
            for idx, line in enumerate(lines, 1):
                if SKIP_RE.search(line):
                    window = "\n".join(lines[max(0, idx - 4):idx])
                    is_cond = bool(COND_SKIP_RE.search(window))
                    skips.append({"file": rel, "line": idx, "conditional": is_cond, "text": line.strip()[:120]})
                if SLEEP_RE.search(line):
                    sleeps.append({"file": rel, "line": idx, "text": line.strip()[:120]})
                if is_go_test and GO_SWALLOW_RE.search(line):
                    go_swallows.append({"file": rel, "line": idx, "text": line.strip()[:120]})
            for m in EMPTY_CATCH_RE.finditer(text):
                empty_catches.append({"file": rel, "line": text.count("\n", 0, m.start()) + 1})
    return {
        "test_files_scanned": scanned, "read_error_count": read_errors,
        "skipped_count": len(skips), "skipped_samples": skips[:25],
        "hardcoded_sleep_count": len(sleeps), "hardcoded_sleep_samples": sleeps[:25],
        "empty_catch_count": len(empty_catches), "empty_catch_samples": empty_catches[:25],
        "go_swallowed_err_count": len(go_swallows), "go_swallowed_err_samples": go_swallows[:25],
    }


SCRIPT_REF_RE = re.compile(
    r"""(?:["'`\s(=]|^)(?:\./|\.\\|\$ROOT/|"\$ROOT/)?([A-Za-z0-9_.-]+(?:[/\\][A-Za-z0-9_.-]+)+\.(?:sh|mjs|js|cjs|ts|py|ps1|rb))"""
)
REL_IMPORT_RE = re.compile(r"""from\s+["'](\.[^"']+\.(?:mjs|js|cjs|ts))["']""")


def _strip_comments(text: str, suffix: str) -> str:
    out = []
    for line in text.splitlines():
        s = line.lstrip()
        if suffix in (".yml", ".yaml", ".sh", ".ps1", ".py", ".rb") and s.startswith("#"):
            continue
        if suffix in (".js", ".mjs", ".cjs", ".ts", ".swift") and s.startswith("//"):
            continue
        out.append(line)
    return "\n".join(out)


def _collect_ci_corpus(repo_dir: Path) -> tuple[list[str], str]:
    """Read workflows and transitively follow executed local scripts (skipping comments & test files)."""
    root = repo_dir.resolve()
    wf_dir = root / ".github/workflows"
    if not wf_dir.is_dir():
        return [], ""

    visited: set[str] = set()
    queue: list[tuple[Path, int]] = [
        (wf, 0) for wf in sorted(list(wf_dir.glob("*.yml")) + list(wf_dir.glob("*.yaml")))
    ]
    texts: list[str] = []
    traced: list[str] = []

    def enqueue(candidate: Path, depth: int) -> None:
        if depth > 3 or len(visited) >= 40:
            return
        try:
            resolved = candidate.resolve()
            rel = str(resolved.relative_to(root)).replace("\\", "/")
        except Exception:
            return
        if rel in visited or not resolved.is_file() or is_test_file(rel):
            return
        queue.append((resolved, depth))

    while queue and len(visited) < 40:
        cur, depth = queue.pop(0)
        try:
            rel = str(cur.resolve().relative_to(root)).replace("\\", "/")
            if rel in visited:
                continue
            visited.add(rel)
            raw = cur.read_text(errors="replace")[:64_000]
        except OSError:
            continue
        text = _strip_comments(raw, cur.suffix.lower())
        traced.append(rel)
        texts.append(text)
        for m in SCRIPT_REF_RE.finditer(text):
            ref = m.group(1).replace("\\", "/")
            enqueue(root / ref, depth + 1)
            enqueue(cur.parent / ref, depth + 1)
        for m in REL_IMPORT_RE.finditer(text):
            enqueue(cur.parent / m.group(1), depth + 1)

    combined = "\n".join(texts)
    # Include root manifest files when invoked by CI
    for trigger_re, filename in (
        (r"\bswift\s+test\b|\brun-swift-tests", "Package.swift"),
        (r"\bmake\b", "Makefile"),
        (r"\b(?:npm|pnpm|yarn)\s+(?:run\s+)?test\b", "package.json"),
    ):
        if re.search(trigger_re, combined) and (root / filename).is_file():
            try:
                texts.append((root / filename).read_text(errors="replace")[:64_000])
                traced.append(filename)
            except OSError:
                pass
    return sorted(traced), "\n".join(texts)


def scan_test_inventory(repo_dir: Path) -> dict:
    """Compare all repo test files against transitively traced CI workflows/scripts."""
    traced, corpus = _collect_ci_corpus(repo_dir)
    norm_corpus = corpus.replace("\\", "/")
    all_tests: list[str] = []
    for root, dirs, files in os.walk(repo_dir):
        dirs[:] = sorted(d for d in dirs if d not in SKIP_DIRS)
        for name in sorted(files):
            rel = str((Path(root) / name).relative_to(repo_dir)).replace("\\", "/")
            if is_test_file(rel):
                all_tests.append(rel)

    if not traced:
        return {
            "total_test_files": len(all_tests),
            "ci_workflows_found": False,
            "traced_ci_files": [],
            "unreferenced_by_ci_count": None,
            "unreferenced_by_ci_groups": [],
            "unreferenced_by_ci_files": [],
            "note": "No .github/workflows files found; cannot evaluate CI test reachability.",
        }

    # Detect repo-wide language runners
    go_all = bool(re.search(r"\bgo\s+test\b[^\n]*\./\.\.\.", norm_corpus))
    cargo_all = bool(re.search(r"\bcargo\s+test\b(?![^\n]*\s-p\s)", norm_corpus))
    # pytest with no path target (flags like -q, -v, --tb=short, -k expr are fine; explicit test paths are not repo-wide)
    pytest_all = False
    for m in re.finditer(r"(?:^|[;&|:]\s*)(?:python3?\s+-m\s+)?pytest\b([^\n;&|]*)", norm_corpus, re.M):
        tokens = m.group(1).split()
        has_path_arg = False
        skip_next = False
        for tok in tokens:
            if skip_next:
                skip_next = False
                continue
            if tok in ("-k", "-m", "-c", "-o", "-n", "--maxfail", "--junitxml", "--rootdir", "--ignore", "--deselect"):
                skip_next = True
                continue
            if tok.startswith("-"):
                continue
            has_path_arg = True
            break
        if not has_path_arg:
            pytest_all = True
            break

    swift_pkg_text = ""
    if "Package.swift" in traced:
        try:
            swift_pkg_text = (repo_dir / "Package.swift").read_text(errors="replace")
        except OSError:
            pass
    # Detect shell loop patterns like `packages/$package` or `packages/${pkg}`
    loop_roots = set(re.findall(r"([A-Za-z0-9_.-]+)/\$\{?[A-Za-z_][A-Za-z0-9_]*\}?", norm_corpus))
    generic_top_dirs = {"test", "tests", "__tests__", "spec", "specs"}

    def _dir_referenced_as_suite(prefix: str) -> bool:
        """True if `prefix` is referenced as a directory/project root, not solely as part of one unrelated file path."""
        for m in re.finditer(re.escape(prefix) + r"(?![A-Za-z0-9_.-])", norm_corpus):
            tail = norm_corpus[m.end():m.end() + 80]
            # If immediately followed by `/some_specific_test_file`, that mention only targets that file, not the whole dir
            if re.match(r"/[A-Za-z0-9_./-]+\.(?:py|js|mjs|cjs|ts|tsx|go|rb|java|cs|swift|rs)\b", tail):
                continue
            return True
        return False

    def is_referenced(rel: str) -> bool:
        parts = rel.split("/")
        grp = "/".join(parts[:2]) if len(parts) > 2 else parts[0]
        if rel.endswith("_test.go") and go_all:
            return True
        if rel.endswith(".rs") and cargo_all:
            return True
        if rel.endswith(".py") and pytest_all:
            return True
        if rel.endswith(".swift") and swift_pkg_text:
            if grp in swift_pkg_text or (len(parts) >= 2 and parts[1] in swift_pkg_text):
                return True
        if rel in norm_corpus:
            return True
        # Only match group prefix as a directory reference when it is not a bare generic top dir (`tests/a.py` != `tests/b.py`)
        if (len(parts) > 2 or grp.lower() not in generic_top_dirs) and _dir_referenced_as_suite(grp):
            return True
        if len(parts) >= 2 and parts[0] in loop_roots and re.search(rf"\b{re.escape(parts[1])}\b", norm_corpus):
            return True
        # Match path.join(..., "scripts", "tests") style consecutive quoted segments
        if len(parts) >= 2 and re.search(
            rf"""["']{re.escape(parts[0])}["']\s*,\s*["']{re.escape(parts[1])}["']""", norm_corpus
        ):
            return True
        return False

    unreferenced = [rel for rel in all_tests if not is_referenced(rel)]
    grouped: dict[str, list[str]] = defaultdict(list)
    for rel in unreferenced:
        parts = rel.split("/")
        grp = "/".join(parts[:2]) if len(parts) > 2 else parts[0]
        grouped[grp].append(rel)

    cap = 200
    return {
        "total_candidate_test_files": len(all_tests),
        "total_test_files": len(all_tests),
        "ci_workflows_found": True,
        "traced_ci_files": traced,
        "unreferenced_by_ci_count": len(unreferenced),
        "unreferenced_by_ci_groups": [
            {"dir": grp, "count": len(items), "files": items[:15]}
            for grp, items in sorted(grouped.items())
        ],
        "unreferenced_by_ci_files": unreferenced[:cap],
        "unreferenced_truncated_count": max(0, len(unreferenced) - cap),
        "note": "Static heuristic only: lists candidate test files with no static CI workflow/script reference found.",
    }


def parse_iso(ts: str | None) -> datetime | None:
    if not isinstance(ts, str):
        return None
    try:
        dt = datetime.fromisoformat(ts.replace("Z", "+00:00"))
        return dt if dt.tzinfo else None
    except ValueError:
        return None


def duration_us(start, end) -> int | None:
    a, b = parse_iso(start), parse_iso(end)
    if a and b and b >= a:
        return (b - a) // timedelta(microseconds=1)
    return None


def api_page(repo_dir: Path, url: str, key: str) -> tuple[list, int | None]:
    rc, out, err = run_cmd(["gh", "api", url], repo_dir)
    if rc:
        raise ValueError(err.strip()[:180] or f"gh exited {rc}")
    data = json.loads(out)
    rows = data.get(key) if isinstance(data, dict) else None
    if not isinstance(rows, list) or any(not isinstance(r, dict) for r in rows):
        raise ValueError(f"expected an array of objects in {key}")
    total = data.get("total_count")
    if total is not None and (type(total) is not int or total < len(rows)):
        raise ValueError(f"invalid total_count for {key}")
    return rows, total


def fetch_jobs(repo_dir: Path, url: str) -> tuple[list, str | None, bool]:
    """Keep usable pages on error. A full page without a count is inconclusive."""
    jobs, seen = [], set()
    page, expected = 1, None
    try:
        while True:
            suffix = f"&page={page}" if page > 1 else ""
            rows, total = api_page(repo_dir, url + "/jobs?per_page=100" + suffix, "jobs")
            if page > 1 and total is None:
                total = expected
            if page > 1 and total != expected:
                raise ValueError("jobs total_count changed during pagination")
            expected = total
            if total is not None and len(jobs) + len(rows) > total:
                raise ValueError("more jobs than total_count")
            for job in rows:
                jid, steps = job.get("id"), job.get("steps", [])
                if not job or any(k in job and not isinstance(job[k], str) for k in ("name", "status")):
                    raise ValueError("invalid job object")
                if jid is not None:
                    if type(jid) is not int or jid in seen:
                        raise ValueError("invalid or repeated job id")
                    seen.add(jid)
                if not isinstance(steps, list) or any(not isinstance(s, dict) for s in steps):
                    raise ValueError("invalid job steps")
                if any("number" in s and type(s["number"]) is not int for s in steps):
                    raise ValueError("invalid step number")
                jobs.append(job)
            if (total is None and len(rows) < 100) or len(jobs) == total:
                return jobs, None, False
            if total is None or len(rows) != 100:
                raise ValueError(f"incomplete jobs page ({len(jobs)} fetched, total_count={total})")
            page += 1
    except ValueError as exc:
        return jobs, str(exc), bool(jobs) or bool(expected)


def label(row: dict, field: str, fallback: str) -> str:
    value = row.get(field)
    return value if isinstance(value, str) and value else fallback


def rerun(row: dict) -> bool:
    attempt = row.get("run_attempt")
    return type(attempt) is int and attempt > 1


def job_detail(run: dict, job: dict) -> dict:
    """Use integer microseconds until serialization. Never infer missing step time."""
    steps = []
    for index, step in enumerate(job.get("steps", []), 1):
        steps.append({
            "step_number": step.get("number", index), "step": label(step, "name", "unnamed_step"),
            "conclusion": step.get("conclusion"),
            "total_us": duration_us(step.get("started_at"), step.get("completed_at")),
        })
    total = duration_us(job.get("started_at"), job.get("completed_at"))
    step_sum = sum(s["total_us"] for s in steps if s["total_us"] is not None)
    residual = None
    if job.get("status", "completed") != "completed":
        status, total = "in_progress", None
    elif total is None or "steps" not in job or any(s["total_us"] is None for s in steps):
        status = "missing_timestamps"
    else:
        residual = total - step_sum
        status = "negative_residual" if residual < 0 else "completed"
    return {
        "run_id": run["id"], "workflow_path": run.get("path"), "workflow": run["name"],
        "job_id": job.get("id"), "job": label(job, "name", "job"),
        "conclusion": job.get("conclusion"), "rerun": rerun(job),
        "status": status, "total_us": total, "steps": steps, "step_sum_us": step_sum,
        "residual_us": residual, "overhead_us": residual if status == "completed" else None,
        "overlap_us": -residual if status == "negative_residual" else 0,
    }


def reconcile(rows: list, available: bool) -> dict:
    known = [r["total_us"] for r in rows if r["total_us"] is not None]
    total = sum(known) if available and (known or not rows) else None
    steps = sum(r["step_sum_us"] for r in rows)
    overhead = sum(r["overhead_us"] or 0 for r in rows)
    overlap = sum(r["overlap_us"] for r in rows)
    unresolved = sum(r["status"] != "completed" for r in rows)
    return {
        "total_us": total, "step_sum_us": steps if available else None,
        "overhead_us": overhead if available else None, "overlap_us": overlap if available else None,
        "unreconciled_jobs": unresolved,
        "exact_match": not unresolved and total == steps + overhead,
    }


def seconds(row: dict) -> dict:
    return {
        k[:-3] + "_sec": v / 1_000_000 if v is not None else None
        for k, v in row.items() if k.endswith("_us")
    }


def timing(rows: list) -> dict:
    known = [r["total_us"] for r in rows if r["total_us"] is not None]
    return {
        "runs": len(rows), "failed": sum(r["conclusion"] == "failure" for r in rows),
        "total_sec": sum(known) / 1_000_000 if known else None,
        "total_min": round(sum(known) / 60_000_000, 2) if known else None,
        "avg_sec": sum(known) / len(known) / 1_000_000 if known else None,
    }


def aggregate_jobs(details: list) -> list:
    groups = defaultdict(list)
    for d in details:
        groups[d["workflow_path"], d["workflow"], d["job"]].append(d)
    jobs = []
    for (path, workflow, job), rows in groups.items():
        by_step = defaultdict(list)
        for row in rows:
            for s in row["steps"]:
                by_step[s["step_number"], s["step"]].append(s)
        steps = [{"step_number": n, "step": name, **timing(group)}
                 for (n, name), group in by_step.items()]
        jobs.append({
            "job": f"{workflow} :: {job}", "workflow_path": path,
            "reruns": sum(r["rerun"] for r in rows), **timing(rows), **seconds(reconcile(rows, True)),
            "steps": sorted(steps, key=lambda s: s["total_sec"] or 0, reverse=True),
        })
    return sorted(jobs, key=lambda j: j["total_sec"] or 0, reverse=True)


def serialize_detail(row: dict) -> dict:
    result = {k: v for k, v in row.items() if not k.endswith("_us")}
    result.update(seconds(row))
    if "steps" in row:
        result["steps"] = [serialize_detail(s) for s in row["steps"]]
    return result


def workflow_totals(recent: list) -> list:
    stats = defaultdict(lambda: dict(runs=0, push_runs=0, pr_runs=0, failed=0, cancelled=0,
                                     runs_with_rerun=0, total_us=0))
    for run in recent:
        st = stats[run.get("path"), run["name"]]
        st["runs"] += 1
        st["push_runs"] += run.get("event") == "push"
        st["pr_runs"] += run.get("event") in ("pull_request", "pull_request_target")
        st["failed"] += run.get("conclusion") == "failure"
        st["cancelled"] += run.get("conclusion") == "cancelled"
        st["runs_with_rerun"] += rerun(run)
        start = run.get("run_started_at") or run["created_at"]
        st["total_us"] += duration_us(start, run.get("updated_at")) or 0
    result = []
    for (path, name), st in stats.items():
        minutes = round(st.pop("total_us") / 60_000_000, 2)
        result.append({"workflow": name, "workflow_path": path, **st, "total_min": minutes})
    return sorted(result, key=lambda w: w["total_min"], reverse=True)


def fetch_actions_telemetry(repo_slug: str, days: int, max_runs: int, max_job_samples: int, repo_dir: Path) -> dict:
    cutoff = datetime.now(timezone.utc) - timedelta(days=days)
    limit = min(max_runs, 100)
    url = f"repos/{repo_slug}/actions/runs"
    recent, errors = [], []
    truncated = False
    try:
        runs, count = api_page(repo_dir, f"{url}?per_page={limit}", "workflow_runs")
        if not runs and count:
            raise ValueError("workflow_runs empty despite positive total_count")
        for run in runs:
            created = parse_iso(run.get("created_at"))
            if not created or type(run.get("id")) is not int:
                raise ValueError("invalid workflow run id or created_at")
            if created >= cutoff:
                run["path"] = label(run, "path", "") or None
                run["name"] = label(run, "name", run["path"] or "unknown")
                recent.append(run)
        truncated = len(recent) == len(runs) and (
            count > len(runs) if count is not None else len(runs) >= limit
        )
    except ValueError as exc:
        errors.append(str(exc))
        recent = []
    runs_ok = not errors
    sampled = recent[:max_job_samples] if max_job_samples > 0 else []
    details, ok, failed = [], 0, 0
    jobs_truncated = False
    for run in sampled:
        jobs, error, incomplete = fetch_jobs(repo_dir, f"{url}/{run['id']}")
        if error:
            failed += 1
            jobs_truncated |= incomplete
            errors.append(f"run {run['id']}: {error}")
        else:
            ok += 1
        details.extend(job_detail(run, job) for job in jobs)

    if not runs_ok:
        status = "failed"
    elif not recent:
        status = "empty_window"
    elif not sampled:
        status = "not_sampled"
    elif not ok and not details:
        status = "failed"
    elif ok < len(recent) or truncated:
        status = "partial"
    else:
        status = "ok"
    available = status in ("ok", "partial", "empty_window")
    rec = reconcile(details, available)
    total = rec.pop("total_us")
    by_wf_us: dict[str, int] = defaultdict(int)
    by_wf_has: dict[str, bool] = defaultdict(bool)
    for d in details:
        if d.get("total_us") is not None:
            wf_key = d.get("workflow_path") or d.get("workflow") or "unknown"
            by_wf_us[wf_key] += d["total_us"]
            by_wf_has[wf_key] = True
    sampled_job_sec_by_wf = (
        {k: by_wf_us[k] / 1_000_000 for k in sorted(by_wf_has)}
        if available else {}
    )
    return {
        "available": runs_ok, "repo": repo_slug, "window_days": days,
        **({"error": errors[0]} if not runs_ok else {}),
        "runs_in_window": len(recent) if runs_ok else None, "runs_truncated": truncated,
        "job_sampling": {
            "status": status, "requested": len(sampled), "fetched_ok": ok, "fetched_failed": failed,
            "coverage_pct": 100 * ok / len(recent) if recent else None,
            "jobs_available": available, "jobs_truncated": jobs_truncated, "errors": errors,
        },
        "sampled_total_job_sec": total / 1_000_000 if total is not None else None,
        "sampled_total_job_min": round(total / 60_000_000, 2) if total is not None else None,
        "sampled_job_sec_by_workflow": sampled_job_sec_by_wf,
        "reconciliation": {**seconds(rec), "unreconciled_jobs": rec["unreconciled_jobs"],
                           "exact_match": rec["exact_match"]},
        "workflows": workflow_totals(recent), "jobs": aggregate_jobs(details),
        "job_details": [serialize_detail(d) for d in details],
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
    test_inventory = scan_test_inventory(repo_dir)
    actionlint_res = run_actionlint(repo_dir)
    zizmor_res = run_zizmor(repo_dir)
    slug = args.repo or detect_repo_slug(repo_dir)
    telemetry = {"available": False, "reason": "offline_or_no_remote"}
    if not args.offline and slug:
        telemetry = fetch_actions_telemetry(slug, args.days, args.max_runs, args.max_job_samples, repo_dir)

    report = {
        "schema_version": "siever-ci-snapshot-v3",
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "repo_dir": str(repo_dir),
        "repo_slug": slug,
        "actionlint": actionlint_res,
        "zizmor": zizmor_res,
        "workflows": workflows,
        "duplicate_run_commands": dup_cmds,
        "test_smells": test_smells,
        "test_inventory": test_inventory,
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
