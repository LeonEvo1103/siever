---
name: siever-ci
description: "Weekly repository CI & test-trustworthiness audit: combine an objective GitHub Actions job/step snapshot with LLM semantic classification to remove useless or redundant CI, surface fake-green tests and silent skips, and harden effective CI with 3x deterministic Red-Green proofs (with pluggable E2E handoff to SurfaceLoom or native E2E runners)."
license: MIT
compatibility: "Works in any coding agent supporting SKILL.md (Claude Code, Cursor, Codex, Antigravity) on any GitHub repository. Requires python3 and gh CLI for live Actions telemetry (offline/pre-saved JSON snapshots work inside read-only sandboxes)."
metadata:
  author: "LeonEvo1103"
  version: "0.2.0"
  repository: "https://github.com/LeonEvo1103/siever"
---

# Siever CI (`siever-ci`) — Weekly CI & Test-Trustworthiness Governance

Run weekly to **cut useless or redundant CI**, **expose fake-green tests and silent skips**, and **harden effective CI on critical paths**.

## Non-Negotiable Red Lines

1. **Cut waste at the workflow/job layer; NEVER auto-delete unit or E2E tests.**
   Flag suspected dead or fake-green tests with `file:line` for human sign-off.
2. **Never manufacture false precision.**
   - If `job_sampling.jobs_available` is `false` or `runs_truncated` is `true`, state the exact gap—never report `0.0` or claim a complete 30-day bill.
   - `runs_with_rerun > 0` means a workflow was rerun, **not** proven test flakiness (confirm root cause in logs or test runner output).
   - If a single CI step bundles unit + E2E together in one script and cannot be separated cleanly, classify it as `other/mixed`—never guess percentages.
3. **Split edits into two small, revert-safe PRs:**
   - **PR 1 (CI Slimming):** `.github/workflows/*` only.
   - **PR 2 (Core Hardening):** tests only, backed by 3× deterministic Red-Green proof. Never modify production code while proving a test gap.

## Stage 1: Collect Objective Snapshot (Read-Only)

Run the bundled snapshot script (save with `--out` when auditing inside an offline/read-only sandbox):

```bash
python3 <path-to-siever>/skills/siever-ci/scripts/ci_snapshot.py --repo-dir . --days 30 --out /tmp/ci_snapshot.json
```

The script outputs **raw facts only** (zero hardcoded E2E regexes): workflow smells, optional `actionlint` findings, test smells (`skip`, `sleep`, empty `catch`, Go `_ = ...`), workflow run counts, and full **job + step durations** (including per-job `overhead_sec`).

## Stage 2: Step-Level Semantic Attribution (Host Model)

Inspect the snapshot together with actual `.github/workflows/*.yml`, `Makefile`, and test scripts, then attribute **each sampled step** (and each job's `overhead_sec`) into exactly one of **6 fixed primary buckets**:
- `e2e` — real browser, desktop, cluster/Kind, or full external-effect end-to-end verification
- `integration` — real database (e.g., PG16) or multi-service integration tests
- `unit` — isolated unit tests
- `build_release` — compilation, image build, packaging, deployment/promotion
- `static_policy` — lint, typecheck, formatting, license/PR policy checks
- `other` — setup/install (`other/overhead`), inseparable composite scripts (`other/mixed`), or uncategorized

**Reconciliation & Tag Dictionary:**
- Every second of sampled job time must be assigned **once and only once** so bucket sums match `sampled_total_job_sec` exactly.
- Attach specific sub-tags per repo (e.g., `e2e/kind-recovery`, `integration/pg16`, `other/mixed`). Reuse existing sub-tags from the previous weekly report (or optional `.siever-ci-tags.json`) and list any newly added sub-tag explicitly to prevent weekly drift.

## Stage 3: Cut Useless & Redundant CI (PR 1 — Workflows Only)

Verify every workflow smell in source before recommending changes (reject false positives such as intentional runner cleanup `chmod ... || true` or required `dry-run` deploy steps):
1. **Fix fake gates & reliability bugs:** pin mutable PR checkout refs to `${{ github.sha }}`, fix error-swallowing `|| true` / `continue-on-error: true`, add missing `timeout-minutes`, and close missing path triggers on critical deploy/recovery workflows.
2. **Eliminate proven redundancy:** add PR `concurrency` (`cancel-in-progress`), scope docs-only or single-stack changes without breaking required checks, deduplicate repeated test/install steps, and review `actionlint` findings.

## Stage 4: Fake-Green Audit & Core CI Hardening (PR 2 — Tests Only)

1. **Fake-green & dead-test triage (human sign-off only):**
   - Inspect `skipped`, `hardcoded_sleep`, `empty_catch`, and `go_swallowed_err` samples in source to separate genuine fake-greens (early-exit polling, unconditional skips, sleep-based concurrency guesses) from valid tests.
   - **High-signal revert check (recent `fix:` commits):** for bug fixes merged in the past 1–4 weeks, verify that reverting the fix line causes its regression test to fail; any regression test that stays green after reverting the fix is a high-confidence fake-green.
2. **Harden 3–5 high-churn core hotspots (Red-Green 3× gate):**
   - Pick 3–5 core files touched frequently or fixed recently (`git log -n 40`).
   - **Unit / backend paths:** in a disposable worktree, break one critical invariant, confirm existing CI misses it, then add/tighten a test (test files only) proving **3× Green** on clean code and **3× Red** on the fault. For Go repos, frozen `siever --prove` (v0.2) may be used as an optional local prover.
   - **Pluggable E2E handoff (never reinvent E2E frameworks here):**
     - **AI Agent / side-effect consistency repos:** hand off to `surfaceloom-verify` (`surfaceloom-mcp verify`) and `surfaceloom-review` Step 4 (isolated fault injection proving `failureOrigin: "business"` + clean restore).
     - **Playwright / Cypress / Kind E2E repos:** verify via the repo's native E2E runner with zero hardcoded sleeps, verified fault-injection failure, and 3× clean pass after restore.

## Stage 5: Weekly Deliverable

Output one concise weekly digest:
1. **30-Day Bill & Coverage:** exact sampling coverage / truncation note, bucket totals reconciled to `sampled_total_job_sec`, `other/mixed` share, and sub-tag dictionary updates.
2. **PR 1 (CI Slimming):** verified workflow bugs/redundancies with `file:line`, plus rejected false positives.
3. **Suspected Fake-Green / Dead Tests (Human Sign-Off):** `file:line` table (never auto-deleted).
4. **PR 2 (Core Hardening):** 3–5 targets with 3× Red-Green proof logs (or SurfaceLoom / native E2E proof run IDs).
