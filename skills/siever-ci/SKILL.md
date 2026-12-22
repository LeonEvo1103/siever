---
name: siever-ci
description: "Periodic repository CI & test-trustworthiness audit (daily, weekly, or on-demand): combine an objective GitHub Actions job/step snapshot with LLM semantic classification to remove useless or redundant CI, surface fake-green tests and silent skips, and harden effective CI with 3x deterministic Red-Green proofs (with pluggable E2E handoff to SurfaceLoom or native E2E runners)."
license: MIT
compatibility: "Works in any coding agent supporting SKILL.md (Claude Code, Cursor, Codex, Antigravity) on any GitHub repository. Requires Python 3.9+ and gh CLI for live Actions telemetry (offline/pre-saved JSON snapshots work inside read-only sandboxes)."
metadata:
  author: "LeonEvo1103"
  version: "0.2.0"
  repository: "https://github.com/LeonEvo1103/siever"
---

# Siever CI (`siever-ci`) — Periodic CI & Test-Trustworthiness Governance

Run on any cadence (daily, weekly, monthly, or on-demand via `--days <N>`) to **cut useless or redundant CI**, **expose fake-green tests and silent skips**, and **harden effective CI on critical paths**.

## Non-Negotiable Red Lines

1. **Cut waste at the workflow/job layer; NEVER auto-delete unit or E2E tests.**
   Flag suspected dead or fake-green tests with `file:line` for human sign-off.
2. **Never manufacture false precision.**
   - Report sampling limits and timing gaps separately. Never present sampled job minutes as a complete 30-day bill.
   - `runs_with_rerun > 0` means a workflow was rerun, **not** proven test flakiness (confirm root cause in logs or test runner output).
   - If a single CI step bundles unit + E2E together in one script and cannot be separated cleanly, classify it as `other/mixed`—never guess percentages.
3. **Split edits into two small, revert-safe PRs:**
   - **PR 1 (CI Slimming):** `.github/workflows/*` only.
   - **PR 2 (Core Hardening):** tests only, backed by 3× deterministic Red-Green proof. Never modify production code while proving a test gap.

## Stage 1: Collect Objective Snapshot (Read-Only)

Run the bundled snapshot script (save with `--out` when auditing inside an offline/read-only sandbox):

```bash
# Choose --days to match your cadence (e.g., 1 for daily, 7 for weekly, 30 for monthly)
python3 <path-to-siever>/skills/siever-ci/scripts/ci_snapshot.py --repo-dir . --days 7 --out /tmp/ci_snapshot.json
```

Read the `siever-ci-snapshot-v3` report before attributing time. The script uses zero regex E2E classification.

- **Layered static checks (Unix composition):** `ci_snapshot.py` automatically invokes `actionlint` (YAML syntax/expressions) and `zizmor --offline --format=json-v1` (GitHub Actions security, SHA pinning, permissions) when installed locally, degrading gracefully with `available: false` when absent. Use `actionlint.finding_count` / `zizmor.finding_count` only when `available` and `parse_ok` are true, and note `zizmor.truncated_count` / `severity_counts`. Built-in workflow checks (`workflows[].triggers`, `jobs_missing_timeout`, etc.) are heuristic; verify hints against source and report `test_smells.read_error_count`.
- **Availability** comes from `actions_telemetry.available`. Offline runs or a missing remote have no live sample. If the run request fails, report the error.
- **Sampling** comes from `actions_telemetry.job_sampling.status`. `ok` means all observed runs were expanded. `partial` signals a run cap, sample cap, incomplete pagination or fetch failure. `failed` means no usable response, `not_sampled` means sampling was disabled and `empty_window` means no runs in the window. Both `failed` and `not_sampled` have null job totals. Check `runs_truncated` on the telemetry object and `jobs_truncated`, `errors`, `fetched_ok` and `fetched_failed` under `job_sampling`. `coverage_pct` counts fully fetched runs divided by observed runs, so even 100% cannot establish that a truncated window is complete.
- **Timing** uses `actions_telemetry.job_details` for attribution. Keep `run_id`, `workflow_path`, `job_id` and each step's `step_number` alongside names. `jobs` and `workflows` are aggregates. `sampled_total_job_sec` sums known job durations. The total stays null if all fetched jobs lack measurable durations. Minutes are rounded for display.

## Stage 2: Step-Level Semantic Attribution (Host Model)

Inspect the snapshot together with actual `.github/workflows/*.yml`, `Makefile`, and test scripts, then attribute **each completed, reconciled job’s steps** and its `overhead_sec` into exactly one of **6 fixed primary buckets**:
- `e2e` — real browser, desktop, cluster/Kind, or full external-effect end-to-end verification
- `integration` — real database (e.g., PG16) or multi-service integration tests
- `unit` — isolated unit tests
- `build_release` — compilation, image build, packaging, deployment/promotion
- `static_policy` — lint, typecheck, formatting, license/PR policy checks
- `other` — setup/install (`other/overhead`), inseparable composite scripts (`other/mixed`), or uncategorized

**Reconciliation & Tag Dictionary:**
- Check `actions_telemetry.reconciliation`. For `completed` jobs, `step_sum_sec + overhead_sec` equals job duration. Use unrounded seconds and sum once. Compare bucket totals with `sampled_total_job_sec` only when `exact_match` is true. A match covers the sample only.
- Report `unreconciled_jobs` separately. Inspect `in_progress`, `missing_timestamps` and `negative_residual` rows. `overlap_sec` measures step time exceeding job time. Never count that excess twice or assign unknown time to overhead. Give a subtotal for reconciled rows if attribution is incomplete.
- Attach specific sub-tags per repo (e.g., `e2e/kind-recovery`, `integration/pg16`, `other/mixed`). Reuse existing sub-tags from the previous audit report (or optional `.siever-ci-tags.json`) and list any newly added sub-tag explicitly to prevent drift across runs.

## Stage 3: Cut Useless & Redundant CI (PR 1 — Workflows Only)

Verify every workflow smell in source before recommending changes (reject false positives such as intentional runner cleanup `chmod ... || true` or required `dry-run` deploy steps):
1. **Fix fake gates & reliability bugs:** pin mutable PR checkout refs to `${{ github.sha }}`, fix error-swallowing `|| true` / `continue-on-error: true`, add missing `timeout-minutes`, and close missing path triggers on critical deploy/recovery workflows.
2. **Eliminate proven redundancy:** add PR `concurrency` (`cancel-in-progress`), scope docs-only or single-stack changes without breaking required checks, deduplicate repeated test/install steps, and review `actionlint` findings.

## Stage 4: Fake-Green Audit & Core CI Hardening (PR 2 — Tests Only)

1. **Fake-green & dead-test triage (human sign-off only):**
   - Inspect `skipped_samples`, `hardcoded_sleep_samples`, `empty_catch_samples`, and `go_swallowed_err_samples` in source to separate genuine fake-greens (early-exit polling, unconditional skips, sleep-based concurrency guesses) from valid tests.
   - **Recent `fix:` commits** — For fixes merged during the chosen audit window, reproduce a green baseline in a disposable checkout, revert only the production fix, and keep the regression test unchanged. Verify from uncached runner output that the named test actually executed without skipping on both revisions. **If the test turns red, DROP the commit from the report (it is already guarded).** Only include it if it stays green after revert. Unexecuted checks may ONLY be labeled `"待查" / UNVERIFIED` and MUST NOT be ranked or recommended for adding tests.
2. **Harden 3–5 high-churn core hotspots (Red-Green 3× gate):**
   - Pick 3–5 core files touched frequently or fixed recently (`git log -n 40`).
   - **Unit / backend paths:** in a disposable worktree, break one critical invariant, confirm existing CI misses it, then add/tighten a test (test files only) proving **3× Green** on clean code and **3× Red** on the fault. For Go repos, frozen `siever --prove` (v0.2) may be used as an optional local prover.
   - **Pluggable E2E handoff (never reinvent E2E frameworks here):**
     - **AI Agent / side-effect consistency repos:** hand off to `surfaceloom-verify` (`surfaceloom-mcp verify`) and `surfaceloom-review` Step 4 (isolated fault injection proving `failureOrigin: "business"` + clean restore).
     - **Playwright / Cypress / Kind E2E repos:** verify via the repo's native E2E runner with zero hardcoded sleeps, verified fault-injection failure, and 3× clean pass after restore.

## Stage 5: Audit Deliverable

Output one concise periodic digest (default cap: **5 actionable items** for routine periodic runs, configurable via `--max-items`, e.g. **10–15 items** for an initial full-repo governance sweep; always collapse repetitive same-class low-severity findings such as unpinned action tags into 1 grouped item):
0. **Freshness check (mandatory):** before auditing, compare local `HEAD` against the remote default branch. Switch to the latest default branch if behind; otherwise state `代码落后 N 个提交` / `checkout is N commits behind` on line 1 and make zero "not implemented / conflicting" claims against merged PRs.
1. **Sampled CI time and coverage** — include sampling status, truncation, reconciliation gaps, exact pre-computed per-workflow job seconds (`sampled_job_sec_by_workflow`), attributed subtotals, `other/mixed` share, and sub-tag dictionary updates.
2. **CI Protection & Contract Map (What's Pinned, What's Unreferenced, What's Pending):**
   - **Strict evidence rule:** every item MUST cite concrete evidence (`PR #N`, `file:line`, workflow/job name, or commit SHA) and be tagged with exactly one of 3 labels: **`TEST_EVIDENCE` (`有测试证据`)**, **`NO_TEST_FOUND` (`没找到测试`)**, or **`NEEDS_HUMAN_CONFIRMATION` (`需要人确认`)**. Omit anything without evidence. Never equate "touched a test file" (`touches_test: true`) with "behavior is proven locked". If PR metadata could not be fetched, report `"PR data unavailable"` (`未获取`) explicitly—never guess PRs.
   - **What CI runs vs. unreferenced candidate test files:** explicitly list candidate test files/directories with **no static CI workflow/script reference found** (`test_inventory.unreferenced_by_ci_groups`, stating it as a static heuristic rather than absolute runtime proof) alongside active workflow jobs/commands and env-gated suites. Never claim an unreferenced test file flakes under CI load.
   - **Open & recently merged PR behaviors:** open and merged PRs (merged sorted by `updatedAt`/`mergedAt` desc) whose edge cases need human contract sign-off *before* adding a regression lock.
3. **Actionable Findings (up to `--max-items`, default 5 for routine triage / 10–15 for initial deep sweeps):** verified workflow bugs/redundancies (PR 1), real CI-executed fake-green/sleep candidates, or revert-verified test gaps (PR 2). Drop anything already fixed or unverified (unexecuted `fix:` checks go only in a brief unranked `待查 / UNVERIFIED` note).

## Recommended Operating Model (Two-Tier Pairing)

Use the two modes together instead of turning the CI reporter into an autonomous code-editing bot:
1. **Scheduled Headless CI Triage (`ci_snapshot.py` + optional `ci_report.py` via API):**
   Copy [`examples/siever-ci-audit.yml`](examples/siever-ci-audit.yml) into `.github/workflows/` on `schedule` / `workflow_dispatch` (never as a blocking PR check).
   - **Zero-key mode:** runs `ci_snapshot.py` only to track objective job/step durations and workflow smells.
   - **API triage mode:** configure `OPENAI_API_KEY` (with optional `OPENAI_BASE_URL` for DeepSeek, OpenRouter, Ark, Gemini, or vLLM) or `ANTHROPIC_API_KEY` to generate a single-call read-only digest. Pass `--include-test-snippets` explicitly if you want up to 5 bounded (±25-line) prioritized test snippets attached alongside recent `git log` churn/`fix:` hotspots. API mode flags **high-priority candidates only**—it never claims runtime proof.
2. **Interactive Deep Investigation & PR Execution (Claude Code / Codex / Cursor / Antigravity):**
   When the periodic digest flags real waste, a suspected fake-green test, or a core hotspot, invoke `siever-ci` in your local coding agent to inspect full call chains, prove gaps with 3× Red-Green verification (or hand off E2E to `SurfaceLoom` / Playwright), and open clean PR 1 (CI slimming) / PR 2 (core hardening).
