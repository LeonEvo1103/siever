# Experiment C Results: AI-Assisted vs Human Go PRs (3-Arm Evaluation)

Pre-registered in [`PREREGISTRATION.md`](PREREGISTRATION.md) (`4a46b15`) BEFORE running any arm. Zero changes to the 30 PRs (`pr_manifest.json`), `K = 4`, `420s` cap, `ProveRuns = 3`, or frozen `siever` binary (`3719d20` / core `983a1ef`) during Experiment C. All runs executed strictly locally with zero upstream PR comments.

> **Audit & Methodology Corrections**:
> 1. **Arm 2 definition**: Arm 2 (`direct_review`) did NOT ask the model to directly write unit tests without mutation; it asked the model to propose a concrete regression mutation (`original -> mutated`) on the PR diff, and then reused `siever`'s exact `--prove` engine to generate and verify the test patch. Thus H1 compares two ways of *proposing mutations* feeding into the same `--prove` verifier (not mutation-guided vs raw direct test writing).
> 2. **Single-model self-grading caveat**: All A/B/C grades in `blind/blind_grades.json` were assigned by the same model (`gpt-6.3-astra`), not upstream maintainers. Independent replay verified 89/89 proven patches pass Green on HEAD, survive existing tests standalone, and fail Red with the patch's test on mutant.
> 3. **Harness fixes**: `P03_human` initially lacked its merge-base commit in the shallow `--depth=2` clone (fetched `--depth=10` so all 3 arms ran cleanly). A subpackage path-matching bug in `tools/benchc/verify.go` for Arm 3 was fixed without touching `siever` and the 9 affected Arm 3 PRs were re-run reusing their saved `gremlins_diff/*.json`. The standalone survivor gate in `tools/benchc/verify.go` was also updated afterward so 60s timeouts report `INCONCLUSIVE` rather than `KILLED_BY_EXISTING`.

## 1. Primary Metric & Full Scoreboard (30 Real Merged Go PRs = 15 AI + 15 Same-Repo Size-Matched Human)

Primary metric: **proportion of PRs with ≥ 1 blind-graded Grade-A `PROVEN` gap** (every finding verified to survive existing tests standalone AND pass 3/3 Green + 3/3 Red).

| Arm | Group | PRs with ≥1 Proven Grade-A | PRs with ≥1 Proven (Any) | Total Proven (A / B / C) | Total Time | Tokens (In / Out) |
| --- | --- | ---: | ---: | --- | ---: | --- |
| **Arm 1: `siever diff --prove`** | AI (n=15) | **6 / 15 (40.0%)** | 10 / 15 | 17 (9A / 8B / 0C) | — | — |
| | Human (n=15) | **7 / 15 (46.7%)** | 8 / 15 | 12 (8A / 4B / 0C) | — | — |
| | **Total (n=30)** | **13 / 30 (43.3%)** | **18 / 30** | **29 (17A / 12B / 0C)** | 5,031.7s | 2.14M / 67.8k |
| **Arm 2: `direct_review` (propose mutation) + `--prove`** | AI (n=15) | **8 / 15 (53.3%)** | 10 / 15 | 24 (12A / 12B / 0C) | — | — |
| | Human (n=15) | **9 / 15 (60.0%)** | 10 / 15 | 23 (17A / 6B / 0C) | — | — |
| | **Total (n=30)** | **17 / 30 (56.7%)** | **20 / 30** | **47 (29A / 18B / 0C)** | 5,620.3s | 2.38M / 95.3k |
| **Arm 3: `gremlins --diff` + LLM + `--prove`** | AI (n=15) | **3 / 15 (20.0%)** | 4 / 15 | 6 (3A / 2B / 1C) | — | — |
| | Human (n=15) | **3 / 15 (20.0%)** | 6 / 15 | 7 (4A / 1B / 2C) | — | — |
| | **Total (n=30)** | **6 / 30 (20.0%)** | **10 / 30** | **13 (7A / 3B / 3C)** | 3,222.2s | 0.69M / 18.8k |

- **Arm 2 exact verification funnel (113 proposed)**:
  - **42** (`37.2%`) killed by existing tests (`KILLED_BY_EXISTING`);
  - **6** (`5.3%`) failed to apply (`APPLY_ERROR`);
  - **2** (`1.8%`) timed out at 420s before evaluation;
  - **16** (`14.2%`) survived existing tests but failed Red-Green proof (`14 REJECTED`, `2 INCONCLUSIVE` — failed to synthesize a valid test, not proven false alarms);
  - **47** (`41.6%`) `PROVEN` (`29A / 18B / 0C`).
- **Arm 3 `gremlins --diff` telemetry**: 27 total `LIVED` across 30 PRs (2 timeouts at 240s on `d2` P14), 16 selected by LLM, 15 survived standalone (1 false `LIVED` caught on `P08_human`), 13 proved (7A / 3B / 3C).
- **Cross-arm Grade-A overlap** (same PR + file, within ±3 lines):
  - Arm 1 (`siever`) covered by Arm 2: **8 / 17 (47.1%)**; Arm 1 covered by Arm 3: **0 / 17 (0.0%)**; Arm 3 covered by Arm 2: **2 / 7 (28.6%)**.

## 2. Pre-Registered Verdicts (Corrected Statistical Interpretation)

1. **H1 (`siever diff` mutator beats Arm 2 direct-diff prompt → same `--prove`) → `NOT SUPPORTED` (failed preregistered threshold; PR-level difference not statistically significant)**
   - PR-level paired comparison: both found Grade-A on 10 PRs, Arm 2 only on 7 (including 1 PR where `siever` timed out at 420s and lost partial progress), `siever` only on 3 (exact McNemar `p ≈ 0.34`, not significant at `n=30`).
   - Total Grade-A count (`29` vs `17`) favors Arm 2's full-diff prompt framing, while `siever` contributed 9 unique Grade-A findings not found by Arm 2.
2. **H2 ("AI fake-test detector": AI PRs have ≥ 10pp higher Grade-A gap rate than Human PRs) → `UNPROVEN / CLAIM NOT SUPPORTED`**
   - Arm 1: AI `40.0%` vs Human `46.7%` (difference of 1 PR, Fisher exact `p = 1.0`).
   - At `n = 15` per group, the experiment lacks statistical power to detect a 10pp difference, AND the Human control group is contaminated by 4 PRs from authors (`bep`, `vishr`, `alixander`) who used Claude Code in the AI group (absence of an AI disclosure tag does not prove absence of AI use). Therefore, the "AI fake-test detector" claim has zero empirical support.
3. **H3 (`siever diff --prove` adds clear value over `gremlins --diff + LLM` on PR diffs) → `SUPPORTED`**
   - Arm 1 `43.3%` (`17A`, `0C`) vs Arm 3 `20.0%` (`7A`, `3C`), with **0 / 17** Grade-A overlap.

## Raw Artifacts

- `PREREGISTRATION.md`, `pr_manifest.json`, `collection_log.json` — locked pre-run spec & full candidate audit log
- `raw/arm1_siever/`, `raw/arm2_direct/`, `raw/arm3_gremlins/`, `raw/gremlins_diff/` — all 90 runs' raw JSON & logs
- `blind/` — anonymized `blind_pool.md` (89 diffs), `blind_key.json`, `blind_grades.json`, chunk logs
- `analysis.json` — deterministic recomputation of counts and telemetry
- `tools/benchc/` — Arm 2 & Arm 3 evaluation harness
