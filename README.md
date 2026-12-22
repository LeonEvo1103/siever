# siever

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![CI](https://github.com/LeonEvo1103/siever/actions/workflows/ci.yml/badge.svg)](https://github.com/LeonEvo1103/siever/actions/workflows/ci.yml)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Agent Skills: siever-ci & siever-pin](https://img.shields.io/badge/Agent%20Skills-siever--ci%20%7C%20siever--pin-7c5cff)](skills/)
[![MCP Server](https://img.shields.io/badge/MCP-3%20tools%20stdio-10b981)](mcp/siever_mcp.py)

**Objective GitHub Actions CI telemetry collector (`siever-ci`), independent fresh-session test-pinning verifier (`siever-pin`), thin stdio MCP server, empirical post-mortem on LLM mutation testing, and frozen v0.2 zero-cgo Go `--prove` CLI.**

[Empirical Study Blog](https://leonevo1103.github.io/surfaceloom/blog/siever-mutation-testing-empirical-study.html) ·
[Post-Mortem](POSTMORTEM.md) ·
[CI Data & Audit Skill (`siever-ci`)](skills/siever-ci/SKILL.md) ·
[Invariant Pin Verifier (`siever-pin`)](skills/siever-pin/SKILL.md) ·
[Thin MCP Server](mcp/siever_mcp.py) ·
[Fake-Green Case Study](examples/fake-green-poll-dedup/README.md) ·
[Experiments Archive](experiments/) ·
[llms.txt](llms.txt) ·
[Companion E2E: SurfaceLoom](https://github.com/LeonEvo1103/surfaceloom)

> **Status: Mutation CLI frozen at `v0.2`; active assets are two lightweight skills (`skills/siever-ci/` and `skills/siever-pin/`).**
> In our preregistered historical real-bug replay ([Experiment E](experiments/2026-12-21-bench-e-bug-replay/README.md)), LLM mutation testing with a green-on-current-code gate hit **1 / 12** real bugs (`8.33%`, below our preregistered `10%` stop line)—and both hit patches cemented the buggy behavior rather than catching it. We stopped expanding the standalone mutation CLI and kept only what survived empirical testing: an objective GitHub Actions telemetry + static-linter collector (`siever-ci`) and an independent fresh-session invariant pin verifier (`siever-pin`).

## What's in this repository

| Component | Status | Purpose |
| --- | --- | --- |
| [`skills/siever-ci/`](skills/siever-ci/SKILL.md) | **Active** | Objective GitHub Actions CI telemetry & static-check collector (`ci_snapshot.py` v3: microsecond-reconciled job/step timings, real API job names, `actionlint`/`zizmor`, test-smell & unreferenced-test inventory) + optional headless API digest (`ci_report.py`). Designed as a data-collection complement for coding agents—not a claim to outperform direct code review on total finding count |
| [`skills/siever-pin/`](skills/siever-pin/SKILL.md) | **Active** | Zero-code fresh-session invariant verifier: given a human-stated 1-sentence invariant and test file, checks spec-vs-code truth, verifies required CI wiring, and runs minimal 1–3 line fault injections in a disposable copy to expose fake-green tests (4 verdicts: `Pinned`, `Fake-Green`, `Pinned Locally / Not in Required CI`, `Code Violates Stated Spec`) |
| [`mcp/siever_mcp.py`](mcp/siever_mcp.py) | **Active** | Zero-dependency thin stdio MCP server exposing `siever_ci_snapshot`, `siever_prove_gap`, and `siever_audit_diff` (`Dockerfile`, `server.json`, `glama.json` included) |
| [`POSTMORTEM.md`](POSTMORTEM.md) | **Complete** | Honest empirical write-up of Experiments B–E ([full illustrated blog post](https://leonevo1103.github.io/surfaceloom/blog/siever-mutation-testing-empirical-study.html); all raw JSON archived) |
| [`examples/fake-green-poll-dedup/`](examples/fake-green-poll-dedup/README.md) | **Complete** | Reproducible Go case study proving how an early-exit polling test stays 3/3 green when deduplication breaks, and how a deterministic barrier fails 3/3 red |
| [`cmd/siever`](cmd/siever/) (`v0.2`) | **Frozen** | Zero-cgo Go stdlib mutation & 3× Red-Green `--prove` CLI for locking regression coverage on already-trusted Go code |

## Quick start & Recommended Usage (`siever-ci`)

**Recommended two-tier workflow:**
1. **Scheduled CI triage (automated watchdog via API or zero-key snapshot):** Copy [`skills/siever-ci/examples/siever-ci-audit.yml`](skills/siever-ci/examples/siever-ci-audit.yml) into `.github/workflows/` on a daily/weekly/monthly `schedule`. It collects microsecond-reconciled job/step timings with zero API keys, and when `OPENAI_API_KEY` (including OpenAI-compatible `OPENAI_BASE_URL` such as DeepSeek, Ark, OpenRouter, Gemini, or vLLM) or `ANTHROPIC_API_KEY` is configured, runs a single read-only [`ci_report.py`](skills/siever-ci/scripts/ci_report.py) call to produce a concise digest. By default `ci_report.py` sends the snapshot (including matched test-smell lines), `.github/workflows/*.yml`, recent Git history, and PR metadata to the configured LLM; `--include-test-snippets` opts in to additionally attaching up to 5 bounded (±25-line) test code snippets around top smells. (`--offline` skips `gh` GitHub API lookups only; it does not block the LLM API call unless `--dry-run` is set.)
2. **Deep investigation & PR execution (local coding agent):** When the scheduled digest flags real workflow waste, a suspected fake-green test, or a core hotspot, run `siever-ci` in Claude Code, Codex, Cursor, or Antigravity to trace full call chains, prove gaps with 3× Red-Green checks (or hand off E2E to [SurfaceLoom](https://github.com/LeonEvo1103/surfaceloom) / Playwright), and split fixes into clean workflow-only and test-only PRs.

Install both skills (`siever-ci` and `siever-pin`) for interactive local use:

```bash
npx skills add LeonEvo1103/siever
```

- **Use `siever-ci`** when you want objective GitHub Actions runtime data (actual API job names, step durations, `actionlint`/`zizmor`, test smells) fed into your agent or periodic CI digest.
- **Use `siever-pin` (in a fresh session)** when you have a must-not-break 1-sentence invariant and want independent proof that the current code matches it, minimal faults turn the test red, and **required CI** actually executes it.

Or run the read-only snapshot directly with your preferred window (`--days 1` daily, `--days 7` weekly, `--days 30` monthly; add `--offline` for static-only audits):

```bash
python3 skills/siever-ci/scripts/ci_snapshot.py --repo-dir /path/to/repo --days 7 --out /tmp/ci_snapshot.json
# Optional single-call API digest (add --include-test-snippets to opt in to bounded test context):
python3 skills/siever-ci/scripts/ci_report.py --snapshot /tmp/ci_snapshot.json --repo-dir /path/to/repo --include-test-snippets
```

`ci_snapshot.py` outputs raw workflow/job/step timings (reconciled in integer microseconds, with explicit truncation/failure states and optional `actionlint`) so your LLM can attribute CI time across `e2e`, `integration`, `unit`, `build_release`, `static_policy`, and `other` without brittle E2E regexes or hallucinated totals.

## Thin MCP Server (3 Tools, Zero Dependencies)

Run `siever` directly as a stdio MCP server in Claude Code, Codex, or Cursor:

```json
{
  "mcpServers": {
    "siever": {
      "command": "python3",
      "args": ["/path/to/siever/mcp/siever_mcp.py"]
    }
  }
}
```

| Tool | Read-Only | What it wraps |
| --- | --- | --- |
| `siever_ci_snapshot` | Yes | `skills/siever-ci/scripts/ci_snapshot.py` — objective GitHub Actions job/step timing + static workflow/test smells |
| `siever_prove_gap` | No (runs build/tests in disposable worktrees) | `siever challenge --prove --format json` — 3× Red-Green regression gap proofs on trusted files |
| `siever_audit_diff` | No (runs build/tests in disposable worktrees) | `siever diff --prove --format json` — diff-scoped 3× Red-Green mutation proofs on `base...head` |

## How `siever` compares to adjacent tools

| Tool | Primary strength | Where `siever` differs |
| --- | --- | --- |
| **Gremlins** (`go` syntax mutator) | Exhaustive deterministic Go AST/syntax mutation scanning | `siever` adds a 3× Red-Green `--prove` test-patch gate; in Experiment B they had **0 / 22 overlap** (complementary, not replacements) |
| **actionlint / zizmor** | Authoritative static YAML syntax, expression, SHA-pinning & Actions security linting | `siever-ci` invokes both automatically when installed (offline JSON, severity-capped) instead of reinventing them, and pairs them with live step-timing attribution + fake-green test triage |
| **Datadog CI Visibility** | Continuous SaaS dashboards, billing analytics, and flaky-test tracking | `siever-ci` is zero-SaaS, local/Actions-native, and inspects whether passing tests actually protect business invariants (fake-green detection) |
| **[SurfaceLoom](https://github.com/LeonEvo1103/surfaceloom)** | Deterministic E2E verification for AI agents across browser & native desktop (UI + tool ledger + independent side-effect probe) | `siever-ci` audits repository-wide CI & unit/integration trustworthiness and hands off agent/UI side-effect E2E gaps to SurfaceLoom |

## Empirical Benchmark Summary (Experiments B–E)

| Experiment | Scope | Headline Measured Result |
| --- | --- | --- |
| **B** | 5 unseen Go repos (`siever` ×3 vs `gremlins + LLM`) | `gremlins + LLM` led `12 vs 8` proven (`9 vs 6` Grade A) on 4 completed repos with `0 / 22` overlap; `siever` finished `doublestar` in 129s where `gremlins` timed out at 600s |
| **C** | 30 merged Go PRs (15 AI-tagged, 15 human, 8 repos) | Direct PR review → `--prove` produced `47` proven (`29` Grade A) vs `siever` `29` (`17` Grade A) and `gremlins` `13` (`7` Grade A); AI vs human difference lacked power (`n = 15`, `p = 1.0`) |
| **D** | 57 new tests across 30 PRs (mechanical "water test" audit) | ~`81%` false alarms (`17 / 21`) — confirmed why `siever-ci` never auto-deletes unit tests |
| **E** | 12 historical Go bug fixes across 7 repos (preregistered 10% stop line) | **1 / 12 (`8.33%`)** strict mechanical hit rate (`40` proven patches total), and the single hit (`E02`) cemented the buggy behavior → triggered STOP on standalone CLI |

## FAQ & Key Takeaways

**Does LLM mutation testing catch new bugs in pull requests?**
Not reliably when gated on passing the current PR code. Because a green-on-HEAD proof treats the PR as ground truth, it locks existing branches instead of questioning missing guards (`defer Unlock()`, negative-timeout checks, `TLSConfig.Clone()`, case-insensitive header parsing). See [POSTMORTEM.md](POSTMORTEM.md) for full data from 30 merged PRs and 12 historical bug replays.

**How does `siever` relate to [SurfaceLoom](https://github.com/LeonEvo1103/surfaceloom)?**
`siever-ci` audits repository-wide GitHub Actions waste, fake-green unit/integration tests, and workflow hygiene on any repo. When an audit surfaces an AI-agent UI, approval, cancellation, or external side-effect gap that unit tests cannot guard, `siever-ci` hands off E2E verification to [SurfaceLoom](https://github.com/LeonEvo1103/surfaceloom) (`surfaceloom-verify` / `surfaceloom-review`).

**Will `siever-ci` automatically delete "useless" unit tests?**
No. Experiment D showed that mechanical "water test" deletion heuristics produce ~81% false alarms (`17 / 21`). `siever-ci` only removes waste at the `.github/workflows/` layer and reports suspected dead or fake-green tests with `file:line` for human sign-off.

## Frozen CLI reference (`v0.2`)

Use the frozen Go CLI below only to check regression coverage for behavior you already trust, and always review expected behavior before accepting any generated test.

Find gaps in a test suite by introducing small business-logic changes in disposable
Git worktrees. The skeptic reviews surviving changes for equivalence and
suggests an input and assertion for each gap. For Go, `--prove` can verify a
regression test and return a patch you can apply.

## Build and run

Requires Go 1.25+, Git and the target project's test runner. The CLI uses only
the Go standard library.

```sh
CGO_ENABLED=0 go build ./cmd/siever
go vet ./...
CGO_ENABLED=0 go test -v ./...
go test -race ./...
./siever version
./siever doctor --repo /path/to/project

./siever challenge --repo /path/to/project --provider codex --target ./pkg
./siever challenge --files prices.go,fees.go --count 4 --format json --out report.json
./siever diff --base main --head HEAD --provider claude --format markdown
./siever challenge --files fees.go --prove --lang zh --format markdown
./siever challenge --deps link --test-cmd 'npx jest --runInBand'
./siever challenge --provider mock --test-cmd 'pytest -q' --no-filter
```

Run `siever challenge --help` or `siever diff --help` for all flags.
Paths are relative to the repository root. Challenge reads committed `HEAD`.
Diff checks out `--head` and limits replacements to changed lines in
`--base...--head`. Local edits and untracked files are excluded. Without
`--files`, siever selects up to `--max-files` (6) large non-test source files
under `--target`. It requests 8 mutations by default, with 2 concurrent workers.

In diff mode the model sees the enclosing Go function, or 20 lines on either
side for other languages and edits outside functions. Only the changed lines
in one hunk can be mutated. A larger verbatim snippet may supply unchanged
context. The generator and skeptic also see tracked companion tests ranked by
filename, references and directory. Limits are two test files per source,
4 KiB per test excerpt and 16 KiB total. `--lang en` (default) or `--lang zh`
sets the requested prose language and report headings. Status codes and JSON
keys stay constant.

## Baseline and isolation

The baseline runs in a fresh detached checkout before any model call. A failed
suite stops the run. A recognized suite with no passing tests, including an
all-skipped run, stops with `BASELINE_ZERO_TESTS`.

- A direct `go test` command keeps package targets and filters. The baseline uses
  `-json -count=1 -coverpkg=./...` and a temporary coverage profile. It counts
  passing named events, including subtests. A compile precheck runs before each
  mutation test (default `go test -run=^$ ./...` in Go modules).
- `cargo test` sums passing unit, integration and doc tests. Jest uses its
  `Tests:` summary, including when run through `npm test`. pytest uses its
  summary and treats exit code 5 as an empty suite.
- Override detection with `--test-cmd` and `--build-cmd`. Unrecognized runners
  produce a warning and `baseline_tests_run: null`. Use a direct Go command
  for coverage and proof. Compound shell scripts are custom commands.

Each applied mutation gets its own detached worktree. `--deps none` is the
default. `--deps link` links existing top-level `node_modules` and `.venv`
directories from the original checkout when their resolved targets are inside
the repository. Existing worktree entries are preserved. Links are removed
before cleanup. **Those dependency directories are shared and writable.**

The automatic timeout is the larger of 30 seconds and five times baseline
duration. The baseline has a 10-minute default limit. An explicit `--timeout 2m`
applies separately to the baseline, build and test commands.

## Proving a gap

With `--prove` each remaining Go survivor gets one proposed test patch in a
repo-relative `*_test.go` file. The proposal can edit an existing assertion,
append a new `TestXxx` function, or create a new file. Traversal, symlinks,
removing existing tests, adding skips, and edits to production files are
rejected. Two fresh checkouts verify the same test against the pinned head,
running each phase `--prove-runs` times (default `3`) to reject flaky tests.

1. **Green** requires a clean build and all `--prove-runs` runs passing with
   a pass event for the targeted test in its package.
2. **Red** requires a clean build with the mutation and all `--prove-runs` runs
   failing with a fail event for that same test. A skipped, filtered, flaky, or
   uncompilable test cannot prove a gap.

A verified finding has `proof.status` set to `PROVEN`. Its `proof.diff` contains
only the test patch. Review it and apply it against the reported revision.
For example, with `jq` installed, extract the first verified patch.

```sh
./siever challenge --prove --format json --out report.json
jq -ej 'first(.results[] | select(.proof.status == "PROVEN") | .proof.diff)' report.json > test.patch
git apply --check test.patch && git apply test.patch
```

A rejected proposal or failed check yields `proof.status` of `REJECTED`.
Unsupported languages, unavailable generation and timeouts yield
`INCONCLUSIVE`. Neither changes the mutation outcome.

## Providers

`doctor` checks configuration without contacting any model. Automatic selection
uses the first configured provider in this order.

| Provider | Configuration |
| --- | --- |
| openai | `OPENAI_API_KEY` |
| anthropic | `ANTHROPIC_API_KEY` |
| deepseek | `DEEPSEEK_API_KEY` |
| openrouter | `OPENROUTER_API_KEY` |
| codex | Signed-in `codex` on PATH, read-only, ephemeral |
| claude | Signed-in `claude` on PATH, print mode |
| ollama | Local CLI, `OLLAMA_HOST` or `OLLAMA_BASE_URL`. Default model `qwen2.5-coder:7b` |

Override the model with `--model`. Codex and OpenAI accept `--reasoning` values
`low`, `medium`, `high` and `xhigh`. Codex defaults to `medium`. HTTP endpoints
support `<PROVIDER>_BASE_URL` such as `OPENAI_BASE_URL=http://localhost:8000/v1`.

Use `--provider mock` explicitly for deterministic offline smoke tests.
`SIEVER_MOCK_FILE` can point to a JSON object containing a `mutants` array and
optional `reviews` array matching the [generation](internal/mutant/schema.json)
and [review](internal/filter/schema.json) schemas. Review IDs start at 1 and
refer to the original generation order. An optional `proof` object follows
the [test patch schema](internal/proof/schema.json) and is replayed for each
Go survivor when `--prove` is enabled.

**Privacy and isolation** — Source and test excerpts, surviving diffs and review
context go to the chosen provider. Build and test commands execute generated code with your
environment and permissions. Use a disposable environment without sensitive credentials
for untrusted code. Worktrees isolate checkout files only.

## Reading the report

Findings appear in priority order, with proven gaps first, other survivors
second and all other outcomes last. IDs preserve generation order across
formats. `summary.proven` is a subset of `summary.survived`. JSON includes
`model`, `reasoning`, `lang`, `baseline_tests_run`, total `duration_ms` and
`usage` (input and output tokens summed across calls when reported, otherwise
`null`). An empty model or effort means the provider chooses its default.

- `KILLED` means the test command failed after any precheck. `TIMEOUT` counts as caught.
- `SURVIVED` means tests passed. Inspect the suggested test before accepting the finding.
- `EQUIVALENT` shows the skeptic's reasoning and is excluded. `--no-filter` retains all survivors.
- `UNCOVERED` means all Go coverage blocks overlapping the actual edit had
  zero hits. With no overlapping blocks the mutation proceeds normally.
- `UNCOMPILED` means `go list` omitted the Go file or a direct Rust
  `#[cfg(feature = "...")]` block lacks the feature in both commands. This
  check reads explicit feature flags and does not resolve Cargo defaults.
- `REJECTED` means the edit added a guard branch or a suspected test exemption.
  These three outcomes skip execution, review and proof.
- `COMPILE_ERROR` includes failed or timed-out prechecks. `APPLY_ERROR` includes
  missing, ambiguous or out-of-scope edits and displays only the proposed snippet.

Score = 100 × (killed + timeout) / (killed + timeout + survived).
No valid results yields `N/A` (JSON `null`). A completed run exits 0 even with
survivors. Use `--format json` and inspect `summary.survived` for a CI policy.

[MIT License](LICENSE)
