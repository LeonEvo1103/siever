# Experiment C Preregistration: AI-Assisted vs Human Go PRs (3-Arm Evaluation)

**Locked and pushed BEFORE running any arm on any PR. Zero changes to the PR dataset, selection rules, arms, metrics, falsification criteria, or `siever` binary (`3719d20` / core `983a1ef`) during Experiment C.**

> **Local-only rule**: All runs execute strictly on local git clones. Zero comments, issues, or interactions will ever be posted on any upstream PR.

## 1. Deterministic Dataset Selection Rule (Zero Cherry-Picking)

1. **Repository Pool**: GitHub top starred non-archived Go repositories (`language:go archived:false`, sorted strictly by GitHub stars descending) filtered to pure-Go repositories with root `go.mod` and `>= 1` merged AI-labeled PR (`merged_at >= 2025-06-01`). Scanned strictly in star-descending order (ranks 1–120), capping at **3 pairs per repository** until reaching **15 pairs (30 PRs)**.
2. **PR Eligibility (Identical for AI and Human)**:
   - Merged PR with `merged_at >= 2025-06-01` and non-empty `merge_commit_sha` (`eval_base = merge_commit_sha^1`, `eval_head = merge_commit_sha`).
   - Modifies `1–5` non-test, non-generated `.go` files (excluding `vendor/`, `*_test.go`, `*.pb.go`, `*_gen.go`, `*_string.go`, `zz_generated*`) across `<= 3` Go packages AND `>= 1` `*_test.go` file.
   - Total changed lines (`additions + deletions`) across eligible non-test `.go` files in `[15, 300]`.
   - Local clean baseline check on `eval_head`: `go test -json -count=1 <changed_pkgs>` exits `0`, runs `>= 1` passing test, and finishes in `<= 30s`.
3. **AI-Assisted Label (Strict Regex)**: Explicit AI attribution in PR title, PR body, author login (`copilot-swe-agent[bot]` / `devin-ai-integration[bot]`), or commit messages (`Generated with Claude Code`, `Co-Authored-By: Claude/Copilot/Codex/OpenAI/Cursor/Devin/Gemini`, `claude-code`, `openai-codex`, `ai-assisted`, etc.). Evaluated in `merged_at` descending order.
4. **Same-Repo Size-Matched Human Control**: From the **exact same repository**, recent merged PRs with **zero** AI markers in title/body/author/commits (and non-bot author), passing identical eligibility checks with non-test Go lines within `[0.5×, 2.0×]` of the paired AI PR; matched greedily by minimum `|human_prod_lines - ai_prod_lines|` (tie-break by PR number).
5. Full audit trail of every scanned and excluded candidate PR is preserved in [`collection_log.json`](collection_log.json).

## 2. Locked Dataset Summary (`pr_manifest.json`, 15 Pairs = 30 PRs across 8 Repos)

- Repositories: `gohugoio/hugo` (1 pair), `traefik/traefik` (2), `cli/cli` (1), `XTLS/Xray-core` (1), `gofiber/fiber` (3), `github/github-mcp-server` (2), `labstack/echo` (3), `d2lang/d2` (2).
- AI non-test Go lines: median `51`, mean `81.7`, range `17–262` (12 Claude Code/Opus, 3 Copilot).
- Human non-test Go lines: median `41`, mean `65.7`, range `15–256`.

## 3. Three Arms (Identical Budget, Model, and Red-Green Proof Gate)

Shared across all 3 arms:
- **`K = 4`** max findings per PR
- **Wall-clock cap = `420s`** (7 minutes) per PR per arm
- **Concurrency = `2`** workers
- **Model & Reasoning**: `codex` / `gpt-6.3-astra` / `high` for every LLM call
- **Mandatory Verification Gate** for EVERY reported finding on ALL 3 arms:
  1. Mutation modifies only PR-changed non-test `.go` files and compiles cleanly;
  2. **Standalone survivor check**: `eval_head + mutant` alone passes `<test_cmd>` (`go test -count=1`) cleanly (proving existing PR tests miss it);
  3. **3× Green + 3× Red anti-flaky proof**: via identical `siever/internal/proof` (`edit`/`append`/`create`, `*_test.go` AST whitelist, `ProveRuns = 3`).
- **Intra-arm same-gap deduplication**: Multiple findings pointing to the same underlying missing behavior within one PR+arm count as 1 unique gap.

Arms:
1. **Arm 1 — `siever diff --prove`**: Frozen `siever` binary (`3719d20`):
   `siever diff --repo <dir> --base <eval_base> --head <eval_head> --files <prod_files> --test-cmd "<test_cmd>" --count 4 --concurrency 2 --provider codex --model gpt-6.3-astra --reasoning high --prove --prove-runs 3 --format json`
2. **Arm 2 — `direct_review`**: Same model directly reviews the exact PR diff + enclosing Go functions + companion `*_test.go` excerpts in one pass to list up to `K = 4` missing-test gaps (each anchored to a concrete minimal regression on the PR's changed lines), then every candidate runs through the identical standalone-survivor check + `internal/proof` (`ProveRuns = 3`).
3. **Arm 3 — `gremlins --diff + LLM`**: `gremlins unleash <pkgs> --diff <eval_base> --workers 2` scoped to the PR's changed `prod_files` → same model selects up to `K = 4` non-equivalent, distinct `LIVED` mutants → identical standalone-survivor check + `internal/proof` (`ProveRuns = 3`).

## 4. Primary Metric & Cold-Start Blind Grading

- All `PROVEN` mutation diffs from all 3 arms across all 30 PRs are pooled, stripped of arm identity, AI/Human label, PR author/title, and proof metadata, randomly shuffled, and graded cold-start (`A` = high-value real behavioral/correctness/security gap, `B` = minor/narrow edge case, `C` = equivalent/noise).
- **Primary Metric**: `proven_grade_A_pr_rate` = fraction of PRs with **≥ 1 PROVEN Grade-A gap**, reported **separately for AI PRs (n=15) and Human PRs (n=15)** for all 3 arms.
- **Secondary Metrics**: total unique proven Grade-A gaps, total proven gaps, cross-arm overlap, wall-clock duration, input/output tokens, and timeout/error rates.

## 5. Pre-Registered Falsification Criteria (When Positioning Is Falsified)

1. **H1 (`siever diff --prove` beats direct same-model PR review) is FALSIFIED if**:
   - On the 30 PRs overall, `siever` has `proven_grade_A_pr_rate <= direct_review`'s `proven_grade_A_pr_rate`, **OR** `siever` yields fewer or equal total unique proven Grade-A gaps than `direct_review`.
2. **H2 ("AI fake-test detector": AI PRs have meaningfully more missed high-value test gaps than comparable Human PRs) is FALSIFIED if**:
   - On `siever diff --prove`, `AI proven_grade_A_pr_rate <= Human proven_grade_A_pr_rate` **OR** `AI rate - Human rate < 10 percentage points` (i.e. fewer than +2 PRs out of 15 more on AI than Human).
3. **H3 (`siever diff --prove` adds clear value over `gremlins --diff + LLM` on PR diffs) is FALSIFIED if**:
   - `siever` achieves lower `proven_grade_A_pr_rate` than `gremlins --diff + LLM` **AND** `>= 70%` of `siever`'s proven Grade-A gaps are already covered by `gremlins --diff + LLM`.
