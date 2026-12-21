# Experiment D Results: Auditing Newly Added Tests in 15 AI vs 15 Human Go PRs

Pre-registered in [`PREREGISTRATION.md`](PREREGISTRATION.md) (`03f4b78`) on the exact 30 locked Go PRs from Experiment C (`15 AI + 15 same-repo size-matched Human`, 0 PRs swapped). Zero changes to `siever`, strictly local.

## 1. Test Volume & Style (AI vs Human)

| Metric (15 PRs per group) | AI-Assisted PRs | Human PRs |
| --- | ---: | ---: |
| Non-test Go lines (median) | 51 | 41 |
| Test lines added/changed (median / mean / **total**) | 111 / 208.4 / **3,126** | 94 / 138.1 / **2,071** |
| Test-to-prod line ratio (median / mean) | 1.79× / 2.81× | 2.26× / 2.50× |
| New top-level `TestXxx` added (PRs with ≥1) | **31** (12 / 15 PRs) | **26** (9 / 15 PRs) |
| Existing `TestXxx` modified | 13 | **25** |

AI PRs wrote **+51% more total test lines** (3,126 vs 2,071) and strongly preferred adding new standalone `TestXxx` functions over extending existing ones.

## 2. Mechanical Flags vs Cold-Start Blind Audit

Across the 57 newly added `TestXxx` functions (31 AI, 26 Human), mechanical checks (`ZERO_DIFF_HIT`, `PASS_ON_REVERT`, `ZERO_KILL`, `REDUNDANT`) flagged **22** tests (13 AI across 8/15 PRs; 9 Human across 5/15 PRs). All 22 were anonymized (stripping AI/Human label, author, and PR metadata) and blind-audited cold-start (`blind/blind_verdicts.json`):

| Group | New `TestXxx` | Mechanically Flagged | Blind-Confirmed Water (`HOLLOW` / `REDUNDANT` / `OVER_DEFENSIVE_OFF_PATH`) | Mechanical False Alarms (`USEFUL_CORE`) | Precision | PRs with ≥1 Confirmed Water Test |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| **AI** | 31 | 13 | **2** (0 / 0 / 2) | 11 | 15.4% | 2 / 15 (13.3%) |
| **Human** | 26 | 9 | **2** (0 / 0 / 2) | 7 | 22.2% | 1 / 15 (6.7%) |
| **Total** | **57** | **22** | **4** (0 / 0 / 4) | **18** | **18.2%** | **3 / 30 (10.0%)** |

### Precision by Mechanical Signal

| Signal | Confirmed Water / Flagged | Precision | Why False Alarms Happened |
| --- | ---: | ---: | --- |
| `ZERO_DIFF_HIT` + `PASS_ON_REVERT` (both) | **2 / 2** | **100.0%** | Both bypassed PR's changed logic (`echo #3197` custom extractor tests) |
| `ZERO_DIFF_HIT` (alone) | 2 / 4 | 50.0% | Windows-only test skipped on macOS (`P05_ai`); concurrency helper file (`P01_ai`) |
| `PASS_ON_REVERT` (alone) | 4 / 10 | 40.0% | Legitimate refactor/compatibility/concurrency tests MUST pass on both old & new code |
| `REDUNDANT` | 1 / 11 | 9.1% | Sharing kills on a small mutant pool does NOT mean two tests guard the same contract |
| `ZERO_KILL` | 0 / 4 | 0.0% | Small mutant pool (3–16 mutants) simply didn't mutate the exact contract that test guards |

## 3. Pre-Registered Falsification Verdicts

1. **Test-auditor precision criterion (`>= 60%`) → `FALSIFIED` (`18.2%` overall, 18/22 false alarms)**.
   - Automatically flagging "useless/redundant tests" using small-pool mutation kills or revert checks produces unacceptable false-alarm rates (81.8%) because refactor compatibility tests naturally pass on revert and small mutant pools miss specific contracts.
2. **AI vs Human test-water hypothesis → `FALSIFIED` on merged PRs** (`2/31 = 6.5%` AI vs `2/26 = 7.7%` Human blind-confirmed water tests; AI did write +51% more test lines, but in already-merged top-star PRs maintainer review had already filtered out most blatant hollow tests).

## 4. Strategic Takeaway Across Experiments B, C, and D

- **Do NOT pivot into a "flag/delete your existing tests" linter** — Experiment D proved mechanical test-water detection has an 82% false-alarm rate (only `ZERO_DIFF_HIT + PASS_ON_REVERT` on non-skipped tests was clean, and rare at 2/57 tests).
- **Double down on the ONE direction empirically proven high-hit & zero-noise (Experiment C)**: **PR missing-test discovery (full unified PR diff + existing tests) backed by `siever`'s deterministic standalone-survivor + 3× Green/Red `--prove` engine** (56.7% PR hit rate, 29 Grade-A proven `git apply` patches, 0% Grade-C noise, filtering out 58% raw LLM false alarms).

## Raw Artifacts

- `PREREGISTRATION.md` — locked pre-run spec (`03f4b78`)
- `raw/` — per-PR mechanical audit JSON and logs for all 30 PRs
- `blind/` — anonymized `blind_pool.md`, `blind_key.json`, `blind_verdicts.json`, `grader.log`
- `analysis.json` — deterministic recomputation of all tables above
- `tools/audit/` — deterministic Go test-audit harness
