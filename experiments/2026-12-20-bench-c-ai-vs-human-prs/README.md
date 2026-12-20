# Experiment C Results: AI-Assisted vs Human Go PRs (3-Arm Evaluation)

Pre-registered in [`PREREGISTRATION.md`](PREREGISTRATION.md) (`4a46b15`) BEFORE running any arm. Zero changes to the 30 PRs (`pr_manifest.json`), `K = 4`, `420s` cap, `ProveRuns = 3`, falsification criteria, or frozen `siever` binary (`3719d20` / core `983a1ef`). All runs executed strictly locally with zero upstream PR comments.

> **Audit / Harness Notes**:
> 1. `P03_human` initially lacked its merge-base commit in the shallow `--depth=2` local clone; fetched with `--depth=10` so all 3 arms ran cleanly on all 30 PRs.
> 2. Spot-checking Arm 3 raw logs caught a path-matching bug in `tools/benchc/verify.go` (`gremlins` emits package-relative `file_name` for subpackages); fixed in the harness only (zero changes to `siever`) and re-ran the 9 affected Arm 3 PRs reusing their saved `gremlins_diff/*.json`, followed by cold-start blind grading of the 11 newly proven Arm 3 items (total 89 proven items blind-graded).

## 1. Primary Metric & Full Scoreboard (30 Real Merged Go PRs = 15 AI + 15 Same-Repo Size-Matched Human)

Primary metric: **proportion of PRs with ≥ 1 cold-start blind-graded Grade-A `PROVEN` gap** (every finding verified to survive existing tests standalone AND pass 3/3 Green + 3/3 Red).

| Arm | Group | PRs with ≥1 Proven Grade-A | PRs with ≥1 Proven (Any) | Total Proven (A / B / C) | Total Time | Tokens (In / Out) |
| --- | --- | ---: | ---: | --- | ---: | --- |
| **Arm 1: `siever diff --prove`** | AI (n=15) | **6 / 15 (40.0%)** | 10 / 15 | 17 (9A / 8B / 0C) | — | — |
| | Human (n=15) | **7 / 15 (46.7%)** | 8 / 15 | 12 (8A / 4B / 0C) | — | — |
| | **Total (n=30)** | **13 / 30 (43.3%)** | **18 / 30** | **29 (17A / 12B / 0C)** | 5,031.7s | 2.14M / 67.8k |
| **Arm 2: `direct_review` + `--prove`** | AI (n=15) | **8 / 15 (53.3%)** | 10 / 15 | 24 (12A / 12B / 0C) | — | — |
| | Human (n=15) | **9 / 15 (60.0%)** | 10 / 15 | 23 (17A / 6B / 0C) | — | — |
| | **Total (n=30)** | **17 / 30 (56.7%)** | **20 / 30** | **47 (29A / 18B / 0C)** | 5,620.3s | 2.38M / 95.3k |
| **Arm 3: `gremlins --diff` + LLM + `--prove`** | AI (n=15) | **3 / 15 (20.0%)** | 4 / 15 | 6 (3A / 2B / 1C) | — | — |
| | Human (n=15) | **3 / 15 (20.0%)** | 6 / 15 | 7 (4A / 1B / 2C) | — | — |
| | **Total (n=30)** | **6 / 30 (20.0%)** | **10 / 30** | **13 (7A / 3B / 3C)** | 3,222.2s | 0.69M / 18.8k |

- **Arm 2 verification funnel (why raw direct PR review STILL needs `--prove`)**: `direct_review` proposed **113** missing-test gaps → **50 (44.2%)** were killed by existing tests or failed to apply → **63** survived standalone → **47** passed 3× Green + 3× Red (**58.4% of raw LLM PR-review claims were false alarms or unprovable!**).
- **Arm 3 `gremlins --diff` telemetry**: 27 total `LIVED` across 30 PRs (2 timeouts at 240s on `d2` P14), 16 selected by LLM, 15 survived standalone (1 false `LIVED` caught on `P08_human`), 13 proved (7A / 3B / 3C).
- **Cross-arm Grade-A overlap** (same PR + file, within ±3 lines):
  - Arm 1 (`siever`) covered by Arm 2 (`direct_review`): **8 / 17 (47.1%)** (9 unique to Arm 1; 22 unique to Arm 2).
  - Arm 1 (`siever`) covered by Arm 3 (`gremlins`): **0 / 17 (0.0%)**.
  - Arm 3 (`gremlins`) covered by Arm 2 (`direct_review`): **2 / 7 (28.6%)**.

## 2. Pre-Registered Falsification Verdicts

Evaluated strictly against the formulas locked in [`PREREGISTRATION.md`](PREREGISTRATION.md) (`4a46b15`):

1. **H1 (`siever diff --prove` beats same-model direct PR review + `--prove`) → `FALSIFIED`**
   - Arm 1: `43.3%` PR rate (`17` Grade A) vs Arm 2: `56.7%` PR rate (`29` Grade A).
   - Root causes: Arm 2 saw the exact unified PR `git diff` and aimed directly at missing test scenarios, whereas `siever diff` only passed marked source excerpts, dropped 9 mutants on `UNCOVERED` PR lines (which on a new PR are often real untested branches), and spent budget on an extra Skeptic pass.
2. **H2 ("AI fake-test detector": AI PRs have ≥ 10pp higher Grade-A gap rate than size-matched Human PRs) → `FALSIFIED`**
   - Arm 1: AI `40.0%` vs Human `46.7%` (`-6.7pp`).
   - Arm 2: AI `53.3%` vs Human `60.0%` (`-6.7pp`; 12A vs 17A).
   - Arm 3: AI `20.0%` vs Human `20.0%` (`0.0pp`).
   - Merged AI-assisted Go PRs did NOT exhibit more missed high-value tests than size-matched merged Human PRs from the same repos. Instead, **~50%–60% of ALL merged Go PRs (human and AI alike) contain provable Grade-A test gaps**.
3. **H3 (`siever diff --prove` adds clear value over `gremlins --diff + LLM` on PR diffs) → `SUPPORTED`**
   - Arm 1 `43.3%` (`17A`, `0C`) vs Arm 3 `20.0%` (`7A`, `3C`), with **0 / 17** Grade-A overlap.

## 3. Product Takeaway for v0.3

- **Drop the "AI fake-test detector" narrative** — it is falsified by data. The true universal problem is **missing regression tests in PRs (human + AI alike)**.
- **The real moat is the deterministic standalone-survivor + 3× Green/Red `--prove` verification engine** (which eliminated 58% false alarms from raw LLM PR review and turned it into a 0%-C-noise, 56.7%-hit-rate patch generator!).
- **How to upgrade `siever diff` in v0.3**: give `siever diff` the exact unified PR diff + direct missing-test prompt framing (like Arm 2), stop discarding `UNCOVERED` newly-added PR lines as noise (report/prove them!), and keep `siever`'s adversarial mutation + optional lightweight AST operators feeding into the single 3× Green/Red `--prove` engine.

## Raw Artifacts

- `PREREGISTRATION.md`, `pr_manifest.json`, `collection_log.json` — locked pre-run spec & full candidate audit log
- `raw/arm1_siever/`, `raw/arm2_direct/`, `raw/arm3_gremlins/`, `raw/gremlins_diff/` — all 90 runs' raw JSON & logs
- `blind/` — anonymized `blind_pool.md` (89 diffs), `blind_key.json`, `blind_grades.json`, chunk logs
- `analysis.json` — deterministic recomputation of every metric above
- `tools/benchc/` — Arm 2 & Arm 3 evaluation harness
