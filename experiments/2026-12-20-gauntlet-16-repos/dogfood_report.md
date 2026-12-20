# siever · Mutation report

Semantic mutation score 83.3%  (5/6 caught)

KILLED 5 · TIMEOUT 0 · SURVIVED 1 · EQUIVALENT 0 · COMPILE_ERROR 0 · APPLY_ERROR 0

Baseline passed in 10907 ms · Timeout 54536 ms · codex · 6/6 generated · Skeptic on

Revision 3eb7413b02b1dd6a101c8b02a4604e6956a6fe08 · internal/mutant/patch.go, internal/runner/execute.go, internal/runner/result.go

ALERT · Surviving mutations to review — 1

## 1. SURVIVED · 行号提示窗口遗漏上边界

internal/mutant/patch.go:37 · medium · boundary · 19624 ms

当原始片段重复出现，且唯一符合条件的匹配位置恰好比提示行号早 10 行时，该匹配会被排除，导致原本可以定位的补丁被判定为存在歧义。

Skeptic — 原代码包含 hint == line+10 的边界，补丁将其排除。当存在多个匹配且只有一个匹配恰好位于该边界时，原代码成功定位，补丁返回歧义错误。

Trigger — 调用 locate("X" + strings.Repeat("\\n", 21) + "X", "X", 11)。两个匹配分别位于第 1 行和第 22 行，与提示行的距离分别为 10 和 11。

Missing test — 添加边界测试，断言 locate 返回 pos == 0、line == 1 且 err == nil。补丁会返回 ambiguous original (2 matches, 0 near hint) 错误。

```diff
diff --git a/internal/mutant/patch.go b/internal/mutant/patch.go
index 8fc4117..c37a19a 100644
--- a/internal/mutant/patch.go
+++ b/internal/mutant/patch.go
@@ -35,5 +35,5 @@ func locate(text, snippet string, hint int) (int, int, error) {
 		line = row + strings.Count(text[start:pos], "\n")
 		total++
-		if hint > 0 && hint >= line-10 && hint <= line+10 {
+		if hint > 0 && hint >= line-10 && hint < line+10 {
 			nearby++
 			nearbyPos, nearbyLine = pos, line
```

## 2. KILLED · 多个候选匹配时错误接受最后一个位置

internal/mutant/patch.go:51 · high · ambiguity\_handling · 19888 ms

当提示窗口内存在多个相同片段时，定位函数会直接返回最后一次匹配的位置。原本应拒绝的补丁会被应用到可能错误的代码位置，使变异测试结果失去可信度。

```diff
diff --git a/internal/mutant/patch.go b/internal/mutant/patch.go
index 8fc4117..47a779e 100644
--- a/internal/mutant/patch.go
+++ b/internal/mutant/patch.go
@@ -49,5 +49,5 @@ func locate(text, snippet string, hint int) (int, int, error) {
 	case total == 1:
 		return pos, line, nil
-	case nearby == 1:
+	case nearby >= 1:
 		return nearbyPos, nearbyLine, nil
 	default:
```

```text
exit status 1
ok  	siever/cmd/siever	11.985s
ok  	siever/internal/cli	1.811s
ok  	siever/internal/filter	1.617s
ok  	siever/internal/gitutil	2.367s
--- FAIL: TestReplace (0.00s)
    --- FAIL: TestReplace/overlap (0.00s)
        patch_test.go:32: got "aX" line 1 error <nil>
    --- FAIL: TestReplace/ambiguous (0.00s)
        patch_test.go:32: got "a x" line 1 error <nil>
FAIL
FAIL	siever/internal/mutant	1.956s
ok  	siever/internal/process	2.117s
ok  	siever/internal/provider	7.106s
ok  	siever/internal/report	2.813s
ok  	siever/internal/runner	2.453s
FAIL
```

## 3. KILLED · 末尾换行符导致变更范围多计算一行

internal/mutant/patch.go:70 · high · range\_calculation · 20028 ms

以换行符结尾的原始片段会被认为额外占用下一行。当片段恰好结束于变更区间的最后一行时，合法补丁会被错误拒绝，减少实际执行的变异数量。

```diff
diff --git a/internal/mutant/patch.go b/internal/mutant/patch.go
index 8fc4117..eff51db 100644
--- a/internal/mutant/patch.go
+++ b/internal/mutant/patch.go
@@ -68,5 +68,5 @@ func (s Source) Replace(m Mutant) (string, int, error) {
 	}
 	if s.Changed != nil {
-		last := line + strings.Count(strings.TrimSuffix(m.Original, "\n"), "\n")
+		last := line + strings.Count(m.Original, "\n")
 		inside := false
 		for _, h := range s.Changed {
```

```text
exit status 1
ok  	siever/cmd/siever	15.705s
ok  	siever/internal/cli	3.294s
ok  	siever/internal/filter	3.805s
ok  	siever/internal/gitutil	4.426s
--- FAIL: TestChangedHunksOnly (0.00s)
    patch_test.go:48: original extends outside changed hunk
FAIL
FAIL	siever/internal/mutant	4.168s
ok  	siever/internal/process	4.668s
ok  	siever/internal/provider	8.789s
ok  	siever/internal/report	4.509s
ok  	siever/internal/runner	3.619s
FAIL
```

## 4. KILLED · 单个补丁应用失败导致整批任务取消

internal/runner/execute.go:60 · high · error\_propagation · 15806 ms

当某个变异因原始片段无法定位等原因被拒绝时，错误会传播至工作协程并触发共享上下文取消。其他尚未完成的变异也会受到影响，最终只能获得不完整的执行结果。

```diff
diff --git a/internal/runner/execute.go b/internal/runner/execute.go
index d831b13..75cc30c 100644
--- a/internal/runner/execute.go
+++ b/internal/runner/execute.go
@@ -60,5 +60,5 @@ func (c Config) one(ctx context.Context, r *Result, sources map[string]mutant.So
 	if err != nil {
 		r.Outcome, r.Detail = ApplyError, err.Error()
-		return nil
+		return err
 	}
 	r.Line = line
```

```text
exit status 1
--- FAIL: TestDiffRenameAndDeletion (0.30s)
    diff_test.go:38: exit 1: siever: original extends outside changed hunk
--- FAIL: TestGoChallenge (1.65s)
    integration_test.go:157: exit 1: siever: original not found
--- FAIL: TestDiffUsesHeadAndRejectsOutOfScope (1.02s)
    integration_test.go:207: exit 1: siever: original extends outside changed hunk
FAIL
FAIL	siever/cmd/siever	8.441s
ok  	siever/internal/cli	1.528s
ok  	siever/internal/filter	2.018s
ok  	siever/internal/gitutil	2.435s
ok  	siever/internal/mutant	2.178s
ok  	siever/internal/process	1.668s
ok  	siever/internal/provider	6.420s
ok  	siever/internal/report	2.509s
ok  	siever/internal/runner	2.695s
FAIL
```

## 5. KILLED · 构建失败被误计为成功杀死变异

internal/runner/execute.go:82 · high · outcome\_classification · 18759 ms

无法通过构建的变异会被记录为 KILLED，即使测试命令从未执行。这些变异会进入有效变异总数和得分分子，可能虚高变异测试得分。

```diff
diff --git a/internal/runner/execute.go b/internal/runner/execute.go
index d831b13..06c5493 100644
--- a/internal/runner/execute.go
+++ b/internal/runner/execute.go
@@ -80,5 +80,5 @@ func (c Config) one(ctx context.Context, r *Result, sources map[string]mutant.So
 			}
 			if failed {
-				r.Outcome, r.Detail = CompileError, detail
+				r.Outcome, r.Detail = Killed, detail
 				return nil
 			}
```

```text
exit status 1
func Eligible(age int) bool {
        -	return age >= 18
        +	return age > 18
         }
         
         Detail:exit status 1
        --- FAIL: TestBoundary (0.00s)
            policy_test.go:6: 18 must be eligible
        FAIL
        FAIL	example.org/policy/pkg	1.228s
        FAIL Review:<nil>} {ID:2 Mutant:{File:pkg/policy.go LineHint:4 Original:n + 2 Mutated:n + 3 Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:8 Outcome:SURVIVED DurationMS:3795 Diff:diff --git a/pkg/policy.go b/pkg/policy.go
        index cbbbbab..2f6d205 100644
        --- a/pkg/policy.go
        +++ b/pkg/policy.go
        @@ -6,4 +6,4 @@ func Eligible(age int) bool {
         
         func Fee(n int) int {
        -	return n + 2
        +	return n + 3
         }
         Detail: Review:0x63c059998340} {ID:3 Mutant:{File:pkg/policy.go LineHint:4 Original:age >= 18 Mutated:age >= unknown Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:4 Outcome:KILLED DurationMS:136 Diff:diff --git a/pkg/policy.go b/pkg/policy.go
        index cbbbbab..3290550 100644
        --- a/pkg/policy.go
        +++ b/pkg/policy.go
        @@ -2,5 +2,5 @@ package policy
         
         func Eligible(age int) bool {
        -	return age >= 18
        +	return age >= unknown
         }
         
         Detail:exit status 1
        # example.org/policy/pkg [example.org/policy/pkg.test]
        pkg/policy.go:4:16: undefined: unknown
        FAIL	example.org/policy/pkg [build failed]
        FAIL Review:<nil>} {ID:4 Mutant:{File:pkg/policy.go LineHint:4 Original:not in file Mutated:nil Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:0 Outcome:APPLY_ERROR DurationMS:0 Diff:--- original (proposed)
        +++ mutated (proposed)
        @@ -1,1 +1,1 @@
        -not in file
        +nil
         Detail:original not found Review:<nil>} {ID:5 Mutant:{File:pkg/policy.go LineHint:4 Original:age >= 18 Mutated:18 <= age Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:4 Outcome:EQUIVALENT DurationMS:3993 Diff:diff --git a/pkg/policy.go b/pkg/policy.go
        index cbbbbab..31468c9 100644
        --- a/pkg/policy.go
        +++ b/pkg/policy.go
        @@ -2,5 +2,5 @@ package policy
         
         func Eligible(age int) bool {
        -	return age >= 18
        +	return 18 <= age
         }
         
         Detail: Review:0x63c059998380}]
--- FAIL: TestTimeoutAndBuildFailure (0.48s)
    integration_test.go:220: outcomes [TIMEOUT KILLED] want [TIMEOUT COMPILE_ERROR]: [{ID:1 Mutant:{File:pkg/policy.go LineHint:4 Original:age >= 18 Mutated:age > 18 Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:4 Outcome:TIMEOUT DurationMS:387 Diff:diff --git a/pkg/policy.go b/pkg/policy.go
        index cbbbbab..a43c56c 100644
        --- a/pkg/policy.go
        +++ b/pkg/policy.go
        @@ -2,5 +2,5 @@ package policy
         
         func Eligible(age int) bool {
        -	return age >= 18
        +	return age > 18
         }
         
         Detail:exceeded 350ms Review:<nil>} {ID:2 Mutant:{File:pkg/policy.go LineHint:4 Original:n + 2 Mutated:n + 5 Category:boundary Severity:high Title:Change policy Explanation:Different eligibility or fee.} Line:8 Outcome:KILLED DurationMS:38 Diff:diff --git a/pkg/policy.go b/pkg/policy.go
        index cbbbbab..b0acd93 100644
        --- a/pkg/policy.go
        +++ b/pkg/policy.go
        @@ -6,4 +6,4 @@ func Eligible(age int) bool {
         
         func Fee(n int) int {
        -	return n + 2
        +	return n + 5
         }
         Detail:exit status 1 Review:<nil>}]
FAIL
FAIL	siever/cmd/siever	14.524s
ok  	siever/internal/cli	0.576s
ok  	siever/internal/filter	0.732s
ok  	siever/internal/gitutil	1.687s
ok  	siever/internal/mutant	1.079s
ok  	siever/internal/process	0.375s
ok  	siever/internal/provider	8.949s
ok  	siever/internal/report	1.264s
ok  	siever/internal/runner	1.441s
FAIL
```

## 6. KILLED · 等价变异被错误纳入评分分母

internal/runner/result.go:76 · high · score\_calculation · 15633 ms

已确认等价的变异会增加有效变异数量，却不会增加得分分子，从而压低得分。例如，8 个被杀死的变异和 2 个等价变异会得到 80% 而非 100%。仅存在等价变异时，得分也会从 null 变为 0%。

```diff
diff --git a/internal/runner/result.go b/internal/runner/result.go
index a4a1310..17eb65d 100644
--- a/internal/runner/result.go
+++ b/internal/runner/result.go
@@ -74,5 +74,5 @@ func Summarize(results []Result) Summary {
 		}
 	}
-	s.Valid = s.Killed + s.Timeout + s.Survived
+	s.Valid = s.Killed + s.Timeout + s.Survived + s.Equivalent
 	if s.Valid > 0 {
 		score := 100 * float64(s.Killed+s.Timeout) / float64(s.Valid)
```

```text
exit status 1
--- FAIL: TestGoChallenge (5.65s)
    integration_test.go:166: {5 1 0 1 1 1 1 3 0x563731932658}
FAIL
FAIL	siever/cmd/siever	10.090s
ok  	siever/internal/cli	0.585s
ok  	siever/internal/filter	0.742s
ok  	siever/internal/gitutil	0.986s
ok  	siever/internal/mutant	1.768s
ok  	siever/internal/process	1.066s
ok  	siever/internal/provider	5.562s
ok  	siever/internal/report	1.427s
--- FAIL: TestSummary (0.00s)
    runner_test.go:14: {3 0 0 0 1 1 1 1 0x7c23bac223e8}
FAIL
FAIL	siever/internal/runner	1.256s
FAIL
```
