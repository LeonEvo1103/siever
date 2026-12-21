# Experiment D Results: Auditing Newly Added Tests in 15 AI vs 15 Human Go PRs

Pre-registered in [`PREREGISTRATION.md`](PREREGISTRATION.md) (`03f4b78`) on the exact 30 locked Go PRs from Experiment C (`15 AI + 15 same-repo size-matched Human`, 0 PRs swapped). Zero changes to `siever`, strictly local.

> **Critical Methodological Limitations (Audited & Corrected)**:
> 1. **Only `22 / 57` new tests were audited**: the remaining 35 unflagged tests were NOT reviewed, so `2/31` (AI) and `2/26` (Human) are **lower bounds**, NOT true proportions of water tests.
> 2. **Not a true cold-start blind audit**: `blind/blind_pool.md` included the mechanical signal tags (`flags=['ZERO_KILL']`, `revert_verdict=...`), so the auditor saw the flags while judging.
> 3. **Missing mechanical signals**: **28 / 57** new tests could not obtain a production-revert verdict (`COMPILE_FAIL_ON_REVERT` or `NOT_RUN`), and **10 / 30** PRs had an empty mutant pool (`mutants_tested = 0`).
> 4. **Coverage bug on `P01_ai` fixed**: `tools/audit/checks.go` originally ignored `go test -coverprofile` errors/45s timeouts and silently reported `diff_lines_hit = 0` (`ZERO_DIFF_HIT`) on `P01_ai`'s `TestFullRebuildSchedulerDoesNotBlock` even though it killed a mutant on `commands/hugobuilder.go:763`. Fixed in `tools/audit/` (120s timeout + explicit error propagation; re-verified on `P01_ai`).

## 1. Test Volume & Style (AI vs Human)

| Metric (15 PRs per group) | AI-Assisted PRs | Human PRs |
| --- | ---: | ---: |
| Non-test Go lines (median / mean) | 51 / 81.7 | 41 / 65.7 |
| Test lines added/changed (median / mean / total) | 111 / 208.4 / 3,126 | 94 / 138.1 / 2,071 |
| Test-to-prod line ratio (median / mean) | **1.79×** / 2.81× | **2.26×** / 2.50× |
| New top-level `TestXxx` added (PRs with ≥1) | **31** (12 / 15 PRs) | **26** (9 / 15 PRs) |
| Existing `TestXxx` modified | 13 | **25** |

*Note: AI PRs had more total test lines (+51%) partly because the AI PRs themselves were slightly larger (mean 81.7 vs 65.7 prod lines); median `test/prod` ratio was actually lower for AI (`1.79×`) than Human (`2.26×`). The only stable stylistic difference is that AI preferred creating new `TestXxx` functions (31 new vs 13 edited) while humans more often extended existing ones (26 new vs 25 edited).*

## 2. Mechanical Flags vs Audit of Flagged Subset (`22 / 57` Tests Reviewed)

| Group | New `TestXxx` | Mechanically Flagged & Reviewed | Confirmed Off-Path / Water (Lower Bound!) | Mechanical False Alarms (`USEFUL_CORE`) | Flag Precision |
| --- | ---: | ---: | ---: | ---: | ---: |
| **AI** | 31 | 13 (12 after `P01_ai` cov fix) | ≥ **2** | 11 (10 after fix) | 15.4% (16.7%) |
| **Human** | 26 | 9 | ≥ **2** | 7 | 22.2% |
| **Total** | **57** | **22** (21 after fix) | ≥ **4** | **18** (17 after fix) | **18.2% (19.0%)** |

- **Per-signal precision** (on original 22 flagged items): `ZERO_DIFF_HIT + PASS_ON_REVERT` = `2/2` (100%, rare), `PASS_ON_REVERT` alone = `4/10` (40%), `REDUNDANT` = `1/11` (9.1%), `ZERO_KILL` = `0/4` (0%).
- **Why mechanical test-water auditing failed structurally**: half of new tests reference new APIs (`COMPILE_FAIL_ON_REVERT`), refactor/compatibility tests legitimately pass on revert, and small mutant pools cannot prove redundancy or zero-kill.

## 3. Verdicts

1. **Test-auditor precision criterion (`>= 60%`) → `FALSIFIED`** (`18%–19%` precision; unacceptable false-alarm rate).
2. **AI vs Human test-water claim → `UNPROVEN`** (only 22/57 tests audited, sample consists of already-reviewed merged PRs, and mechanical rules are too noisy to serve as a standalone linter).

## Raw Artifacts

- `PREREGISTRATION.md`, `raw/`, `blind/`, `analysis.json`, `tools/audit/`
