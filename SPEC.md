> **Historical design document.** Later experiments led us to reject the original “AI-Test Lie Detector” positioning. See the [post-mortem](POSTMORTEM.md).

# siever v0.1 — Semantic Mutation Engine & AI-Test Lie Detector

`siever` is a standalone, zero-cgo (`CGO_ENABLED=0`), language-agnostic Go CLI (MIT license) inspired by Meta's ACH (Automated Compliance Hardening).
Instead of spraying noisy mechanical syntax mutations (`+` -> `-`), `siever` uses an LLM (supporting local Codex/Claude subscriptions AND standard API keys/Ollama) to craft a small set of **realistic, high-impact business-logic bug patches**, applies each mutant in an isolated `git worktree`, runs the repository's real test suite, and filters surviving mutants through an adversarial skeptic pass to surface **undeniable test blind spots / fake AI tests**.

## Directory Layout (Keep It Clean & Idiomatic)
```text
siever/
├── cmd/siever/main.go
├── internal/
│   ├── cli/          # cobra commands: challenge, diff, doctor, version
│   ├── gitutil/      # git repo root, diff hunk extraction, detached worktree pool & cleanup
│   ├── provider/     # Provider interface + codex-cli, claude-cli, openai-compat (OpenAI/DeepSeek/OpenRouter/Ollama), anthropic
│   ├── mutant/       # Mutant schema, prompt templates, search/replace patch application, unified diff rendering
│   ├── runner/       # Baseline gate, optional compile check, parallel worktree test execution, timeout & outcome classification
│   ├── filter/       # Adversarial skeptic pass to reject equivalent/dead-code mutants & synthesize trigger inputs + missing test hints
│   └── report/       # Clean terminal output (with ANSI colors), JSON, and Markdown reports
├── go.mod            # go 1.25+, minimal deps (only spf13/cobra or stdlib)
└── LICENSE           # MIT
```

## Core Commands
1. `siever challenge [flags]`
   - Target specific files (`--files a.go,b.go`), directories (`--target ./pkg`), or auto-pick top non-test source files in a repo.
   - Required/auto-detected `--test-cmd` (auto-detects `go test ./...`, `pytest`, `cargo test`, `npm test` if omitted).
   - Optional `--build-cmd` (for Go repos, auto-runs `go test -run=^$ ./...` as compile precheck when `--build-cmd` is empty and `go.mod` exists, cleanly separating `COMPILE_ERROR` from `KILLED`).
   - Flags:
     - `--repo <dir>` (default `.`)
     - `--count <N>` (default `8`, number of semantic mutants to generate per run)
     - `--concurrency <N>` (default `2`, parallel isolated git worktrees)
     - `--timeout <dur>` (default auto: `max(30s, 5 * baseline_duration)`)
     - `--provider <codex|claude|openai|anthropic|deepseek|openrouter|ollama|mock>` (default auto-detect: env API keys or local `codex`/`claude` CLI)
     - `--model <name>` (optional override)
     - `--reasoning <low|medium|high|xhigh>` (optional pass-through for codex/openai; default `medium` for codex so runs stay snappy)
     - `--no-filter` (skip adversarial equivalent-mutant skeptic pass)
     - `--format <term|json|markdown>` (default `term`)
     - `--out <file>` (optional write report to file)
     - `--max-files <N>` (default `6`, cap files sent in one prompt)
2. `siever diff [flags]`
   - Same as `challenge`, except targets ONLY functions/lines modified in `git diff <base>...<head>` (`--base main --head HEAD`), restricting mutations to the changed hunks!
3. `siever doctor`
   - Checks `git`, available test runner, and detected providers (`codex`, `claude`, env API keys, `ollama`).

## Strict Engineering Guarantees
1. **Zero Dirty Repo**: All mutations run inside temporary detached `git worktree` directories (`os.MkdirTemp`), always cleaned up via `git worktree remove --force` + `os.RemoveAll` (and SIGINT/SIGTERM signal handling). Never touch the user's working tree!
2. **Strict Baseline Gate**: Run baseline test suite first in a clean worktree. If baseline fails, abort with clear error (never report fake kills!). Measure baseline duration `T0`.
3. **Rigorous Outcome Classification**:
   - `KILLED`: compiled cleanly, test command exited non-zero.
   - `SURVIVED`: compiled cleanly, test command exited `0` (RED ALERT: test suite missed a real injected bug!).
   - `COMPILE_ERROR`: build precheck failed (excluded from mutation score!).
   - `APPLY_ERROR`: patch did not match uniquely in target file (excluded from mutation score!).
   - `TIMEOUT`: test command timed out (counted as caught/killed, labeled `TIMEOUT`).
   - `EQUIVALENT` (after skeptic filter): survived tests, but skeptic pass proved it is dead code / equivalent behavior (excluded from survived alerts, shown transparently in summary).
4. **Patch Precision**: Mutants use exact `file`, `line_hint`, `original` (unique verbatim snippet from the file), `mutated` (replacement snippet), `category` (e.g. `boundary`, `error_handling`, `auth_guard`, `state_corruption`, `concurrency`, `nil_deref`, `logic_inversion`), `severity` (`high|critical|medium`), `title`, `explanation`. Verify `original` occurs **exactly once** in the file (or resolve unambiguously around `line_hint` within ±10 lines); never corrupt unrelated code.
5. **Codex Subscription Provider (`--provider codex`)**:
   - Invokes `codex exec -s read-only -c 'approval_policy="never"' --ephemeral --skip-git-repo-check --output-schema <schemaFile> -o <outFile>` (plus `-m <model>` if set, `-c model_reasoning_effort="<effort>"` if set, and `-C <repoRoot>`), passing prompt via stdin.
   - Parse strict JSON from `<outFile>`.
   - Note: OpenAI Responses `strict: true` JSON schemas require `additionalProperties: false` and every property listed in `required` on every object! Ensure every generated JSON schema satisfies strict mode.
6. **Semantic Mutation Score Formula**:
   - `valid = killed + timeout + survived_confirmed` (excludes `compile_error`, `apply_error`, `equivalent`).
   - `score = (killed + timeout) / valid * 100%`.
7. **Self-Contained Tests**:
   - Full unit + integration tests using `mock` provider + temporary real `git` Go repo fixtures proving: baseline gate, `KILLED`, `SURVIVED`, `COMPILE_ERROR`, `APPLY_ERROR`, `EQUIVALENT` filtering, `diff` mode, clean worktree cleanup, and JSON/Markdown/Terminal formatting.
   - `CGO_ENABLED=0 go build ./cmd/siever` and `CGO_ENABLED=0 go test ./...` must pass 100%.
