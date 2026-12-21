#!/usr/bin/env python3
"""Experiment E runner & 100% mechanical ground-truth evaluator."""
import json
import os
import re
import signal
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path("/Users/leonevomap/.gemini/antigravity/scratch/siever")
EXP_E = ROOT / "experiments/2026-12-21-bench-e-bug-replay"
CLONES = Path("/Users/leonevomap/.gemini/antigravity/scratch/bench-c-repos")
BENCHC = Path("/Users/leonevomap/.gemini/antigravity/brain/16aaf38e-da3c-4b6e-9668-de2a0f13b511/scratch/benchc")
SIEVER = ROOT / "siever"

MODEL = "gpt-6.3-astra"
REASONING = "high"
K = 4
PROVE_RUNS = 3
CAP_SEC = 420

HUNK_NEW_RE = re.compile(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@")
HUNK_OLD_RE = re.compile(r"^@@ -(\d+)(?:,(\d+))? \+\d+(?:,\d+)? @@")
TEST_FUNC_RE = re.compile(r"^func\s+(?:\([^)]+\)\s+)?(Test[A-Za-z0-9_]+)\s*\(")


def now_utc() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def run_direct_case(c: dict) -> dict:
    cid = c["case_id"]
    out_dir = EXP_E / "raw/direct"
    out_dir.mkdir(parents=True, exist_ok=True)
    out_json = out_dir / f"{cid}.json"
    log_path = out_dir / f"{cid}.log"
    rdir = CLONES / c["repo"].replace("/", "__")
    cmd = [
        str(BENCHC),
        "-mode", "direct",
        "-repo", str(rdir),
        "-pr-id", cid,
        "-repo-name", c["repo"],
        "-number", str(c["fix_pr_number"]),
        "-group", "bug_replay",
        "-base", c["intro_base"],
        "-head", c["intro_sha"],
        "-files", ",".join(c["intro_prod_files"]),
        "-pkgs", ",".join(c["pkgs"]),
        "-test-cmd", c["test_cmd"],
        "-out", str(out_json),
        "-k", str(K),
        "-prove-runs", str(PROVE_RUNS),
        "-cap-sec", str(CAP_SEC),
        "-model", MODEL,
        "-reasoning", REASONING,
    ]
    started = now_utc()
    t0 = time.monotonic()
    timed_out = False
    try:
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=CAP_SEC + 30)
        rc = proc.returncode
        log_path.write_text(proc.stdout + "\n--- STDERR ---\n" + proc.stderr)
    except subprocess.TimeoutExpired as e:
        timed_out = True
        rc = -1
        log_path.write_text((e.stdout or "") + "\n--- TIMEOUT ---\n" + (e.stderr or ""))
    dur_ms = int((time.monotonic() - t0) * 1000)
    proven = 0
    if out_json.exists():
        try:
            proven = json.loads(out_json.read_text()).get("proven_count", 0)
        except Exception:
            pass
    print(f"[direct {cid}] rc={rc} timeout={timed_out} proven={proven} {dur_ms}ms ({c['repo']})", flush=True)
    return {
        "case_id": cid, "arm": "direct", "started_at": started, "finished_at": now_utc(),
        "duration_ms": dur_ms, "exit_code": rc, "timed_out": timed_out,
        "has_json": out_json.exists(), "proven_count": proven,
    }


def run_siever_case(c: dict) -> dict:
    cid = c["case_id"]
    out_dir = EXP_E / "raw/siever"
    out_dir.mkdir(parents=True, exist_ok=True)
    out_json = out_dir / f"{cid}.json"
    log_path = out_dir / f"{cid}.log"
    rdir = CLONES / c["repo"].replace("/", "__")
    build_cmd = "go test -run=^$ " + " ".join(c["pkgs"])
    cmd = [
        str(SIEVER), "diff",
        "-repo", str(rdir),
        "-base", c["intro_base"],
        "-head", c["intro_sha"],
        "-files", ",".join(c["intro_prod_files"]),
        "-build-cmd", build_cmd,
        "-test-cmd", c["test_cmd"],
        "-count", str(K),
        "-concurrency", "2",
        "-prove",
        "-prove-runs", str(PROVE_RUNS),
        "-provider", "codex",
        "-model", MODEL,
        "-reasoning", REASONING,
        "-format", "json",
        "-out", str(out_json),
    ]
    started = now_utc()
    t0 = time.monotonic()
    timed_out = False
    p = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, start_new_session=True)
    try:
        out, err = p.communicate(timeout=CAP_SEC)
        rc = p.returncode
    except subprocess.TimeoutExpired:
        timed_out = True
        try:
            os.killpg(p.pid, signal.SIGTERM)
            out, err = p.communicate(timeout=15)
        except Exception:
            try:
                os.killpg(p.pid, signal.SIGKILL)
            except Exception:
                pass
            out, err = p.communicate()
        rc = -15
    log_path.write_text((out or "") + "\n--- STDERR ---\n" + (err or ""))
    dur_ms = int((time.monotonic() - t0) * 1000)
    proven = 0
    if out_json.exists():
        try:
            d = json.loads(out_json.read_text())
            proven = sum(1 for r in d.get("results", []) if (r.get("proof") or {}).get("status") == "PROVEN")
        except Exception:
            pass
    print(f"[siever {cid}] rc={rc} timeout={timed_out} proven={proven} {dur_ms}ms ({c['repo']})", flush=True)
    return {
        "case_id": cid, "arm": "siever", "started_at": started, "finished_at": now_utc(),
        "duration_ms": dur_ms, "exit_code": rc, "timed_out": timed_out,
        "has_json": out_json.exists(), "proven_count": proven,
    }


def parse_fix_hunks(diff_text: str) -> dict[str, list[tuple[int, int]]]:
    hunks: dict[str, list[tuple[int, int]]] = {}
    cur_file = None
    for line in diff_text.splitlines():
        if line.startswith("+++ b/"):
            cur_file = line[6:].strip()
        elif cur_file:
            m = HUNK_OLD_RE.match(line)
            if m:
                s = int(m.group(1))
                cnt = int(m.group(2)) if m.group(2) is not None else 1
                hunks.setdefault(cur_file, []).append((s, s + max(1, cnt) - 1))
    return hunks


def touched_test_funcs(wt: Path, test_patch: str) -> list[str]:
    funcs: list[str] = []
    cur_file = None
    file_ranges: dict[str, list[tuple[int, int]]] = {}
    for line in test_patch.splitlines():
        if line.startswith("+++ b/"):
            cur_file = line[6:].strip()
        elif cur_file:
            m = HUNK_NEW_RE.match(line)
            if m:
                s = int(m.group(1))
                cnt = int(m.group(2)) if m.group(2) is not None else 1
                file_ranges.setdefault(cur_file, []).append((s, s + max(1, cnt) - 1))
    for rel, ranges in file_ranges.items():
        fp = wt / rel
        if not fp.exists():
            continue
        lines = fp.read_text(errors="replace").splitlines()
        for s, e in ranges:
            for ln in range(max(1, s), min(len(lines), e) + 1):
                tm = TEST_FUNC_RE.match(lines[ln - 1])
                if tm and tm.group(1) not in funcs:
                    funcs.append(tm.group(1))
            for ln in range(min(len(lines), s), 0, -1):
                tm = TEST_FUNC_RE.match(lines[ln - 1])
                if tm:
                    if tm.group(1) not in funcs:
                        funcs.append(tm.group(1))
                    break
    return funcs


def evaluate_proven_patch(c: dict, arm: str, item: dict) -> dict:
    cid = c["case_id"]
    rdir = CLONES / c["repo"].replace("/", "__")
    proof_obj = item.get("proof") or {}
    test_patch = proof_obj.get("diff") or ""
    fix_diff = c["fix_on_intro_diff"]
    fix_hunks = parse_fix_hunks(fix_diff)
    mfile = item.get("file", "")
    mline = int(item.get("line") or 0)
    file_hit = mfile in fix_hunks
    hunk_hit = file_hit and any(s - 5 <= mline <= e + 5 for s, e in fix_hunks[mfile])

    rec = {
        "case_id": cid, "repo": c["repo"], "arm": arm,
        "result_id": item.get("id"), "mutant_file": mfile, "mutant_line": mline,
        "title": item.get("title", ""), "file_hit": file_hit, "hunk_hit": hunk_hit,
        "patch_test_funcs": [], "build_ok": False, "run_exit_codes": [],
        "failed_tests_per_run": [], "patch_func_failed_runs": 0, "any_test_failed_runs": 0,
        "strict_bug_hit": False, "verdict": "UNKNOWN", "detail": "",
    }
    if not test_patch.strip():
        rec["verdict"] = "EMPTY_TEST_PATCH"
        return rec

    # Verify test_patch touches only *_test.go
    patched_files = [l[6:].strip() for l in test_patch.splitlines() if l.startswith("+++ b/")]
    if not patched_files or any(not f.endswith("_test.go") for f in patched_files):
        rec["verdict"] = "NON_TEST_PATCH"
        rec["detail"] = f"patched_files={patched_files}"
        return rec

    wt = CLONES / f"_evalE_{cid}_{arm}_{item.get('id')}"
    if wt.exists():
        subprocess.run(["git", "worktree", "remove", "--force", str(wt)], cwd=rdir, capture_output=True)
    subprocess.run(["git", "worktree", "add", "--quiet", "--detach", str(wt), c["intro_sha"]], cwd=rdir, check=True, capture_output=True, timeout=30)
    try:
        ap1 = subprocess.run(["git", "apply", "--whitespace=nowarn"], input=test_patch, cwd=wt, capture_output=True, text=True)
        if ap1.returncode != 0:
            rec["verdict"] = "TEST_APPLY_FAIL"
            rec["detail"] = ap1.stderr[:300]
            return rec

        patch_funcs = touched_test_funcs(wt, test_patch)
        rec["patch_test_funcs"] = patch_funcs

        ap2 = subprocess.run(["git", "apply", "--whitespace=nowarn"], input=fix_diff, cwd=wt, capture_output=True, text=True)
        if ap2.returncode != 0:
            ap2 = subprocess.run(["git", "apply", "--3way", "--whitespace=nowarn"], input=fix_diff, cwd=wt, capture_output=True, text=True)
        if ap2.returncode != 0:
            rec["verdict"] = "FIX_APPLY_FAIL"
            rec["detail"] = ap2.stderr[:300]
            return rec

        try:
            bld = subprocess.run(["go", "test", "-run=^$"] + c["pkgs"], cwd=wt, capture_output=True, text=True, timeout=180)
        except subprocess.TimeoutExpired:
            rec["verdict"] = "BUILD_TIMEOUT"
            rec["detail"] = "go test -run=^$ timed out after 180s"
            return rec
        if bld.returncode != 0:
            rec["verdict"] = "BUILD_FAIL"
            rec["detail"] = (bld.stdout + "\n" + bld.stderr)[:400]
            return rec
        rec["build_ok"] = True

        patch_func_set = set(patch_funcs)
        for _ in range(3):
            try:
                p = subprocess.run(["go", "test", "-json", "-count=1"] + c["pkgs"], cwd=wt, capture_output=True, text=True, timeout=120)
                rec["run_exit_codes"].append(p.returncode)
                fails = []
                for line in p.stdout.splitlines():
                    try:
                        ev = json.loads(line)
                    except Exception:
                        continue
                    if ev.get("Action") == "fail" and ev.get("Test"):
                        tname = ev["Test"]
                        if tname not in fails:
                            fails.append(tname)
                rec["failed_tests_per_run"].append(fails)
                if fails:
                    rec["any_test_failed_runs"] += 1
                root_fails = {t.split("/")[0] for t in fails}
                if patch_func_set and (root_fails & patch_func_set):
                    rec["patch_func_failed_runs"] += 1
            except subprocess.TimeoutExpired:
                rec["run_exit_codes"].append(-1)
                rec["failed_tests_per_run"].append(["__TIMEOUT__"])

        if rec["patch_func_failed_runs"] == 3:
            rec["strict_bug_hit"] = True
            rec["verdict"] = "STRICT_BUG_HIT"
        elif rec["any_test_failed_runs"] == 3:
            rec["verdict"] = "OTHER_TEST_FAIL_3OF3"
        elif rec["patch_func_failed_runs"] > 0 or rec["any_test_failed_runs"] > 0:
            rec["verdict"] = "FLAKY_FAIL"
        else:
            rec["verdict"] = "PASS_ON_FIX"
        return rec
    finally:
        subprocess.run(["git", "worktree", "remove", "--force", str(wt)], cwd=rdir, capture_output=True)


def collect_usage(arm: str, cases: list[dict]) -> dict:
    in_tok = out_tok = cache_tok = total_ms = proven = 0
    for c in cases:
        p = EXP_E / "raw" / arm / f"{c['case_id']}.json"
        if not p.exists():
            continue
        d = json.loads(p.read_text())
        if arm == "direct":
            total_ms += int(d.get("total_ms") or 0)
            for uk in ("discovery_usage", "prove_usage"):
                u = d.get(uk) or {}
                in_tok += int(u.get("input_tokens") or 0)
                out_tok += int(u.get("output_tokens") or 0)
                cache_tok += int(u.get("cached_input_tokens") or 0)
        else:
            total_ms += int(d.get("duration_ms") or 0)
            u = d.get("usage") or {}
            in_tok += int(u.get("input_tokens") or 0)
            out_tok += int(u.get("output_tokens") or 0)
            cache_tok += int(u.get("cached_input_tokens") or 0)
        proven += sum(1 for r in d.get("results", []) if (r.get("proof") or {}).get("status") == "PROVEN")
    return {
        "proven_patches": proven, "total_ms": total_ms,
        "input_tokens": in_tok, "cached_input_tokens": cache_tok, "output_tokens": out_tok,
    }


def main():
    import sys
    eval_only = "--eval-only" in sys.argv
    cases = json.loads((EXP_E / "bug_manifest.json").read_text())
    print(f"=== Experiment E start {now_utc()} | {len(cases)} cases | eval_only={eval_only} ===", flush=True)

    if not eval_only:
        print("\n--- Batch 1: Source 1 (direct_review -> --prove) ---", flush=True)
        with ThreadPoolExecutor(max_workers=4) as ex:
            direct_meta = list(ex.map(run_direct_case, cases))
        (EXP_E / "raw/direct/run_meta.json").write_text(json.dumps(direct_meta, indent=2) + "\n")
        subprocess.run(["go", "clean", "-cache"], check=False)

        print("\n--- Batch 2: Source 2 (siever diff --prove) ---", flush=True)
        with ThreadPoolExecutor(max_workers=4) as ex:
            siever_meta = list(ex.map(run_siever_case, cases))
        (EXP_E / "raw/siever/run_meta.json").write_text(json.dumps(siever_meta, indent=2) + "\n")
        subprocess.run(["go", "clean", "-cache"], check=False)

    print("\n--- Batch 3: 100% Mechanical Ground-Truth Replay ---", flush=True)
    gt_records = []
    for c in cases:
        cid = c["case_id"]
        for arm in ("direct", "siever"):
            jp = EXP_E / "raw" / arm / f"{cid}.json"
            if not jp.exists():
                continue
            data = json.loads(jp.read_text())
            for r in data.get("results", []):
                if (r.get("proof") or {}).get("status") == "PROVEN":
                    rec = evaluate_proven_patch(c, arm, r)
                    gt_records.append(rec)
                    print(
                        f"  [GT {cid} {arm} #{rec['result_id']}] {rec['verdict']} "
                        f"(strict={rec['strict_bug_hit']}, hunk={rec['hunk_hit']}, file={rec['file_hit']}) "
                        f"funcs={rec['patch_test_funcs']} fails={rec['failed_tests_per_run'][0] if rec['failed_tests_per_run'] else []}",
                        flush=True,
                    )
    subprocess.run(["go", "clean", "-cache"], check=False)
    (EXP_E / "ground_truth.json").write_text(json.dumps(gt_records, indent=2) + "\n")

    n = len(cases)
    def summarize_arm(arm_filter):
        recs = [r for r in gt_records if arm_filter is None or r["arm"] == arm_filter]
        strict_cases = sorted({r["case_id"] for r in recs if r["strict_bug_hit"]})
        hunk_cases = sorted({r["case_id"] for r in recs if r["hunk_hit"]})
        file_cases = sorted({r["case_id"] for r in recs if r["file_hit"]})
        return {
            "proven_patches": len(recs),
            "strict_bug_hit_patches": sum(1 for r in recs if r["strict_bug_hit"]),
            "strict_bug_hit_cases": strict_cases,
            "strict_bug_hit_rate": round(len(strict_cases) / n, 4) if n else 0.0,
            "hunk_hit_cases": hunk_cases,
            "hunk_hit_rate": round(len(hunk_cases) / n, 4) if n else 0.0,
            "file_hit_cases": file_cases,
            "file_hit_rate": round(len(file_cases) / n, 4) if n else 0.0,
        }

    combined = summarize_arm(None)
    decision = "GO_V03" if combined["strict_bug_hit_rate"] >= 0.10 else "STOP"
    analysis = {
        "finished_at": now_utc(),
        "model": MODEL, "reasoning": REASONING, "k": K, "prove_runs": PROVE_RUNS, "cap_sec": CAP_SEC,
        "total_cases": n,
        "stop_line": 0.10,
        "decision": decision,
        "direct": {**summarize_arm("direct"), "telemetry": collect_usage("direct", cases)},
        "siever": {**summarize_arm("siever"), "telemetry": collect_usage("siever", cases)},
        "combined": combined,
    }
    (EXP_E / "analysis.json").write_text(json.dumps(analysis, indent=2) + "\n")
    print("\n=== EXPERIMENT E FINAL VERDICT ===", flush=True)
    print(json.dumps(analysis, indent=2), flush=True)


if __name__ == "__main__":
    main()
