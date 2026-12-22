# siever · CLI frozen at v0.2

[Post-mortem](POSTMORTEM.md) · [Weekly CI audit](skills/siever-ci/) · [Fake-green example](examples/fake-green-poll-dedup/) · [Experiments](experiments/)

**Why we stopped** — Historical replay hit just 1 of 12 cases, below our
preregistered 10% threshold. Both tests that hit would have blocked the real fix.

Use the CLI below to check regression coverage for behavior you already trust.
Review the expected behavior before accepting any generated test.

## Frozen CLI reference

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
