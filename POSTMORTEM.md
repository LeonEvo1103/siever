# Why We Stopped Building `siever`: An Empirical Post-Mortem on LLM Mutation Testing

**TL;DR:** We built `siever`, a zero-cgo Go CLI that uses an LLM to propose semantic mutations and verifies every surviving gap with a real, isolated 3× Red-Green regression test (`--prove`). Across five controlled experiments (A–E), independent third-party audit, and a preregistered historical real-bug replay with a hard 10% stop line, we proved two things:
1. Our deterministic `--prove` gate works cleanly (`89 / 89` proven patches replayed green under independent audit).
2. **As a standalone PR bug-catching tool, mutation-guided test generation structurally fails (`1 / 12 = 8.33%` strict hit rate, and the single hit cemented the bug rather than catching it).**

We honored our preregistered stop line, froze `siever` at `v0.2`, and extracted only what survived real-world scrutiny: a thin weekly CI & test-trustworthiness audit skill (`skills/siever-ci/`).

---

## 1. The Original Hypothesis

AI coding agents write lots of tests that inflate line coverage while failing to guard real business invariants. Our hypothesis was:
- **H1:** An LLM proposing "semantic" mutations + executing them in isolated `git worktree` checkouts + generating 3× Red-Green proven regression tests (`--prove`) would outperform both classic syntax mutators (`gremlins`) and direct LLM PR review.
- **H2:** AI-authored PRs would exhibit measurably more unproven/weak test gaps than size-matched human PRs ("AI fake-test detector").
- **H3:** Automated mechanical auditing of newly added PR tests could reliably flag "water tests" to delete.

We froze binaries, archived every raw JSON/log artifact, preregistered hypotheses before running, and subjected every claim to independent re-verification.

---

## 2. What the Experiments Actually Showed

### Experiment B — `siever` vs. `gremlins + Same-Model Top-K` (5 Unseen Go Repos)
On 4 repos where `gremlins` finished within the 600s cap (`gobreaker`, `semver`, `jwt`, `cast`), feeding `gremlins` survivors into the **same LLM selector + same `--prove` gate** produced **more** proven gaps than `siever` (`12 vs. 8` proven; `9 vs. 6` Grade A after correcting a false-survivor bug), with **0 / 22 overlap**. `siever` finished `doublestar` in 129s where `gremlins` timed out at 600s (leaving 9 pre-timeout `LIVED` mutants uncounted), and 3-run stability averaged `0.587` pairwise Jaccard.
- **Takeaway:** `siever`'s differentiation was not discovering more gaps than `gremlins`; it was complementarity and the deterministic `--prove` gate.

### Experiment C — 30 Real Merged Go PRs (15 AI-Tagged vs. 15 Size-Matched Human, 8 Repos)
All 3 arms fed the **exact same `--prove` (3× Green / 3× Red) engine** under identical `K = 4` / `420s` caps (`codex / gpt-6.3-astra / high`):

| Arm | Proven Patches | Grade A Patches | PRs with ≥ 1 Grade A |
|---|---:|---:|---:|
| Arm 1: `siever diff --prove` | 29 | 17 | 13 / 30 (43.3%) |
| Arm 2: Direct PR review proposing mutations → `--prove` | **47** | **29** | **17 / 30 (56.7%)** |
| Arm 3: `gremlins --diff` + LLM → `--prove` | 13 | 7 | 6 / 30 (20.0%) |

Independent line-by-line audit replayed **89 / 89** proven patches cleanly and rated **27 / 47** Arm 2 patches genuinely worth upstreaming (only 2 over-defensive). However:
- A 40-line prompt (`Arm 2`) beat `siever`'s custom generator (`29 vs. 17` Grade A; PR-level paired McNemar `p ≈ 0.34`).
- **H2 was unproven:** `n = 15` per group lacked statistical power (`p = 1.0`), and 4 human-group PRs came from authors who used Claude Code in the AI group. The "AI fake-test detector" marketing claim had zero empirical backing.

### Experiment D — Mechanical "Water Test" Auditing (57 New Tests Across 30 PRs)
Attempting to mechanically flag "useless tests to delete" (via diff-line coverage, revert-patch checks, and mutation kill counts) suffered **~81% false alarms** (~18–19% precision). Half of new tests referenced newly introduced symbols and failed to compile on revert; refactoring/compatibility tests legitimately pass on revert.
- **Takeaway:** Never build a linter that recommends auto-deleting unit tests. The only cheap, high-precision mechanical signal worth keeping is **reverting a recent `fix:` commit and verifying its new regression test actually fails**.

### Experiment E — Preregistered Historical Real-Bug Replay (100% Mechanical, 0% LLM Grading)
To eliminate LLM self-grading completely, we collected **12 real merged Go bug fixes** across 7 repos (`traefik`, `cli`, `Xray-core`, `fiber`, `github-mcp-server`, `echo`, `d2`), traced back to the prior commit (`intro_base...intro_sha`), locked `PREREGISTRATION.md` (`68598f3`) with a **10% strict stop line** before running a single model call, and ran both `direct → --prove` and `siever diff --prove` with zero knowledge of the future fix. We then applied each of the **40 `PROVEN` test patches** together with the **real historical bug fix** and ran `go test -count=1` **3 times**:

| Arm | `PROVEN` Patches | Clean Build | Strict Real-Bug Hits (`3/3` fail on fix) | Tokens (In / Out) | Wall Time |
|---|---:|---:|---:|---:|---:|
| `direct_review → --prove` | 25 | 25 / 25 | **1 / 12 (8.33%)** (`E02`) | 1.23M / 42.4K | 58.8 min |
| `siever diff --prove` | 15 | 15 / 15 | **1 / 12 (8.33%)** (`E02`) | 1.09M / 32.3K | 38.2 min |
| **Combined** | **40** | **40 / 40** | **1 / 12 (8.33%)** | **2.32M / 74.8K** | **96.9 min** |

---

## 3. The Structural Flaw (More Important Than `8.33% < 10%`)

Post-run audit revealed two critical lessons beyond the raw stop line:
1. **Attribution caveat:** On 6 of the 12 cases (`E01`, `E05`, `E06`, `E10`, `E11`, `E12`), `git log -L` traced the most recent touch rather than the original bug introduction (`1 / 6` on truly introduced cases).
2. **The decisive structural flaw:** Because `--prove` requires every generated test to **pass on the current code as written**, every generated test treats the buggy PR as ground truth.
   - Most real production bugs in our sample were **missing logic**: missing `defer Unlock()` (`E06`), missing `Timeout <= 0` guard (`E09`), missing `TLSConfig.Clone()` (`E10`), missing case-insensitive header matching (`E11`). Mutation testing breaks *existing* lines; it rarely invents missing invariants.
   - Worse, **the single hit (`E02`, Traefik)** happened only because both arms codified the buggy requirement (`TestRewriteTargetRequiresUseRegex`) into a test. Unless a human reviewer reads the generated test name and rejects the asserted spec, auto-merging it actually **cements the bug**.

**Core insight:** Mutation-guided Red-Green proof (`--prove`) is a **regression-locking engine** for already-trusted code, *not* a PR bug catcher. Catching new bugs in a PR requires flipping the oracle: ask the reviewer what the *correct* behavior is and require a **FAIL-before** reproduction test that fails on the current buggy code.

---

## 4. What We Kept vs. What We Stopped

- **Stopped:** No `v0.3`, no standalone commercial/OSS product, no "AI fake-test detector" claim, no auto-deleting unit tests.
- **Kept (`v0.2` frozen + `skills/siever-ci/`):**
  1. Frozen `siever` `v0.2` Go CLI as an optional local `--prove` helper for locking critical stable Go modules.
  2. **`skills/siever-ci/`** — a lean weekly CI & test-trustworthiness audit skill combining an objective GitHub Actions job/step snapshot (`ci_snapshot.py`, zero regex guessing, explicit failure reporting) with LLM semantic attribution, `fix:` revert verification, and pluggable E2E handoff (e.g., `SurfaceLoom` for AI agent side-effect E2E, or native Playwright/Kind runners).
  3. A minimal, reproducible proof of fake-green detection in [`examples/fake-green-poll-dedup/`](examples/fake-green-poll-dedup/README.md).
