# Experiment B Preregistration: `siever` vs `gremlins + Same-Model Top-K`

Locked BEFORE running either `siever` or `gremlins` on any target repository. Target repos, pinned commits, files, K, time caps, and evaluation rules will NOT be changed after this commit.

## 1. Unseen Go Repositories (0 overlap with prior 16-repo gauntlet)

| # | Repository | Pinned Commit | Domain | Target Files | Test Command |
| --- | --- | --- | --- | --- | --- |
| 1 | `sony/gobreaker` | `fed8e9eb35f9` | Circuit breaker state machine | `gobreaker.go` | `go test .` |
| 2 | `Masterminds/semver` | `dd2b995c61c3` | Semver & constraint solver | `version.go`, `constraints.go` | `go test .` |
| 3 | `golang-jwt/jwt` | `fbcecfe98dc2` | JWT parsing & claim validation | `parser.go`, `validator.go`, `token.go` | `go test .` |
| 4 | `bmatcuk/doublestar` | `1c5863465fed` | Glob matching & validation | `match.go`, `validate.go` | `go test .` |
| 5 | `spf13/cast` | `71edbfe13ab1` | Type coercion | `number.go`, `time.go` | `go test .` |

## 2. Shared Budget & Arms

- **Same `K` per repo**: `K = 6`
- **Same wall-clock cap per repo**: `600s` (10 minutes) for discovery + selection
- **Same concurrency**: `2` workers (`--concurrency 2` / `--workers 2`)
- **Same LLM & reasoning**: `codex` / `gpt-6.3-astra` / `high` across every LLM step
- **Same Red-Green proof gate**: `internal/proof` (`edit`/`append`/`create`, `ProveRuns = 3`: 3/3 Green on HEAD + 3/3 Red on mutant)

### Arm A: `siever` (v0.2 + upgraded `--prove`)
- Run **3 independent times** (`run1`, `run2`, `run3`) per repo with identical config:
  `siever challenge --repo <dir> --files <target_files> --test-cmd "go test ." --count 6 --concurrency 2 --provider codex --model gpt-6.3-astra --reasoning high --prove --prove-runs 3 --format json`
- **`run1` is pre-designated as the primary head-to-head arm** against Arm B (no cherry-picking the best of 3 runs).
- Runs 1, 2, 3 jointly measure repeatability (pairwise & 3-way overlap on both exact sites and same-gap semantics).

### Arm B: `gremlins` Full Scan + Same-Model Top-K Selector + Identical `--prove`
1. Run `gremlins unleash . --workers 2 --output-diff-statuses l -o <raw.json>` with `-E` excluding non-target files (600s wall-clock cap).
2. Feed all `LIVED` mutants on `target_files` (with diffs) plus the same source files & companion test excerpts to `codex` (`gpt-6.3-astra`, `high`) to filter equivalents/duplicates and select at most `K = 6` highest-value gaps.
3. Run the **identical** `internal/proof` Red-Green verifier (`ProveRuns = 3`) on every selected survivor.

## 3. Deduplication, Proof & Blind Grading Rules

1. **Same-gap deduplication**: Mutants within an arm targeting the same untested behavior/gap count as **1 unique gap** (both raw and deduped counts reported with explicit merge mapping).
2. **Executable Red-Green proof**: Every reported finding on both arms must have a verified 3/3 Green + 3/3 Red test patch (`PROVEN`). Unproven survivors are reported separately and do not count as proven gaps.
3. **Cold-start double-blind grading**: Anonymized, shuffled unified diffs of all unique surviving gaps from Arm A (`run1`) and Arm B are graded blind (A = high-value real gap, B = minor/edge gap, C = equivalent/noise) without tool labels or proof metadata.
4. **Full telemetry archived**: Model, reasoning, input/output tokens, wall-clock duration, and all raw outputs (`gremlins` JSON/log, selector JSON, `siever` runs 1–3 JSON, proof logs/diffs, blind pool/key/grades) are committed to this directory.
