# Why we froze the siever CLI at v0.2

In a replay of 12 historical Go bugs, two generated tests responded to the
real fix. Both came from **the same case**. Both passed on the bug and
failed on the fix. In an earlier experiment, the model had awarded its
highest grade to two tests enforcing that same incorrect behavior.

The combined strict hit rate of **1/12 (8.33%)** fell below our
[preregistered 10% stop line](experiments/2026-12-21-bench-e-bug-replay/PREREGISTRATION.md).
We stopped work on v0.3. That was a project decision based on this sample.
Twelve cases cannot establish the general effectiveness of mutation testing.

## What a proof establishes

`siever` proposes small changes to business logic in disposable Git worktrees.
For a change that survives the existing suite, `--prove` tries to generate a
test that passes three times on the current code and fails three times on
the mutation. This checks whether the test can distinguish two behaviors.
Deciding which behavior is correct requires a separate source of evidence.

## Experiment B — Which generator found more gaps?

On the four repositories where `gremlins` finished within 600 seconds,
the same model selecting from its survivors produced 12 proven patches
(9 Grade A), compared with 8 (6 Grade A) from the first `siever` run.
The [corrected results](experiments/2026-12-20-bench-b-gremlins-llm/README.md)
exclude a false survivor in `semver`. On the fifth repository, `doublestar`,
`siever` finished in 128.6 seconds. Nine preliminary `LIVED` results from
`gremlins` went uncounted when it timed out. Among the 22 findings across all five repositories,
none appeared in both arms.

## Experiment C — Three ways to propose mutations on 30 merged PRs

We compared 15 AI-tagged PRs with 15 size-matched controls from the same
repositories. All arms used a budget of four candidates, a 420-second
overall cap and three runs per proof phase. The direct arm used a short
full-diff mutation proposal prompt. It still needed a generated test patch.

| Proposal source | Proven patches | Grade A | PRs with at least one A |
|---|---:|---:|---:|
| `siever diff` | 29 | 17 | 13/30 |
| Direct full-diff review | 47 | 29 | 17/30 |
| `gremlins --diff` with model selection | 13 | 7 | 6/30 |

The arms shared test patch generation and application in
[`internal/proof`](internal/proof/). The [CLI runner](internal/runner/run.go)
uses a configurable step timeout that defaults to the greater of 30 seconds
and five times the baseline duration. The other arms used a
[separate harness](experiments/2026-12-20-bench-c-ai-vs-human-prs/tools/benchc/verify.go)
with 60-second build and test limits. Those differences can affect completion.

The model also assigned the blind grades. We have no maintainer verdict for
these 89 patches. The direct arm led on raw counts, but the paired PR-level
difference was inconclusive (McNemar p ≈ 0.34). The CLI found Grade A gaps
in 6/15 AI-tagged PRs and 7/15 controls. The groups were small and a missing
AI tag cannot establish human-only authorship. We dropped the “AI-Test Lie
Detector” positioning. See the [scoreboard and limitations](experiments/2026-12-20-bench-c-ai-vs-human-prs/README.md).

## Experiment D — Can mechanical flags identify disposable tests?

Of 57 new tests, **24 failed to build on revert and 4 did not run**.
The other 29 split into 19 failures and 10 passes. A compatibility test
can legitimately pass both before and after a change.

The review exposed the flags to the grader and covered only the 22 flagged tests. After
correcting a coverage error in `P01_ai`, **17/21 = 80.95%** of the remaining
flags were false alarms. That fraction describes flagged tests only.
The [audit](experiments/2026-12-21-bench-d-test-audit/README.md) cannot
estimate how many weak tests the checks missed. Use a green revert as a
prompt for human review. Confirm the revert took effect and the intended
test ran before drawing conclusions. Never delete tests based on this signal.

## Experiment E — Replay against historical fixes

For each case we ran both proposal sources on the historical change without
supplying the later fix. We then applied the production fix alongside each
proven test patch. A strict hit required a successful build and a patched
test failing on the fix in all three runs. We counted each case once across
arms. The [replay records](experiments/2026-12-21-bench-e-bug-replay/ground_truth.json)
contain the exit codes and failed test names.

| Source | Patches built | Strict hits by patch | Strict hits by case | Cumulative task time |
|---|---:|---:|---:|---:|
| Direct | 25/25 | 1 | 1/12 | 58.8 min |
| `siever diff` | 15/15 | 1 | 1/12 | 38.2 min |
| Combined | 40/40 | 2 | 1/12 | 96.9 min |

The [task durations](experiments/2026-12-21-bench-e-bug-replay/analysis.json)
sum to 96.9 min before rounding the individual arms. Tasks ran concurrently.
Elapsed wall time was **~40.5 min** from the
[first recorded start](experiments/2026-12-21-bench-e-bug-replay/raw/direct/run_meta.json)
at 06:50:49 UTC to analysis completion at 07:31:17 UTC on 2026-12-21.

### The same bug earned two Grade A ratings

Traefik PR #12534 appears in C as `P02_human` and in E as `E02`.
Both point to `dc6d5453`, line 850 of `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`.
The [blind key](experiments/2026-12-20-bench-c-ai-vs-human-prs/blind/blind_key.json)
maps [C056](experiments/2026-12-20-bench-c-ai-vs-human-prs/raw/arm1_siever/P02_human.json)
and [C057](experiments/2026-12-20-bench-c-ai-vs-human-prs/raw/arm2_direct/P02_human.json)
to that line. [Both received Grade A](experiments/2026-12-20-bench-c-ai-vs-human-prs/blind/blind_grades.json).
Both asserted that a configured rewrite target should leave the router
without rewrite middleware when `UseRegex` was unset.

The [historical fix `1ee0c8b4`](experiments/2026-12-21-bench-e-bug-replay/bug_manifest.json)
removed that requirement. E independently generated
[`TestApplyRewriteTargetConfigurationWithoutUseRegex`](experiments/2026-12-21-bench-e-bug-replay/raw/siever/E02.json)
and [`TestRewriteTargetRequiresUseRegex`](experiments/2026-12-21-bench-e-bug-replay/raw/direct/E02.json).
Each failed **3/3** on the real fix. The replay used E's own patches.
It mechanically exposed the same incorrect expectation that C had rewarded
twice. Merging those assertions would have locked in the bug.

### Limits of the replay

The [case review](experiments/2026-12-21-bench-e-bug-replay/README.md)
reports that `git log -L` found a later edit to already buggy code in six
cases. Restricting the analysis to the other six gives 1/6, a post-hoc
subset. We kept the original denominator for the stop decision.
Several missed fixes added missing behavior, including an unlock in E06
and a TLS configuration clone in E10. Mutating nearby lines did little to
expose those omissions.

## What we kept

- The frozen v0.2 CLI can check regression coverage for trusted behavior.
  For a suspected new bug, first establish the expected behavior and write
  a reproducer that fails on the buggy revision.
- [siever-ci](skills/siever-ci/) combines sampled Actions timings, heuristic
  static hints and human review, with zero regex E2E classification.
- The [polling example](examples/fake-green-poll-dedup/) shows how a test
  can pass despite two distinct failures in the merged-PR phase.
