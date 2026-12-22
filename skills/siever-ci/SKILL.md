---
name: siever-ci
description: "Weekly repository CI & E2E governance: audit GitHub Actions usage and workflows to cut useless or redundant CI, inspect E2E suites for fake-green/flaky smells, and harden effective CI on critical paths with 3x deterministic Red-Green proofs (with pluggable E2E handoff to SurfaceLoom or Playwright/Cypress)."
license: MIT
compatibility: "Works in any coding agent supporting SKILL.md (Claude Code, Cursor, Codex, Antigravity) on any GitHub repository. Requires python3 and gh CLI for live Actions telemetry (static workflow/test checks work offline)."
metadata:
  author: "LeonEvo1103"
  version: "0.1.0"
  repository: "https://github.com/LeonEvo1103/siever"
---

# Siever CI (`siever-ci`) — Weekly CI & E2E Governance

Run weekly to **remove useless CI**, **eliminate redundant CI**, and **harden effective CI**—without breaking real safety nets.

## Non-Negotiable Red Lines

1. **Cut waste at the workflow/job layer, NEVER auto-delete unit or E2E test code.**
   Removing a subtle regression test costs far more than keeping it. Flag suspected dead tests (`skip`, zero assertions, swallowed catches) in the weekly report for human sign-off—never delete test functions automatically.
2. **Split changes into separate, small, revert-safe PRs:**
   - **PR 1 (CI Slimming):** `.github/workflows/*` cleanup only (cut duplicates, add `concurrency`/`paths`/`timeout-minutes`, fix swallowed failures).
   - **PR 2 (Core Hardening):** new/tightened tests only, backed by deterministic Red-Green 3× proofs.
3. **Never touch production code when proving a test gap.** Every new or tightened test must compile cleanly, pass **3× consecutively** on current code, and fail **3× consecutively** when the guarded behavior is broken in a disposable worktree.

## Stage 1: Pull the 30-Day CI & E2E Bill (Read-Only)

Run the bundled snapshot script from the target repository root:

```bash
python3 <path-to-siever>/skills/siever-ci/scripts/ci_snapshot.py --repo-dir . --days 30
```

Inspect the JSON summary before making any judgment:
- **Workflow & job cost:** total minutes, share of total CI time, failure rate, and **rerun/flaky rate** (`run_attempt > 1`).
- **E2E share:** E2E jobs broken out separately (minutes %, flaky reruns, whether doc-only/unrelated edits still trigger browser/desktop E2E).
- **Static workflow smells:** `continue-on-error: true`, `|| true` / `; true`, missing `concurrency` (duplicate PR push runs), missing `timeout-minutes`, missing `paths`/`paths-ignore`, and duplicated commands across workflows.
- **Static test/E2E smells:** skipped tests, hardcoded sleeps (`waitForTimeout`, `time.Sleep`, `sleep(`), and empty `catch {}`.

## Stage 2: Remove Useless & Redundant CI (Workflow / Job Layer)

Target only high-confidence waste backed by Stage 1 telemetry:
1. **Useless CI (fake gates):** remove or fix jobs that swallow failures (`continue-on-error: true`, `|| true`), watch deleted paths, or ran 0 times / produced zero signal over 30 days.
2. **Redundant CI (duplicate work):**
   - Consolidate identical `lint`, `typecheck`, `build`, or `unit` commands running across multiple workflows.
   - Add `concurrency: { group: ..., cancel-in-progress: true }` on PR workflows so rapid pushes cancel stale runs.
   - Add `paths` / `paths-ignore` so docs/website/asset edits skip heavy build and E2E jobs.
   - Trim unused OS/runtime matrix entries and add explicit `timeout-minutes` + dependency caching.
3. **Flaky CI triage:** isolate jobs with `rerun_count > 0`; fix deterministic causes (hardcoded sleeps, port collisions, missing cleanup) before relaxing any gate.

## Stage 3: E2E Fake-Green Health Check (Read-Only Triage)

Audit existing E2E suites (Playwright, Cypress, SurfaceLoom, API integration) for 4 classic fake-green patterns—report findings with `file:line`, do not auto-delete:
1. **Swallowed failures / shallow assertions:** `continue-on-error`, empty `catch {}`, or asserting only HTTP 200 / element visibility without checking real persisted state or side effects.
2. **Hardcoded waits:** `waitForTimeout` / `sleep` instead of deterministic barriers, network/DOM predicates, or virtual timers.
3. **Cross-test pollution:** shared mutable state without confirmed cleanup.
4. **Zombie skips:** `test.skip` / `t.Skip` / `@pytest.mark.skip` left unowned for weeks (list for human deletion or repair).

## Stage 4: Harden Effective CI (Pluggable Proof Handoff)

Pick **at most 3–5 high-value targets** from the past 1–4 weeks (files with recent bug fixes, high churn, or core business/runtime boundaries) and verify that existing CI actually fails when critical behavior breaks:

- **Unit / Go / TS / Python core paths:**
  - In a disposable `git worktree`, break one concrete invariant on the target path and run the repository's existing CI test command.
  - If existing CI still passes (surviving gap), write a minimal regression test (test files only) and prove: **3× Green** on unmodified code + **3× Red** on the broken worktree. (For Go repos, `siever diff --prove` may be used as an optional helper.)
- **E2E handoff interface (do NOT reinvent E2E runners inside `siever-ci`):**
  - **SurfaceLoom / AI Agent / side-effect repos:** hand off to `surfaceloom-verify` (`surfaceloom-mcp verify` for deterministic `report.json` / `ai-review.md`) and `surfaceloom-review` Step 4 (fault injection in an isolated fixture proving `failureOrigin: "business"`, then clean restore + pass).
  - **Playwright / Cypress / API E2E repos:** run the repository's native E2E command under the same proof bar—zero hardcoded sleeps, fails reliably on injected fault, passes 3× cleanly after restore.

## Stage 5: Weekly Deliverable Format

Always output a concise, evidence-backed weekly digest:
1. **30-Day CI Bill:** total runs, total CI minutes, E2E minutes share %, top 5 slowest/flakiest jobs.
2. **Proposed CI Slimming (PR 1):** exact workflow diffs + estimated minutes saved per week.
3. **Suspected Dead / Fake-Green Tests & E2E (Human Triage Only):** `file:line` table with reason (never auto-deleted).
4. **Core CI Hardening (PR 2):** gaps proven with 3× Red-Green evidence (or SurfaceLoom / native E2E proof run IDs).
