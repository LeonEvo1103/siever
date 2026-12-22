# Case Study: Exposing an Early-Exit Fake-Green Polling Test

This sanitized, self-contained Go example illustrates the highest-signal class of failure found by `siever-ci`: **a passing integration test whose assertion logic guarantees it can never fail when the production invariant it claims to guard is broken.**

## The Business Invariant

`Poller.RunOnce` runs a two-phase poll cycle:
1. **Phase 1 (`state=open`)**: enqueues a review task for each open PR head SHA.
2. **Phase 2 (`state=merged`)**: fetches merged PRs and **must skip** any `(PRNumber, HeadSHA)` already enqueued in phase 1 so a single PR never spawns duplicate tasks.

## Why the Original Test Is a Fake Green

`TestFakeGreen_EarlyBreakOnFirstTask` polls the store in a loop and exits as soon as `len(tasks) == 1`:

```go
for time.Now().Before(deadline) {
    if len(store.List()) == 1 {
        break // exits right after phase 1, before phase 2 (merged) finishes!
    }
    time.Sleep(5 * time.Millisecond)
}
```

Because phase 1 enqueues the first task before phase 2 finishes, the loop terminates and passes **even if the merged-phase deduplication check is deleted completely**.

## The Hardened Test

`TestHardened_WaitsForFullCycleAndVerifiesDedup` removes the race by waiting deterministically on a cycle-completion barrier (`OnCycleDone` channel) covering **both** phases, then asserts `len(tasks) == 1` and checks the exact task metadata.

## Verified 3× Red-Green Fault-Injection Proof

Injected fault in an isolated temporary copy of `poller.go`: delete the 3-line merged-phase guard `if p.Store.HasHead(pr.Number, pr.HeadSHA) { continue }`.

| Test (`go test -race -count=1`) | Clean Code (3×) | Fault Injected (3×) | Verdict |
|---|---:|---:|---|
| `TestFakeGreen_EarlyBreakOnFirstTask` | PASS, PASS, PASS | **PASS, PASS, PASS** | **Fake green** (blind to duplicate tasks) |
| `TestHardened_WaitsForFullCycleAndVerifiesDedup` | PASS, PASS, PASS | **FAIL, FAIL, FAIL** | **Real regression gate** (`got 2: [open, merged]`) |

## Reproduce Locally

```bash
# 1. Clean baseline (3x Green)
for i in 1 2 3; do go test -race -count=1 -v ./examples/fake-green-poll-dedup; done

# 2. Fault injection in a disposable temp copy (3x Proof)
# Delete the `if p.Store.HasHead(...) { continue }` block in poller.go inside a temp copy
# and run both tests 3 times with `go test -race -count=1`.
```
