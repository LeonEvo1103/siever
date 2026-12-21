# Experiment E — Historical Real-Bug Replay (Preregistration)

- **Locked BEFORE running any tool or LLM on any case in `bug_manifest.json`.**
- **Frozen `siever` commit**: `155ad06` (zero code changes to `siever` or `benchc` during Experiment E).
- **Local-only rule**: All runs execute strictly in local git worktrees. Zero GitHub comments, issues, or PRs on any upstream repository.
- **Zero LLM self-grading**: Primary outcome is 100% mechanical (`go test` exit / JSON event replay against the real historical bug fix).

## 1. Purpose

Experiments A–C relied on LLM-graded quality ratings (A/B/C), and only one external upstream PR (`golang-lru`, handled separately) exists so far.
Experiment E tests whether running `direct_review + siever diff → --prove` on a **real bug-introducing PR/commit** (`intro_base...intro_sha`, with zero knowledge of the future fix) generates a `PROVEN` test that **mechanically detects the real production bug fixed later** (`fix_commit_sha`).

## 2. Deterministic Sample Collection (`bug_manifest.json`)

Collected deterministically via pure-local git scan across the 8 Go repos from Experiment C (`gohugoio/hugo`, `traefik/traefik`, `cli/cli`, `XTLS/Xray-core`, `gofiber/fiber`, `github/github-mcp-server`, `labstack/echo`, `d2lang/d2`) with zero hand-picking:
1. Scan up to 500 recent `--first-parent` commits (`date >= 2023-06-01`), matching `fix|bug` in subject while excluding `chore|doc|ci|build|deps|bump|revert|typo|lint|format|test only|flaky`.
2. Require `1–2` modified production `.go` files (excluding generated/vendor), `>= 1` `*_test.go` file, and `2–60` production diff lines.
3. Trace each modified hunk on `fix_base` via `git log -n 1 -L` to the majority introducing commit (`intro_sha`, strictly ancestor of `fix_base`, distinct from `fix_base`/`fix_sha`).
4. Require `intro_base...intro_sha` to touch `1–5` production `.go` files (`10–350` prod diff lines, `<= 3` Go packages).
5. Verify mechanically on a clean worktree of `intro_sha`:
   - Existing `go test -count=1 <pkgs>` passes (`>= 1` test) in `<= 30s`;
   - Historical production fix (`fix_on_intro_diff`) applies cleanly onto `intro_sha` AND passes all existing `intro_sha` tests.
6. Cap at 3 cases per repo (20 total max). Result: **12 verified historical bug cases (`E01`–`E12`) across 7 repos** (`traefik` 2, `cli` 1, `Xray-core` 1, `fiber` 2, `github-mcp-server` 2, `echo` 3, `d2` 1; `hugo` yielded 0 passing all mechanical gates). Full reject/accept trace archived in `collection_log.json`.

## 3. Experimental Arms (Identical Budget & Frozen Tooling)

For every case `E01`–`E12`, run on `intro_base...intro_sha` (never exposing `fix_commit_sha` or `fix_on_intro_diff`):
1. **Source 1 — `direct_review → --prove`**: frozen `benchc -mode direct` (`-k 4`, `-prove-runs 3`, `-cap-sec 420`, `codex / gpt-6.3-astra / high`).
2. **Source 2 — `siever diff --prove`**: frozen `./siever diff --prove` (`--count 4`, `--concurrency 2`, `--prove-runs 3`, `420s` wall cap, `codex / gpt-6.3-astra / high`).
3. **Combined (`direct ∪ siever`)**: union of all `PROVEN` patches from Source 1 and Source 2 feeding the same `--prove` gate (matching the proposed minimal v0.3 architecture).

## 4. 100% Mechanical Ground-Truth Evaluation

For every `PROVEN` test patch (`test_patch`, which already passed 3/3 on buggy `intro_sha` and failed 3/3 on its mutant):
1. Create a fresh detached worktree at `intro_sha`.
2. Apply `test_patch` (test files only) AND `fix_on_intro_diff` (the real historical production bug fix).
3. Verify clean compilation (`go test -run=^$ <pkgs>`). Any compile failure is logged as `BUILD_FAIL` and **never** counts as a hit.
4. Run `go test -json -count=1 <pkgs>` **3 times**.

### Primary Metric (`strict_bug_hit`)
- A `PROVEN` patch is a **`strict_bug_hit`** iff it compiles cleanly on `intro_sha + fix_on_intro_diff` AND the exact test function(s) created/edited by `test_patch` **FAIL 3/3 runs** (`"Action":"fail"`).
- **Why this is mechanical truth**: `test_patch` passed 3/3 on buggy `intro_sha`, while `fix_on_intro_diff` alone passed all existing tests on `intro_sha`. Therefore, a clean 3/3 failure of `test_patch` under `fix_on_intro_diff` proves unambiguously that the generated test pinned the exact buggy observable behavior changed by the real production fix — meaning a developer reviewing that generated test on the introducing PR would immediately see the wrong behavior asserted before merge.
- **Case-level primary rate**: fraction of the 12 historical bug cases with `>= 1` `strict_bug_hit` patch (reported separately for `direct`, `siever`, and `combined`).

### Secondary Diagnostics (Never Override the Stop Line)
- **`hunk_hit`**: case has `>= 1` `PROVEN` mutant whose file and line fall within `±5` lines of a hunk modified by `fix_on_intro_diff`.
- **`file_hit`**: case has `>= 1` `PROVEN` mutant in a file modified by `fix_on_intro_diff`.
- Full telemetry: model, reasoning, input/output tokens, wall-clock duration, per-patch replay JSON logs.

## 5. Explicit Decision & Stop Line (Locked Before Running)

- **STOP LINE**: If **`combined strict_bug_hit_rate < 10%`** (i.e. `< 2 / 12` cases, since `1 / 12 = 8.3% < 10%`, while `2 / 12 = 16.7% >= 10%`):
  - **STOP investing in `siever` discovery & do NOT build v0.3.** Archive all raw outputs honestly and conclude that pre-merge mutation-guided test generation does not catch enough real historical bugs to justify further investment.
- **GO LINE**: If **`combined strict_bug_hit_rate >= 10%`** (`>= 2 / 12` cases):
  - Proceed to minimal **v0.3** (`--prove` callable CLI/MCP/Action gate + multi-source intake).
- **No post-hoc goalpost moving**: `hunk_hit` alone cannot rescue a `< 10%` `strict_bug_hit_rate`.
