# 2026-12-20 Gauntlet Experiment: 16 Famous Open-Source Repos + Dual Cold-Start Audit

## Setup
- **Engine**: `siever v0.1.0` (`CGO_ENABLED=0`, zero external dependencies)
- **Model**: `codex` provider (`gpt-6.3-astra`, `reasoning=high`), `count=6` semantic mutants per repo (`concurrency=2`), Skeptic filter enabled
- **Targets**: 16 famous open-source repos (12 Go, 2 Rust, 2 JS) + 1 dogfood run (`siever` vs `siever`)

## 16-Repo Gauntlet Results (96/96 mutants executed, 0 compile errors, 0 apply errors)

| Repo | Lang | Score | Killed | Survived | Equiv | CompileErr | ApplyErr |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `go-chi/chi` | Go | 83.3% | 5 | 1 | 0 | 0 | 0 |
| `spf13/cobra` | Go | 33.3% | 2 | 4 | 0 | 0 | 0 |
| `iamkun/dayjs` | JS | 66.7% | 4 | 2 | 0 | 0 | 0 |
| `gin-gonic/gin` | Go | 66.7% | 4 | 2 | 0 | 0 | 0 |
| `tidwall/gjson` | Go | 66.7% | 4 | 2 | 0 | 0 | 0 |
| `pelletier/go-toml` | Go | 50.0% | 3 | 3 | 0 | 0 | 0 |
| `hashicorp/golang-lru` | Go | 50.0% | 3 | 3 | 0 | 0 | 0 |
| `gorilla/mux` | Go | 50.0% | 3 | 3 | 0 | 0 | 0 |
| `julienschmidt/httprouter` | Go | 66.7% | 4 | 2 | 0 | 0 | 0 |
| `samber/lo` | Go | 100.0% | 6 | 0 | 0 | 0 | 0 |
| `npm/node-semver` | JS | 83.3% | 5 | 1 | 0 | 0 | 0 |
| `dtolnay/semver` | Rust | 50.0% | 3 | 3 | 0 | 0 | 0 |
| `serde-rs/json` | Rust | 50.0% | 3 | 3 | 0 | 0 | 0 |
| `stretchr/testify` | Go | 83.3% | 5 | 1 | 0 | 0 | 0 |
| `google/uuid` | Go | 83.3% | 5 | 1 | 0 | 0 | 0 |
| `uber-go/zap` | Go | 83.3% | 5 | 1 | 0 | 0 | 0 |
| **TOTAL (16 repos)** | **Go/Rust/JS** | **66.7%** | **64** | **32** | **0** | **0** | **0** |

## Dual Independent Cold-Start Audits (S01–S32)

Two completely fresh, zero-history auditors inspected the real repo source code and full test suites on disk for all 32 survivors:

| Grade | Cold-Start Codex 6.3 xhigh | Cold-Start Subagent | Notes |
| :--- | :---: | :---: | :--- |
| **A (High-value blind spot, PR-worthy)** | **21 / 32 (65.6%)** | **16 / 32 (50.0%)** | 15 unanimous A-grade catches |
| **B (Real untested minor/edge)** | **8 / 32 (25.0%)** | **13 / 32 (40.6%)** | Total real untested gaps (A+B): **29 / 32 (90.6%)** |
| **C (Equivalent / dead / noise)** | **0 / 32 (0.0%)** | **0 / 32 (0.0%)** | Confirmed zero equivalent junk |
| **D (Test-scope / uncompiled artifact)** | **3 / 32 (9.4%)** | **3 / 32 (9.4%)** | Exact same 3 items: `dayjs` S06/S07 (subset Jest run), `serde-json` S28 (`float_roundtrip` feature disabled) |

## Files in This Folder
- [`all_survivors_dossier.md`](./all_survivors_dossier.md): Clean unified dossier of all 32 surviving mutants (S01–S32)
- [`cold_audit_codex.md`](./cold_audit_codex.md): Independent cold-start audit by Codex 6.3 xhigh
- [`cold_audit_subagent.md`](./cold_audit_subagent.md): Independent cold-start audit by fresh subagent
- [`dogfood_report.md`](./dogfood_report.md): `siever` challenging itself (83.3%, caught real `patch.go:37` boundary gap)
- [`chi_initial_8mutants_report.md`](./chi_initial_8mutants_report.md): Earlier 8-mutant `go-chi/chi` run (`With(A).With(B)` order reversal + `RouteMethod` override survived)
- [`raw/`](./raw/): All 16 raw JSON reports + `summary.json`
- [`run_gauntlet.py`](./run_gauntlet.py): Reproducible runner script
