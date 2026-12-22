---
name: siever-pin
description: "Independent fresh-session test-pinning verifier: given a human-stated invariant and its test file, check whether current code matches the spec, verify required CI actually runs the test, and inject minimal 1-3 line faults in a disposable copy to prove the test is not fake-green."
license: MIT
compatibility: "Works in any coding agent supporting SKILL.md (Claude Code, Codex, Cursor, Antigravity) with local test execution. Zero extra binaries or dependencies required."
metadata:
  author: "LeonEvo1103"
  version: "0.1.0"
  repository: "https://github.com/LeonEvo1103/siever"
---

# Siever Pin (`siever-pin`) — Independent Invariant Pinning Verification

Verify whether a must-not-break invariant you stated in plain language is **truly pinned** by tests and **actually executed by required CI**.

> **Run in a fresh session (never the session that wrote the test).**
> Empirical testing showed that asking the author session to "break the code yourself and verify" still misses same-origin blind spots, whereas a fresh adversarial session reliably catches core fake-greens.

## Required Inputs

1. **Invariant (1 sentence, human-stated):** the exact behavior that must never break.
2. **Test target:** the test file(s) and command supposed to pin it.

## Non-Negotiable Rules

1. **Never modify the user's active working tree.** Perform all temporary fault injections in a disposable copy or isolated `git worktree`, and leave the original checkout clean.
2. **Show every fault diff.** Never cheat by deleting a whole function, breaking syntax, or mocking out the real target. Every fault must be a **minimal 1–3 line edit** printed verbatim in the report so a human can inspect it.
3. **Count only genuine violations of the stated sentence.** Separate out-of-scope edge cases or stricter-than-stated boundaries into an optional note—never fail the core verdict over unrelated edge cases.
4. **Check required CI, not just local pass.** Passing locally does not count as pinned if required CI workflows never execute that test file.

## Procedure

1. **Check current code against the stated sentence:**
   Read the target production code and verify whether `HEAD` actually satisfies the user's invariant. If `HEAD` already violates it, report **`Code Violates Stated Spec`** immediately (with `file:line` and a failing reproduction if possible)—never rationalize buggy code.
2. **Verify required CI wiring:**
   Inspect `.github/workflows/*.yml`, test-discovery scripts, and (when accessible) default-branch protection rules. Distinguish clearly between:
   - Executed by a **required** CI check;
   - Executed only by a **non-required** or manual workflow;
   - **No automatic CI entry** at all.
3. **Run minimal fault-injection in a disposable copy:**
   - Run the test command on clean code and confirm it passes with 0 skipped target tests.
   - Inject 1–3 minimal, targeted faults that make the stated sentence false (one fault at a time). Re-run the test command and record exact exit code + assertion output.
   - Restore the fault and confirm the test passes again.
4. **Report strictly one of 4 verdicts per invariant:**
   - **`Pinned` (`真钉住了`)** — Current code satisfies the sentence, every minimal core violation turns the test Red, and required CI runs the test.
   - **`Fake-Green` (`假绿，没钉住`)** — At least one minimal fault that genuinely violates the stated sentence leaves the test Green (attach exact 1–3 line diff + command output).
   - **`Pinned Locally, Not in Required CI` (`钉住了，但没进必需 CI`)** — Local test catches minimal violations, but required CI does not execute it (state the exact workflow/protection gap).
   - **`Code Violates Stated Spec` (`现有代码和你说的不一样`)** — Production code itself breaks the stated invariant on `HEAD`.

## Companion Everyday Authoring Rule

For routine tests (where a separate verification session isn't needed), add this single sentence to your `AGENTS.md` or agent prompt:

> *After writing a test, verify whether the repository's required CI will run it; if not, explicitly state "not in required CI" and never claim "pinned".*

## Minimal Fresh-Session Prompt (Copy-Paste)

```text
Invariant to protect: <one sentence>.
Test file(s): <path(s)>.
In a disposable copy (do NOT touch my working tree):
1. First check whether current code actually satisfies the sentence; if not, report that immediately.
2. Verify whether the repository's required CI actually runs these test file(s).
3. Inject minimal 1-3 line faults that genuinely violate the stated sentence and run the test to see if it turns red.
   Only count true violations of the sentence; list extra edge cases separately.
4. Output each fault's exact git diff, test exit code/result, required-CI status, and one of the 4 verdicts:
   Pinned / Fake-Green / Pinned Locally (Not in Required CI) / Code Violates Stated Spec.
```
