# Experiment E — Historical Real-Bug Replay (Final Report: STOP)

- **Preregistration commit**: `68598f3` (`2026-12-21T06:49:09Z`), pushed **before** the first run (`2026-12-21T06:50:49Z`).
- **Frozen `siever` / `benchc` commit**: `155ad06` (zero tool edits during run; `OnProgress` preserved partial proven patches on the 2 `siever` timeouts `E01` & `E12`).
- **Model & budget**: `codex / gpt-6.3-astra / high`, `K = 4`, `ProveRuns = 3`, `420s` wall cap per case per arm, strictly local git worktrees (zero upstream PR interaction).
- **Evaluation**: 100% mechanical (`go test -run=^$` + 3× `go test -json -count=1` on `intro_sha + test_patch + fix_on_intro_diff`), **0% LLM self-grading**.

## 1. Verdict: **STOP** (`8.33% < 10%` Pre-Registered Stop Line)

| Arm | `PROVEN` Patches | Clean Build | `strict_bug_hit` Patches | **`strict_bug_hit` Cases (Primary)** | `hunk_hit` Cases (±5L, diag) | `file_hit` Cases (diag) | Input / Output Tokens | Cumulative Wall Time |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Source 1: `direct_review → --prove` | 25 | 25/25 | 1 | **1 / 12 (8.33%)** (`E02`) | 4 / 12 (33.3%) | 9 / 12 (75.0%) | 1,231,801 / 42,437 | 58.8 min |
| Source 2: `siever diff --prove` | 15 | 15/15 | 1 | **1 / 12 (8.33%)** (`E02`) | 3 / 12 (25.0%) | 9 / 12 (75.0%) | 1,091,732 / 32,347 | 38.2 min |
| **Combined (`direct ∪ siever`)** | **40** | **40/40** | **2** | **1 / 12 (8.33%)** (`E02`) | **4 / 12 (33.3%)** | **10 / 12 (83.3%)** | **2,323,533 / 74,784** | **96.9 min** |

- **Pre-registered stop line**: Combined `strict_bug_hit_rate < 10%` (`< 2 / 12`) → **STOP** investing in `siever` and **do NOT build v0.3**.
- **Result**: Combined `strict_bug_hit_rate = 1 / 12 = 8.33% < 10%`. Both arms hit the exact same single case (`E02`) with **zero complementarity** on real bugs. We honor the stop line without moving goalposts.

## 2. Per-Case Ground-Truth Breakdown (`E01`–`E12`)

| Case | Repo | Real Historical Bug Fixed Later | Direct Proven | Siever Proven | `strict_bug_hit` | `hunk_hit` | Notes |
|---|---|---|---:|---:|---|---|---|
| `E01` | `traefik/traefik` | Fix custom error pages behavior for ingress-nginx | 0 | 1 (420s saved) | No | No | Direct timed out with 0; Siever saved 1 via `OnProgress` |
| `E02` | `traefik/traefik` | Fix nginx rewrite target | 1 | 2 | **YES (both)** | Yes | Both pinned `RewriteTarget` requiring `UseRegex` (the exact condition removed by the fix) |
| `E03` | `cli/cli` | Fix universal install location (`#13681`) | 2 | 2 | No | Yes | Both mutated `Trae CN` 5 lines above instead of `universal` |
| `E04` | `XTLS/Xray-core` | Fix `process` for macOS IPv4-mapped sockets (`#6557`) | 3 | 2 | No | No | Missed IPv4-mapped IPv6 handling |
| `E05` | `gofiber/fiber` | Fix `log` unpaired keyvals (`#5058`) | 3 | 2 | No | No | Intro commit was `fix: address PR review feedback (Copilot + CodeRabbit)` |
| `E06` | `gofiber/fiber` | Fix `Group.Name` missing `defer Unlock()` (`#4902`) | 2 | 0 (base fail) | No | Yes | Siever baseline failed (`-coverpkg=./...` port flake); direct tested prefix return, missed panic deadlock |
| `E07` | `github/github-mcp-server` | Support SHA-256 object IDs (`#4067`) | 3 | 1 | No | No | Tested symlink/filename branches, missed SHA-256 regex/len |
| `E08` | `github/github-mcp-server` | Report silently dropped labels (`#3195`) | 0 | 0 | No | No | Neither arm produced a proven patch |
| `E09` | `labstack/echo` | Reject negative context timeouts (`#3290`) | 4 | 2 | No | Yes | Existing tests covered `Timeout == 0`; neither arm proposed `== 0 -> <= 0` |
| `E10` | `labstack/echo` | Clone `TLSConfig` in `StartTLS` (`#3250`) | 3 | 1 | No | No | Missed missing `Clone()` (caller mutation side effect) |
| `E11` | `labstack/echo` | Match media type case-insensitively (`#3213`) | 3 | 1 | No | No | Missed missing `strings.ToLower` |
| `E12` | `d2lang/d2` | Fix orthogonal label distance (`#3486`) | 1 | 1 (420s saved) | No | No | Both hit other files in the 4-file intro commit |

## 3. Why We Stop (Structural Root Cause & Audit Clarifications)

Two critical clarifications from post-run independent audit strengthen the **STOP** decision beyond the raw `8.33% < 10%` threshold:

1. **Sample attribution caveat (`git log -L` found last touch, not true intro, on 6/12 cases).**
   In `E01`, `E05`, `E06`, `E10`, `E11`, and `E12`, the buggy logic already existed at `intro_base`; `git log -n 1 -L` located the most recent commit touching those lines rather than the commit that originally introduced the bug. Only ~6 of the 12 cases (`E02`, `E03`, `E04`, `E07`, `E08`, `E09`) were truly introduced by `intro_sha` (`1 / 6` on that subset).
2. **What a "hit" actually means — the structural flaw is decisive, not the number.**
   Because `--prove` requires every generated test to **pass on the current code as written**, every generated test treats the current PR code as the specification. A "hit" under this setup can only happen when the test **cements the buggy behavior** (`E02` did exactly this: `TestRewriteTargetRequiresUseRegex` codified the bug as expected behavior, which only helps if a human reviewer spots the wrong expectation and actually makes fixing the bug harder if auto-merged).
   - Therefore, **`siever` is structurally incapable of catching bugs introduced in the PR under review** — it is a regression-locking tool for already-trusted behavior, not a PR bug catcher.
   - This structural limitation, more than whether the hit rate is `1/12` (`8.33%`) or `1/6`, is the decisive reason to **STOP** and archive `siever` (no code changes, no further experiments).
3. **Additional factor — missing-logic bugs & budget dilution.**
   Most real production bugs in this sample were missing guards, missing `defer Unlock()`, missing `Clone()`, or missing normalization rather than faulty existing branches, and `K = 4` sampling easily hits adjacent rows/files (`E03`, `E12`).

## 4. Artifacts Archived

- `PREREGISTRATION.md`, `bug_manifest.json`, `collection_log.json` (committed at `68598f3` before execution)
- `run_exp_e.py` (exact runner + 3× mechanical ground-truth evaluator)
- `raw/direct/{E01..E12}.{json,log}`, `raw/direct/run_meta.json`
- `raw/siever/{E01..E12}.{json,log}`, `raw/siever/run_meta.json`
- `ground_truth.json` (all 40 per-patch 3× replay records) and `analysis.json`
