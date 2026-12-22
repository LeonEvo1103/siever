> **Historical design document.** Later experiments led us to reject the original “AI-Test Lie Detector” positioning. See the [post-mortem](POSTMORTEM.md).

# siever v0.2 Execution Spec (Pure Go Stdlib, CGO_ENABLED=0)

Synthesized from two architecture reviews. Keep **zero external Go dependencies** and `CGO_ENABLED=0`.

## 1. Zero-Test Baseline Gate (`internal/process`, `internal/runner`)
- Add streaming `process.Observe` that consumes full stdout/stderr (no 4 KiB truncation) while keeping a diagnostic tail.
- Parse test execution count from baseline output (`baseline_tests_run *int` in report):
  - **Go**: run baseline with `go test -json -count=1` (preserving user target args); count events with `Test != "" && Action == "pass"` (ignore package-level events).
  - **Rust**: sum all `test result: ok. N passed` across unit/integration/doctests.
  - **Jest**: parse `Tests: ... N passed` / `No tests found`.
  - **pytest**: exit code 5 or `0 passed` / `no tests ran`.
- If a recognized runner completes with **0 passed tests** (or all skipped), fail fast BEFORE any LLM call with a clear `BASELINE_ZERO_TESTS` error. Unknown custom commands leave `baseline_tests_run = nil` and warn.

## 2. Go Coverage & Uncompiled Gate (`internal/runner`, `internal/mutant`)
- For Go repos (when using default Go runner or `go test` test-cmd), baseline also runs with `-coverpkg=./... -coverprofile=<tmp>/cover.out`, parsed in pure Go (`bufio.Scanner` + `go list -json` mapping `ImportPath -> repo-relative path`).
- `Source.Replace` must return the exact mutated line span (`StartLine`, `EndLine`) after trimming shared prefix/suffix lines (never rely on `LineHint`).
- Classify outcomes cleanly (`Outcome` constants):
  - `KILLED`, `TIMEOUT`, `SURVIVED`, `EQUIVALENT`, `COMPILE_ERROR`, `APPLY_ERROR`
  - **NEW `UNCOVERED`**: Go coverage shows all blocks overlapping the mutated span had `Count == 0` in baseline (excluded from score, skipped by Skeptic & `--prove`).
  - **NEW `UNCOMPILED`**: Go file excluded by build tags (`go list` omits it) OR Rust file mutated inside an inactive `#[cfg(feature = "...")]` block when feature is not enabled in `--test-cmd`/`--build-cmd` (excluded from score, skipped by Skeptic & `--prove`).
  - **NEW `REJECTED`**: rejected by deterministic anti-gaming gate before execution (excluded from score).
- Update `TestGoChallenge` / integration tests to reflect `UNCOVERED` properly (ensuring `Fee` has a baseline test or asserting `UNCOVERED` explicitly).

## 3. Diff Enclosing-Function Context (`internal/mutant/prompt.go`, `source.go`)
- Extend `mutant.Excerpt`:
  ```go
  type Excerpt struct {
      File    string   `json:"file"`
      First   int      `json:"first_line"`
      Code    string   `json:"code"`
      Changed [][2]int `json:"changed_lines"` // nil/null in challenge mode
  }
  ```
- In `diff` mode:
  - **Go**: parse with `go/parser` + `ast.Inspect`, expand each changed hunk to its full enclosing `FuncDecl` (using `fset.PositionFor(pos, false)` physical line numbers). Fall back to ±20 lines for non-func edits or parse errors.
  - **Non-Go**: expand ±20 lines around each changed hunk.
  - Merge overlapping context windows while keeping exact allowed `changed_lines` ranges. `Source.Replace` continues enforcing that the actual mutated lines stay strictly inside `Changed`.

## 4. Test-Aware Generation + Deterministic Anti-Gaming (`internal/mutant`)
- Auto-discover companion test files from tracked HEAD files (`*_test.go`, `*.test.js/ts`, `tests/*.rs`, `test_*.py`): prioritize same-stem test file, files referencing target symbols/basename, then same-dir tests.
- Cap at max 2 test files per source file, 4 KiB per test excerpt, 16 KiB total across `Input.Tests []Excerpt`. Pass `Tests` to both Mutator and Skeptic!
- Add strict anti-gaming prompt rules: *"Tests are read-only evidence of covered behavior. Propose realistic developer mistakes affecting a general input class. NEVER add artificial exemptions, fixture-specific constants, or extra guard predicates solely to avoid failing an existing test (e.g. `&& n == 0`, `&& req.Method != http.MethodPost`)."*
- Add deterministic anti-gaming check (`internal/mutant/antigame.go`) run after `Replace` and before worktree execution:
  - For Go (`go/parser` + `go/ast`): reject if mutant adds brand-new `&&`/`||` operands with a new comparison/literal exemption that didn't exist in original, or adds a brand-new `if` statement/guard branch (`REJECTED` with clear reason). Keep real mutations (`<=` -> `<`, `||` -> `&&`, statement deletion, value/var swap, `> 0` -> `> 1`, `return err` -> `return nil`) allowed!
  - For non-Go: token-level check rejecting newly introduced `&&`/`||` guard clauses containing literal/method/char exemptions (`&& !...starts_with`, `&& ... != ...`).

## 5. `--prove` Automated Red-Green Test Proof (`internal/proof`, `internal/runner`)
- New CLI flag `--prove` (default `false`). When enabled, runs after Skeptic on remaining non-equivalent `SURVIVED` mutants (Go repositories first; non-Go marks `INCONCLUSIVE: unsupported language for auto-prove`).
- New package `internal/proof`:
  - Strict OpenAI JSON schema (`additionalProperties: false`, all properties in `required`):
    `{ "op": "append" | "create", "file": "<repo-relative *_test.go>", "code": "<Go test code>" }`
  - Enforce strict whitelist: `file` must be repo-local, end in `_test.go`, no path traversal, no symlinks, never modify production source files.
  - Verify in two clean isolated worktrees:
    1. **Green**: `HEAD + test_patch` → compile check passes + test command passes + baseline/new test executes (check `-json` event for the added test function name passing!).
    2. **Red**: `HEAD + mutant + test_patch` → compile check passes (must NOT be `COMPILE_ERROR`!) + test command FAILS (specifically the added test fails!).
  - Export clean applicable unified diff (`git add -N` for new file, then `git diff`) stored on `Result.Proof = &Proof{Status: "PROVEN"|"REJECTED"|"INCONCLUSIVE", Diff: ..., Detail: ...}`.

## 6. Worktree Deps, Language, Observability & Dogfood Fix
- New CLI flag `--deps none|link` (default `none`): when `link`, safely symlinks existing top-level `node_modules` or `.venv` into detached worktrees (verified inside repo root, unlinked before cleanup).
- New CLI flag `--lang en|zh` (default `en`): enforced in Mutator, Skeptic, Prover prompts AND terminal/markdown report headings!
- Report observability: add `model`, `reasoning`, `lang`, `baseline_tests_run *int`, `duration_ms`, `usage *Usage` (input/output tokens when available) to JSON report.
- Report layout: order findings **PROVEN → SURVIVED → other**, highlight trigger + unified diff + ready-to-apply `test_patch` diff, move raw mutation score percentage to footer/metadata.
- Fix dogfood test gap: add upper-boundary test for `internal/mutant/patch.go:37` (`locate("X"+strings.Repeat("\n",21)+"X", "X", 11)`).
- Bump version to `v0.2.0` and update `README.md`.
- Verify: `CGO_ENABLED=0 go build ./cmd/siever`, `go vet ./...`, `CGO_ENABLED=0 go test -v ./...`, `go test -race ./...`.
