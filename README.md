# siever v0.1

Find gaps in a test suite by introducing small business-logic changes in disposable
Git worktrees. Each result includes a diff. A second model pass reviews survivors
for equivalence and suggests an input and assertion for each remaining gap.

## Build and run

Requires Go 1.25+, Git and the target project's test runner. The CLI uses only
the Go standard library.

```sh
CGO_ENABLED=0 go build ./cmd/siever
CGO_ENABLED=0 go test -v ./...
./siever version
./siever doctor --repo /path/to/project

./siever challenge --repo /path/to/project --provider codex --target ./pkg
./siever challenge --files prices.go,fees.go --count 4 --format json --out report.json
./siever diff --base main --head HEAD --provider claude --format markdown
./siever challenge --provider mock --test-cmd 'pytest -q' --no-filter
```

Run `siever challenge --help` or `siever diff --help` for all flags.
Paths are relative to the repository root. Challenge reads committed `HEAD`.
Diff checks out `--head` and limits replacements to changed lines in
`--base...--head`. Local edits and untracked files are excluded. Without
`--files`, siever selects up to `--max-files` (6) large non-test source files
under `--target`. It requests 8 mutations by default, with 2 concurrent workers.

The baseline and each applied patch get separate detached checkouts. A failing
baseline stops the run before generation. Test detection supports `go test ./...`,
`pytest`, `cargo test` and `npm test`. Go modules automatically run
`go test -run=^$ ./...` before testing each mutant, including dependent packages.
Simple scoped commands such as `go test ./pkg/...` keep their package scope for the precheck.
Use `--test-cmd` and `--build-cmd` for project-specific commands. Prepare any
required dependencies in the checkout or as part of those commands.
The automatic timeout is the larger of 30 seconds and five times baseline
duration. The baseline itself has a 10-minute default limit. An explicit
`--timeout 2m` applies separately to the baseline, build and test commands.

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
refer to the original generation order.

**Privacy and isolation** — Selected code and surviving diffs go to the chosen
provider. Build and test commands execute generated code with your environment
and permissions. Use a disposable environment without sensitive credentials
for untrusted code. Worktrees isolate checkout files only.

## Reading the report

- `KILLED` means the test command failed after any precheck. `TIMEOUT` counts as caught.
- `SURVIVED` means tests passed. Inspect the suggested test before accepting the finding.
- `EQUIVALENT` shows the skeptic's reasoning and is excluded. `--no-filter` retains all survivors.
- `COMPILE_ERROR` includes failed or timed-out prechecks. `APPLY_ERROR` includes
  missing, ambiguous or out-of-scope edits and displays only the proposed snippet.

Score = 100 × (killed + timeout) / (killed + timeout + survived).
No valid results yields `N/A` (JSON `null`). A completed run exits 0 even with
survivors. Use `--format json` and inspect `summary.survived` for a CI policy.

[MIT License](LICENSE)
