# Experiment D Preregistration: Auditing Newly Added Tests in AI vs Human Go PRs

**Purpose**: Directly test whether newly added `*_test.go` tests in real merged Go PRs (15 AI-assisted vs 15 same-repo size-matched Human PRs from [`pr_manifest.json`](../2026-12-20-bench-c-ai-vs-human-prs/pr_manifest.json)) contain:
1. **Useless tests** — hollow tests (execute changed code but kill 0 behavior mutations) or purely redundant tests (every mutation they kill is already killed by existing tests);
2. **Off-path / over-defensive tests** — tests that do not execute PR-changed production lines, or still pass even when the PR's production code changes are reverted.

## 1. Locked Dataset & Scope
- Reuses the exact 30 PRs (15 AI + 15 Human across 8 repositories) locked in Experiment C (`4a46b15`). Zero PRs added, dropped, or swapped.
- All runs execute strictly locally; zero upstream PR comments.

## 2. Deterministic Per-Test Measurements (Zero LLM Involvement)
Using `go/parser` comparing `eval_base` vs `eval_head` on all `*_test.go` files in the PR's changed packages, extract every newly added top-level `func TestXxx(t *testing.T)` (and count modified existing `TestXxx`, total `test_lines`, and `test_lines / prod_lines`).

For each newly added `TestXxx`:
1. **Diff-Line Hit Check (`hits_pr_prod_lines`)**: Run `go test -count=1 -run '^TestXxx$' -coverpkg=<changed_pkgs> -coverprofile=<prof> <pkg>` and intersect executed lines with the PR's changed non-test `.go` lines (`git diff -U0 eval_base...eval_head`). Flag `zero_diff_hit` if 0 changed production lines are executed.
2. **Production-Revert Check (`passes_on_prod_revert`)**: Keep `eval_head` test files, revert ONLY non-test `.go` files to `eval_base`, and run `go test -json -count=1 <changed_pkgs>`. Record:
   - `COMPILE_FAIL_ON_REVERT` (test references new API/type/field introduced by the PR);
   - `FAIL_ON_REVERT` (test genuinely fails when the PR's behavioral change is undone — strong positive signal!);
   - `PASS_ON_REVERT` (test still passes even with the entire production change reverted — strong off-path / over-defensive / hollow signal!).
3. **Per-Test Kill Matrix (`killed_by`)**: For each PR, assemble up to 16 distinct, compiling mutations on the PR's changed production lines from the already-archived Experiment C raw pool (Arm 1 `siever` + Arm 3 `gremlins --diff`, deduplicated by file+line+mutated). Run `go test -json -count=1 <changed_pkgs>` (no `-failfast`) on each mutant to record the exact set of failing tests (`killed_by`), separating `existing_tests` vs `new_tests`. Classify each newly added `TestXxx` (when `>= 1` mutant lies on lines it covers):
   - `SOLE_KILLER`: kills `>= 1` mutant that NO existing test kills;
   - `REDUNDANT`: kills `>= 1` mutant, ALL of which are already killed by existing tests;
   - `ZERO_KILL`: executes `>= 1` mutated line but kills `0` mutants.

## 3. Cold-Start Blind Audit of Flagged Tests
All newly added `TestXxx` functions flagged by any deterministic signal (`zero_diff_hit`, `PASS_ON_REVERT`, `ZERO_KILL`, or `REDUNDANT`) are anonymized (stripping AI/Human label, author, PR title/number) and graded cold-start into:
- `USEFUL_CORE`: genuinely guards main path / real contract (mechanical false alarm);
- `HOLLOW`: weak/missing assertion or overmocked (fails to guard behavior);
- `REDUNDANT`: duplicates protection already provided by existing tests;
- `OVER_DEFENSIVE_OFF_PATH`: tests unlikely defensive edge case, private helper, or behavior unrelated to the PR's main change.

## 4. Falsification Criteria
- **AI vs Human test-bloat/water hypothesis** is **FALSIFIED** if AI PRs do NOT show a higher rate of blind-confirmed `HOLLOW + REDUNDANT + OVER_DEFENSIVE_OFF_PATH` tests (or higher `PASS_ON_REVERT` / `test_lines` bloat) than size-matched Human PRs.
- **Test-auditor precision criterion**: Mechanical flags are useful for a product feature only if `>= 60%` of flagged tests are confirmed by blind audit as genuinely `HOLLOW`, `REDUNDANT`, or `OVER_DEFENSIVE_OFF_PATH` (not `USEFUL_CORE` false alarms).
