# When the first task hides a broken poll cycle

`Poller.RunOnce` reads open PRs, then merged PRs. It should enqueue each
`(PR number, head SHA)` once. The mock returns #42/A as open, then both
#42/A and #43/B as merged. The expected queue is **#42/A open, #43/B merged**.

`TestFakeGreen_EarlyBreakOnFirstTask` reproduces a poll that stops checking
after the first task appears. The server signals receipt of the merged
request and waits on `mergedRelease`. The test checks the queue length
while that response is blocked, then releases the handler and joins the
worker. It never checks the final queue. No sleep or scheduler luck is involved.

`TestHardened_WaitsForFullCycleAndVerifiesDedup` waits for `RunOnce` to
return successfully, verifies the merged endpoint was called and compares
the entire ordered queue. The second PR catches an implementation that
fetches merged PRs and ignores all of them.

## Measured results

Each row used three separate `go test -race -count=1 -v .` invocations
in a temporary copy. Both faults start from the clean source.

| Source | Early check | Hardened check | Final queue observed by hardened test |
|---|---|---|---|
| Clean | 3/3 pass | 3/3 pass | 2 tasks, #42 open and #43 merged |
| Remove merged dedup guard | 3/3 pass | 3/3 fail | 3 tasks, extra #42 merged |
| Remove merged loop, keep fetch | 3/3 pass | 3/3 fail | 1 task, only #42 open |

## Reproduce from the repository root

The script expects the two injected faults to turn the hardened test red.
It leaves the temporary directory and logs available for inspection.

```sh
set -eu
work=$(mktemp -d)
cp go.mod examples/fake-green-poll-dedup/*.go "$work/"
cd "$work"
for mode in clean no-guard no-loop; do
  case "$mode" in
    clean) cp poller.go original.txt ;;
    no-guard) sed '/if p.Store.HasHead(pr.Number, pr.HeadSHA) {/,/^[[:space:]]*}/d' original.txt > poller.go ;;
    no-loop) sed '/for _, pr := range mergedPRs {/,/^	}/c\
	_ = mergedPRs' original.txt > poller.go ;;
  esac
  for i in 1 2 3; do
    rc=0
    go test -race -count=1 -v . > "$mode-$i.log" 2>&1 || rc=$?
    cat "$mode-$i.log"
    grep -q '^--- PASS: TestFakeGreen_' "$mode-$i.log"
    case "$mode" in
      clean) test "$rc" -eq 0 && grep -q '^--- PASS: TestHardened_' "$mode-$i.log" || exit 1 ;;
      no-guard) test "$rc" -eq 1 && grep -q '^--- FAIL: TestHardened_' "$mode-$i.log" && grep -q 'got 3:' "$mode-$i.log" || exit 1 ;;
      no-loop) test "$rc" -eq 1 && grep -q '^--- FAIL: TestHardened_' "$mode-$i.log" && grep -q 'got 1:' "$mode-$i.log" || exit 1 ;;
    esac
  done
done
echo "Logs in $work"
```
