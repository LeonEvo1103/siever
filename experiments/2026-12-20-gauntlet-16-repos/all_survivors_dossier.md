# All Surviving Mutants Across 16 Famous Repos (Clean Dossier)

## S01 | chi | `tree.go:899` | high | 错误传播
- Test cmd: `go test -count=1 .`
- Title: 子路由遍历失败时错误返回成功
- Explanation: 子路由中的回调返回错误后，父级遍历提前结束并返回 nil。依赖 Walk 生成路由清单或执行完整性检查的调用方会将不完整的结果视为成功。
- Skeptic rationale: 子路由的 walkFn 返回错误时，原实现会逐层向上传递该错误，补丁则在父路由处将错误吞掉并返回 nil。通过 Mount 注册子路由即可到达该分支。
- Trigger: 创建父路由和子路由，在子路由注册 GET /items，将其挂载到父路由 /api。调用 Walk(parent, walkFn)，让回调在访问 GET /api/items 时返回预定义错误 errSentinel。
- Missing test: 断言回调访问了 GET /api/items，且 Walk 返回值等于 errSentinel。原实现返回 errSentinel，补丁返回 nil。
```diff
diff --git a/tree.go b/tree.go
index 33751dd..e4e5ff8 100644
--- a/tree.go
+++ b/tree.go
@@ -898,5 +898,5 @@ func walk(r Routes, walkFn WalkFunc, parentRoute string, parentMw ...func(http.H
 
 			if err := walk(route.SubRoutes, walkFn, parentRoute+route.Pattern, mws...); err != nil {
-				return err
+				return nil
 			}
 			continue
```

## S02 | cobra | `args.go:119` | medium | 边界条件
- Test cmd: `go test -count=1 .`
- Title: 位置参数数量达到上限时错误拒绝
- Explanation: 将参数数量上限从包含改为排除。配置 RangeArgs(1, 3) 的命令会拒绝恰好三个参数的合法调用，且最小值与最大值相同时所有调用都会失败。
- Skeptic rationale: 原实现允许参数数量等于上限 max，补丁将上限改为排除边界，导致合法输入被拒绝。
- Trigger: 调用 RangeArgs(1, 2)(&Command{}, []string{"a", "b"})。
- Missing test: 增加参数数量恰好等于 max 的边界测试，断言返回错误为 nil。补丁会返回非 nil 错误。
```diff
diff --git a/args.go b/args.go
index 7bf8c38..d5ccf7e 100644
--- a/args.go
+++ b/args.go
@@ -117,5 +117,5 @@ func ExactArgs(n int) PositionalArgs {
 func RangeArgs(min int, max int) PositionalArgs {
 	return func(cmd *Command, args []string) error {
-		if len(args) < min || len(args) > max {
+		if len(args) < min || len(args) >= max {
 			return fmt.Errorf("accepts between %d and %d arg(s), received %d", min, max, len(args))
 		}
```

## S03 | cobra | `command.go:1015` | critical | 错误传播
- Test cmd: `go test -count=1 .`
- Title: 命令执行失败时错误返回成功
- Explanation: RunE 返回错误后，执行流程仍会提前结束，但 Execute 和 ExecuteC 将收到 nil。调用方无法识别实际业务失败，依赖返回错误判断结果的自动化流程可能错误地继续执行。
- Skeptic rationale: RunE 返回非 nil 错误时，原实现向调用方传播该错误，补丁直接返回 nil，导致 ExecuteC 将执行失败视为成功。
- Trigger: 创建可执行根命令，令 RunE 返回预定义错误 sentinel := errors.New("run failed")，设置空参数切片后调用 ExecuteC()。
- Missing test: 断言 ExecuteC() 返回的 err == sentinel。补丁返回 nil。
```diff
diff --git a/command.go b/command.go
index c05fed4..224c1b0 100644
--- a/command.go
+++ b/command.go
@@ -1014,5 +1014,5 @@ func (c *Command) execute(a []string) (err error) {
 	if c.RunE != nil {
 		if err := c.RunE(c, argWoFlags); err != nil {
-			return err
+			return nil
 		}
 	} else {
```

## S04 | cobra | `command.go:1144` | high | 上下文继承
- Test cmd: `go test -count=1 .`
- Title: 根命令上下文覆盖子命令显式设置的上下文
- Explanation: ExecuteC 已确保根命令上下文非空，因此变更后每次执行都会覆盖子命令预先设置的上下文。子命令独立配置的取消信号、截止时间和上下文值将丢失。
- Skeptic rationale: ExecuteC 在入口处初始化根命令的上下文，因此正常执行时 c.ctx 非 nil。原实现保留子命令已有的上下文，补丁会用根命令上下文覆盖它。
- Trigger: 根命令和可执行子命令 sub 分别通过 SetContext 设置具有不同键值的上下文，根命令设置参数 []string{"sub"} 后调用 ExecuteC()。
- Missing test: 使用同一个键分别存储 "root" 和 "child"，在子命令 Run 中断言 cmd.Context().Value(key) == "child"。补丁会得到 "root"。
```diff
diff --git a/command.go b/command.go
index c05fed4..185f0fb 100644
--- a/command.go
+++ b/command.go
@@ -1142,5 +1142,5 @@ func (c *Command) ExecuteC() (cmd *Command, err error) {
 	// We have to pass global context to children command
 	// if context is present on the parent command.
-	if cmd.ctx == nil {
+	if c.ctx != nil {
 		cmd.ctx = c.ctx
 	}
```

## S05 | cobra | `command.go:1197` | high | 必填参数校验
- Test cmd: `go test -count=1 .`
- Title: 仅缺少一个必填标志时绕过校验
- Explanation: 必填标志校验仅在缺少两个及以上标志时返回错误。只定义一个必填标志的命令即使完全未提供该标志，也会通过此项校验并可能使用默认值执行业务逻辑。
- Skeptic rationale: 恰好缺少一个必填标志时，missingFlagNames 的长度为 1，原实现返回错误，补丁跳过错误分支并返回 nil。
- Trigger: 注册字符串标志 --name，调用 MarkFlagRequired("name")，不提供该标志，然后调用 ValidateRequiredFlags()。
- Missing test: 断言返回错误非 nil，且 err.Error() == "required flag(s) \"name\" not set"。补丁返回 nil。
```diff
diff --git a/command.go b/command.go
index c05fed4..6f58ee0 100644
--- a/command.go
+++ b/command.go
@@ -1195,5 +1195,5 @@ func (c *Command) ValidateRequiredFlags() error {
 	})
 
-	if len(missingFlagNames) > 0 {
+	if len(missingFlagNames) > 1 {
 		return fmt.Errorf(`required flag(s) "%s" not set`, strings.Join(missingFlagNames, `", "`))
 	}
```

## S06 | dayjs | `src/index.js:372` | high | 时区偏移处理缺失
- Test cmd: `(test -e node_modules || ln -s '/Users/leonevomap/.gemini/antigravity/brain/16aaf38e-da3c-4b6e-9668-de2a0f13b511/scratch/challenge-repos/dayjs/node_modules' node_modules) && npx jest test/manipulate.test.js test/parse.test.js test/query.test.js test/format.test.js`
- Title: 计算自然日差时忽略夏令时变化
- Explanation: 跨越夏令时开始日期时，相邻两天的同一本地时刻可能仅相隔 23 小时。变异后浮点日差为 23/24，原逻辑为 1，导致按自然日计算的计费或有效期出现偏差。
- Skeptic rationale: 跨夏令时切换时，两个日期的 UTC 偏移量不同，zoneDelta 非零。原实现会补偿时区偏移变化，补丁则直接按实际经过的毫秒数计算天数。春季切换时，相邻两天的同一时刻仅相隔 23 小时，原实现返回 1，补丁截断后返回 0。
- Trigger: 在 TZ=America/New_York 环境下执行 dayjs('2024-03-10 12:00').diff(dayjs('2024-03-09 12:00'), 'day')。
- Missing test: 在 TZ=America/New_York 环境下断言 expect(dayjs('2024-03-10 12:00').diff(dayjs('2024-03-09 12:00'), 'day')).toBe(1)。补丁返回 0。
```diff
diff --git a/src/index.js b/src/index.js
index 061ade1..30406e7 100644
--- a/src/index.js
+++ b/src/index.js
@@ -370,5 +370,5 @@ class Dayjs {
         break
       case C.D:
-        result = (diff - zoneDelta) / C.MILLISECONDS_A_DAY
+        result = diff / C.MILLISECONDS_A_DAY
         break
       case C.H:
```

## S07 | dayjs | `src/index.js:402` | high | 全局状态泄漏
- Test cmd: `(test -e node_modules || ln -s '/Users/leonevomap/.gemini/antigravity/brain/16aaf38e-da3c-4b6e-9668-de2a0f13b511/scratch/challenge-repos/dayjs/node_modules' node_modules) && npx jest test/manipulate.test.js test/parse.test.js test/query.test.js test/format.test.js`
- Title: 实例语言切换意外修改全局语言
- Explanation: 对单个实例调用 locale 并指定已加载的其他语言时，会同时修改全局默认语言。随后创建的实例将继承该语言，可能导致其他用户的日期格式和每周起始日发生意外变化。
- Skeptic rationale: parseLocale 在 isLocal 为 false 且成功解析语言时会更新全局变量 L。补丁使实例级 locale 调用产生全局副作用，影响后续新建实例的默认语言。
- Trigger: 先执行 dayjs.locale('en')，再执行 dayjs().locale({ ...dayjs.en, name: 'xx' })，随后读取 dayjs.locale()。
- Missing test: 执行 dayjs.locale('en')，再令 const localized = dayjs().locale({ ...dayjs.en, name: 'xx' })。断言 expect(localized.locale()).toBe('xx')、expect(dayjs.locale()).toBe('en') 和 expect(dayjs().locale()).toBe('en')。补丁使后两项实际返回 'xx'。
```diff
diff --git a/src/index.js b/src/index.js
index 061ade1..7fae5b3 100644
--- a/src/index.js
+++ b/src/index.js
@@ -400,5 +400,5 @@ class Dayjs {
     if (!preset) return this.$L
     const that = this.clone()
-    const nextLocaleName = parseLocale(preset, object, true)
+    const nextLocaleName = parseLocale(preset, object, false)
     if (nextLocaleName) that.$L = nextLocaleName
     return that
```

## S08 | gin | `tree.go:31` | high | 参数匹配
- Test cmd: `go test -count=1 .`
- Title: 路径参数名称错误地忽略大小写
- Explanation: 对于 /teams/:ID/users/:id 路由，请求 /teams/10/users/42 时，Param("id") 会返回第一个匹配的团队编号 10，导致处理器使用错误的用户编号。
- Skeptic rationale: 原实现区分参数名大小写，补丁使用 strings.EqualFold，使大小写不同的参数名也能匹配。
- Trigger: 对 Params{{Key: "id", Value: "42"}} 调用 Get("ID")。
- Missing test: 断言 Get("ID") 返回 ("", false)，补丁会返回 ("42", true)。
```diff
diff --git a/tree.go b/tree.go
index 6de4a35..e85c759 100644
--- a/tree.go
+++ b/tree.go
@@ -29,5 +29,5 @@ type Params []Param
 func (ps Params) Get(name string) (string, bool) {
 	for _, entry := range ps {
-		if entry.Key == name {
+		if strings.EqualFold(entry.Key, name) {
 			return entry.Value, true
 		}
```

## S09 | gin | `context.go:112` | high | 状态重置
- Test cmd: `go test -count=1 .`
- Title: 复用请求上下文时跳过内容协商
- Explanation: 上一次请求初始化过 Accepted 后，重置操作会留下非 nil 的空切片。下一次请求调用 NegotiateFormat 时会跳过 Accept 请求头解析，直接选择服务器提供的第一种格式，可能返回客户端不接受的内容类型。
- Skeptic rationale: reset 将非 nil 的 Accepted 切片截断后仍保留非 nil 状态。NegotiateFormat 仅在 Accepted 为 nil 时解析请求头，因此复用 Context 时会跳过新请求的 Accept 头，直接选择第一个候选格式。
- Trigger: 在已初始化的 Context 上调用 SetAccepted("text/html")，执行 reset()，再设置一个带有 Accept: application/json 的新请求，调用 NegotiateFormat("text/html", "application/json")。
- Missing test: 断言复用 Context 后 NegotiateFormat 返回 "application/json"，补丁会返回 "text/html"。
```diff
diff --git a/context.go b/context.go
index 956ec70..7358bbc 100644
--- a/context.go
+++ b/context.go
@@ -110,5 +110,5 @@ func (c *Context) reset() {
 	c.Keys = nil
 	c.Errors = c.Errors[:0]
-	c.Accepted = nil
+	c.Accepted = c.Accepted[:0]
 	c.queryCache = nil
 	c.formCache = nil
```

## S10 | gjson | `gjson.go:199` | high | 数值边界
- Test cmd: `go test -count=1 .`
- Title: 负整数转换为无符号整数时发生回绕
- Explanation: 移除非负检查后，Parse("-1").Uint() 将返回 18446744073709551615，原本应返回 0。负数形式的数量或额度可能因此被解释为极大的正数。
- Skeptic rationale: safeInt(-1) 返回 (-1, true)。原实现跳过直接转换，parseUint 失败后由 f2u 返回 0。补丁直接执行 uint64(-1) 的运行时转换，得到 18446744073709551615。
- Trigger: Parse(`-1`).Uint()
- Missing test: 断言 Parse(`-1`).Uint() == 0。补丁会返回 math.MaxUint64。
```diff
diff --git a/gjson.go b/gjson.go
index d75e355..ea659e0 100644
--- a/gjson.go
+++ b/gjson.go
@@ -197,5 +197,5 @@ func (t Result) Uint() uint64 {
 		// try to directly convert the float64 to uint64
 		i, ok := safeInt(t.Num)
-		if ok && i >= 0 {
+		if ok {
 			return uint64(i)
 		}
```

## S11 | gjson | `gjson.go:362` | medium | 索引边界
- Test cmd: `go test -count=1 .`
- Title: 嵌套查询遗漏最后一个结果的父级偏移量
- Explanation: 对具有非零起始偏移量的嵌套数组执行 Get("#.id") 时，最后一个匹配值的 Index 仍然相对于子数组。查询返回的值正确，但 Paths() 可能无法还原最后一个值的原始路径。
- Skeptic rationale: 嵌套查询需要将父结果的 Index 加到每个匹配位置。补丁遗漏最后一个位置，当仅有一个匹配时，循环完全不执行，导致返回相对偏移量。
- Trigger: Get(`{"a":[{"x":1}]}`, "a").Get("#.x")
- Missing test: 断言结果的 Indexes 长度为 1 且 Indexes[0] == 11。父数组偏移量为 5，元素值的相对偏移量为 6，补丁返回 6。
```diff
diff --git a/gjson.go b/gjson.go
index d75e355..34f3fcb 100644
--- a/gjson.go
+++ b/gjson.go
@@ -360,5 +360,5 @@ func (t Result) Get(path string) Result {
 	r := Get(t.Raw, path)
 	if r.Indexes != nil {
-		for i := 0; i < len(r.Indexes); i++ {
+		for i := 0; i < len(r.Indexes)-1; i++ {
 			r.Indexes[i] += t.Index
 		}
```

## S12 | go-toml | `marshaler.go:261` | high | error_handling
- Test cmd: `go test -count=1 .`
- Title: 部分写入失败时错误地返回成功
- Explanation: 当 Writer 写入部分数据后返回错误，Encode 会忽略该错误并返回 nil。调用方会误以为配置已完整保存，实际输出可能只有文档前半部分。
- Skeptic rationale: io.Writer 允许部分写入并同时返回错误。补丁在 n > 0 时吞掉错误，使未完整写入的文档被报告为成功。
- Trigger: 使用自定义 Writer，其 Write 方法写入首字节后返回 (1, io.ErrShortWrite)，调用 NewEncoder(w).Encode(map[string]int{"x": 1})。
- Missing test: 断言 Encode 返回的错误满足 errors.Is(err, io.ErrShortWrite)。原实现通过，补丁返回 nil。
```diff
diff --git a/marshaler.go b/marshaler.go
index 7d739d6..c0697b3 100644
--- a/marshaler.go
+++ b/marshaler.go
@@ -259,7 +259,7 @@ func (enc *Encoder) Encode(v interface{}) error {
 	}
 
-	_, err = enc.w.Write(e.buf)
+	n, err := enc.w.Write(e.buf)
 	encoderStatePool.Put(e)
-	if err != nil {
+	if err != nil && n == 0 {
 		return fmt.Errorf("toml: cannot write: %w", err)
 	}
```

## S13 | go-toml | `marshaler.go:1283` | high | field_precedence
- Test cmd: `go test -count=1 .`
- Title: 同层重名字段的优先级反转
- Explanation: 当两个相同嵌入深度的字段映射到同一个 TOML 键时，后出现的字段会覆盖先出现的字段。编码结果仍然合法，但可能静默写入错误的配置值。
- Skeptic rationale: 同一结构体的两个导出字段可以通过 toml 标签映射到相同键，且深度相等。原实现保留第一个字段，补丁改为保留最后一个字段。
- Trigger: 调用 Marshal(struct { A int `toml:"x"`; B int `toml:"x"` }{A: 1, B: 2})。
- Missing test: 断言编码成功且输出严格等于 "x = 1\n"。补丁输出 "x = 2\n"。
```diff
diff --git a/marshaler.go b/marshaler.go
index 7d739d6..59062bb 100644
--- a/marshaler.go
+++ b/marshaler.go
@@ -1281,5 +1281,5 @@ func dedupEncPlan(plan *encPlan) {
 		drop = true
 		// Shallowest wins; on equal depth, the first in order wins.
-		if f.depth < plan.fields[j].depth {
+		if f.depth <= plan.fields[j].depth {
 			plan.fields[j].name = ""
 			byName[f.name] = i
```

## S14 | go-toml | `marshaler.go:1509` | high | signed_boundary_validation
- Test cmd: `go test -count=1 .`
- Title: 负时区偏移绕过整分钟校验
- Explanation: Go 中负数取余的结果可以为负，因此包含额外秒数的负时区偏移会通过校验。例如 -03:30:15 会被格式化为 -03:30，重新解析后的时间点与原值相差 15 秒，且编码过程不会报错。
- Skeptic rationale: Go 的整数取余结果与被除数同号。负时区偏移量若不是整分钟，其余数为负，补丁会跳过校验，导致编码时丢失秒级偏移。
- Trigger: 令 t = time.Date(2025, 1, 1, 12, 0, 0, 0, time.FixedZone("test", -61))，调用 Marshal(struct{ T time.Time }{T: t})。
- Missing test: 断言 Marshal 返回非 nil 错误，错误信息包含 "not aligned to a whole minute"，且输出为 nil。补丁会成功编码并将偏移量截断为 -00:01。
```diff
diff --git a/marshaler.go b/marshaler.go
index 7d739d6..496f06f 100644
--- a/marshaler.go
+++ b/marshaler.go
@@ -1507,5 +1507,5 @@ func validateTime(t time.Time) error {
 		return fmt.Errorf("toml: cannot encode time.Time with zone offset %ds out of range [-24h,+24h]", offset)
 	}
-	if offset%60 != 0 {
+	if offset%60 > 0 {
 		return fmt.Errorf("toml: cannot encode time.Time with zone offset %ds not aligned to a whole minute", offset)
 	}
```

## S15 | golang-lru | `simplelru/lru.go:25` | high | boundary_validation
- Test cmd: `go test -count=1 ./...`
- Title: 错误接受零容量缓存
- Explanation: NewLRU(0, nil) 将成功创建缓存，而原本应返回错误。后续每次新增条目都会立即触发淘汰，调用方无法通过初始化错误发现配置问题。
- Skeptic rationale: 原实现拒绝容量为 0 的缓存，补丁允许创建容量为 0 的缓存，改变了构造函数的边界行为。
- Trigger: 调用 simplelru.NewLRU[int, int](0, nil)。
- Missing test: 断言返回的缓存为 nil 且 err != nil。补丁会返回非 nil 缓存和 nil 错误。
```diff
diff --git a/simplelru/lru.go b/simplelru/lru.go
index 4ff454e..a30be0f 100644
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -23,5 +23,5 @@ type LRU[K comparable, V any] struct {
 // NewLRU constructs an LRU of the given size
 func NewLRU[K comparable, V any](size int, onEvict EvictCallback[K, V]) (*LRU[K, V], error) {
-	if size <= 0 {
+	if size < 0 {
 		return nil, errors.New("must provide a positive size")
 	}
```

## S16 | golang-lru | `simplelru/lru.go:53` | high | state_update
- Test cmd: `go test -count=1 ./...`
- Title: 重复添加已有键时保留旧值
- Explanation: 重复调用 Add 仍会刷新键的访问顺序，但不会更新缓存值。先写入 A=1 再写入 A=2，随后 Get(A) 仍会返回 1，导致调用方读取过期数据。
- Skeptic rationale: 补丁删除了已有键的值更新操作。重复添加相同键时，缓存仍保留旧值。
- Trigger: 创建容量为 2 的缓存，依次调用 Add(1, 10)、Add(1, 20)、Get(1)。
- Missing test: 断言第二次 Add 返回 false，且 Get(1) 返回 (20, true)。补丁会返回 (10, true)。
```diff
diff --git a/simplelru/lru.go b/simplelru/lru.go
index 4ff454e..ba3f007 100644
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -52,5 +52,4 @@ func (c *LRU[K, V]) Add(key K, value V) (evicted bool) {
 	if ent, ok := c.items[key]; ok {
 		c.evictList.MoveToFront(ent)
-		ent.Value = value
 		return false
 	}
```

## S17 | golang-lru | `lru.go:153` | high | return_value
- Test cmd: `go test -count=1 ./...`
- Title: PeekOrAdd 命中时返回候选值
- Explanation: 已有键命中时，方法会返回调用方传入的候选值，而缓存中仍保留原值。例如缓存已有 A=1，调用 PeekOrAdd(A, 2) 将返回 2、true、false，随后读取 A 却得到 1。
- Skeptic rationale: PeekOrAdd 命中已有键时，原实现返回缓存中的旧值，补丁返回调用者传入的新值。两者在值不同时可直接区分。
- Trigger: 创建容量为 2 的缓存，调用 Add(1, 10)，再调用 PeekOrAdd(1, 20)。
- Missing test: 断言 PeekOrAdd 返回 (10, true, false)，且 Peek(1) 仍返回 (10, true)。补丁的 PeekOrAdd 会返回 (20, true, false)。
```diff
diff --git a/lru.go b/lru.go
index 8d2ca6f..5f9b68a 100644
--- a/lru.go
+++ b/lru.go
@@ -151,5 +151,5 @@ func (c *Cache[K, V]) PeekOrAdd(key K, value V) (previous V, ok, evicted bool) {
 	if ok {
 		c.lock.Unlock()
-		return previous, true, false
+		return value, true, false
 	}
 	evicted = c.lru.Add(key, value)
```

## S18 | gorilla-mux | `route.go:58` | high | control_flow
- Test cmd: `go test -count=1 .`
- Title: HTTP 方法不匹配时提前终止路由检查
- Explanation: 当 Methods 在 Path 之前注册时，方法不匹配会直接终止检查，后续路径条件无法排除无关路由。访问不存在的路径可能错误返回 405，而预期为 404。
- Skeptic rationale: 原代码在方法不匹配后继续检查其他匹配器。如果后续路径也不匹配，则不会保留方法错误。补丁提前退出循环，导致路径不匹配的请求也可能返回 405。
- Trigger: 仅注册 r.Methods("POST").Path("/users").HandlerFunc(handler)，发送 GET /other。
- Missing test: 通过 ServeHTTP 处理该请求，断言响应状态码为 404。补丁会返回 405。
```diff
diff --git a/route.go b/route.go
index d10401e..7e10a3b 100644
--- a/route.go
+++ b/route.go
@@ -57,5 +57,5 @@ func (r *Route) Match(req *http.Request, match *RouteMatch) bool {
 			if _, ok := m.(methodMatcher); ok {
 				matchErr = ErrMethodMismatch
-				continue
+				break
 			}
```

## S19 | gorilla-mux | `route.go:535` | high | state_transition
- Test cmd: `go test -count=1 .`
- Title: 多个 URL 变量转换函数的执行顺序颠倒
- Explanation: 后注册的 BuildVarsFunc 会先执行。如果第一个函数负责规范化商品编号，第二个函数根据规范化编号生成路径变量，第二个函数将读取未经处理的原始编号，导致生成错误的商品链接。
- Skeptic rationale: 两个 BuildVarsFunc 的组合顺序被颠倒。对于不满足交换律的变量转换，生成的 URL 会不同。
- Trigger: 注册路径 /{id}，依次注册两个 BuildVarsFunc，第一个将 id 追加字符串 A，第二个将 id 追加字符串 B，均返回修改后的 map。调用 URL("id", "x")。
- Missing test: 断言 err == nil 且生成的 URL.Path == "/xAB"。补丁会生成 "/xBA"。
```diff
diff --git a/route.go b/route.go
index d10401e..40809e8 100644
--- a/route.go
+++ b/route.go
@@ -533,5 +533,5 @@ func (r *Route) BuildVarsFunc(f BuildVarsFunc) *Route {
 		old := r.buildVarsFunc
 		r.buildVarsFunc = func(m map[string]string) map[string]string {
-			return f(old(m))
+			return old(f(m))
 		}
 	} else {
```

## S20 | gorilla-mux | `route.go:632` | high | error_handling
- Test cmd: `go test -count=1 .`
- Title: 构建 URL 时静默丢弃生成失败的查询参数
- Explanation: 缺少必需的查询变量或变量值不符合约束时，URL 构建会跳过对应参数并返回成功。调用方得到的链接缺少必要的筛选条件，可能无法匹配原路由或展示错误的数据范围。
- Skeptic rationale: 原代码在查询参数构建失败时立即返回错误。补丁忽略该错误并跳过对应查询参数，最终可能返回缺少必需参数的 URL 和 nil 错误。
- Trigger: 创建路由 NewRouter().Path("/search").Queries("q", "{term}")，调用 URL()，不提供 term。
- Missing test: 断言返回的 URL 为 nil 且 err != nil。补丁会返回路径为 /search、RawQuery 为空的 URL，且 err == nil。
```diff
diff --git a/route.go b/route.go
index d10401e..ab4e284 100644
--- a/route.go
+++ b/route.go
@@ -631,5 +631,5 @@ func (r *Route) URL(pairs ...string) (*url.URL, error) {
 		var query string
 		if query, err = q.url(values); err != nil {
-			return nil, err
+			continue
 		}
 		queries = append(queries, query)
```

## S21 | httprouter | `router.go:432` | medium | 方法可用性判断
- Test cmd: `go test -count=1 .`
- Title: 将需要尾斜杠重定向的路由误判为可用方法
- Explanation: 计算 Allow 响应头时，重定向建议也会被视为精确匹配。例如仅注册 GET /items 时，POST /items/ 会从 404 变为 405，并错误地声明当前路径支持 GET。
- Skeptic rationale: 原实现仅将精确匹配到处理函数的方法计入 Allow。补丁还会计入仅能通过尾斜杠重定向匹配的方法，导致部分 404 响应变为 405。
- Trigger: 使用 New() 创建路由器，仅注册 GET /foo，然后发送 POST /foo/。GET 路由的 getValue 返回 handle=nil、tsr=true。
- Missing test: 通过 ServeHTTP 发送 POST /foo/，断言响应状态码为 404 且 Allow 头为空。补丁会返回 405，且 Allow 为 "GET, OPTIONS"。
```diff
diff --git a/router.go b/router.go
index 818448a..9e816da 100644
--- a/router.go
+++ b/router.go
@@ -430,6 +430,6 @@ func (r *Router) allowed(path, reqMethod string) (allow string) {
 			}
 
-			handle, _, _ := r.trees[method].getValue(path, nil)
-			if handle != nil {
+			handle, _, tsr := r.trees[method].getValue(path, nil)
+			if handle != nil || tsr {
 				// Add request method to list of allowed methods
 				allowed = append(allowed, method)
```

## S22 | httprouter | `router.go:482` | high | 重定向语义
- Test cmd: `go test -count=1 .`
- Title: POST 路径纠正错误使用 301 重定向
- Explanation: POST 请求触发尾斜杠或大小写纠正时，响应状态码从 308 变为 301。部分客户端跟随重定向时会将 POST 改为 GET，导致请求体丢失或提交操作未执行。
- Skeptic rationale: 补丁将 POST 请求的重定向状态码从 308 改为 301，影响尾斜杠重定向和路径修正重定向。
- Trigger: 使用 New() 创建路由器，注册 POST /foo，然后发送 POST /foo/，触发尾斜杠重定向。
- Missing test: 通过 ServeHTTP 发送 POST /foo/，断言响应状态码为 308 且 Location 为 "/foo"。补丁会返回 301。
```diff
diff --git a/router.go b/router.go
index 818448a..d214980 100644
--- a/router.go
+++ b/router.go
@@ -480,5 +480,5 @@ func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
 			// Moved Permanently, request with GET method
 			code := http.StatusMovedPermanently
-			if req.Method != http.MethodGet {
+			if req.Method != http.MethodGet && req.Method != http.MethodPost {
 				// Permanent Redirect, request with same method
 				code = http.StatusPermanentRedirect
```

## S23 | node-semver | `classes/semver.js:212` | medium | 参数校验缺失
- Test cmd: `(test -e node_modules || ln -s '/Users/leonevomap/.gemini/antigravity/brain/16aaf38e-da3c-4b6e-9668-de2a0f13b511/scratch/challenge-repos/node-semver/node_modules' node_modules) && npm test`
- Title: 禁用数字后缀时遗漏未提供标识符的校验
- Explanation: 对 1.2.3 调用 inc('prerelease', undefined, false) 时，原逻辑会拒绝无效参数，变异后却生成 1.2.4-0，违反调用方禁用数字后缀的要求。
- Skeptic rationale: 原实现拒绝所有假值标识符，补丁仅拒绝空字符串。当 identifier 为 undefined 且 identifierBase 为 false 时，原实现抛出异常，补丁返回版本 1.2.4-0。
- Trigger: new SemVer('1.2.3').inc('prerelease', undefined, false)
- Missing test: assert.throws(() => new SemVer('1.2.3').inc('prerelease', undefined, false), { message: 'invalid increment argument: identifier is empty' })
```diff
diff --git a/classes/semver.js b/classes/semver.js
index 5438127..763f4e3 100644
--- a/classes/semver.js
+++ b/classes/semver.js
@@ -210,5 +210,5 @@ class SemVer {
   inc (release, identifier, identifierBase) {
     if (release.startsWith('pre')) {
-      if (!identifier && identifierBase === false) {
+      if (identifier === '' && identifierBase === false) {
         throw new Error('invalid increment argument: identifier is empty')
       }
```

## S24 | rust-semver | `src/parse.rs:114` | high | missing_validation
- Test cmd: `cargo test`
- Title: 单个比较器解析时静默忽略后续约束
- Explanation: 调用 Comparator::from_str 解析 ">=1.0.0, <2.0.0" 时，原本应返回错误，变异后仅保留第一个比较器并返回成功。调用方可能因此接受超出指定上限的版本。
- Skeptic rationale: 单个 Comparator 解析后可能剩余以逗号开头的文本。原实现拒绝该输入，补丁会忽略逗号及其后的全部内容，返回第一个比较器。
- Trigger: Comparator::parse(">=1.0.0, <2.0.0")
- Missing test: assert!(Comparator::parse(">=1.0.0, <2.0.0").is_err());
```diff
diff --git a/src/parse.rs b/src/parse.rs
index 12e8840..8ae59e4 100644
--- a/src/parse.rs
+++ b/src/parse.rs
@@ -112,5 +112,5 @@ impl FromStr for Comparator {
         let text = text.trim_start_matches(' ');
         let (comparator, pos, rest) = comparator(text)?;
-        if !rest.is_empty() {
+        if !rest.is_empty() && !rest.starts_with(',') {
             let unexpected = rest.chars().next().unwrap();
             return Err(Error::new(ErrorKind::UnexpectedCharAfter(pos, unexpected)));
```

## S25 | rust-semver | `src/parse.rs:252` | medium | state_transition
- Test cmd: `cargo test`
- Title: 预发布标识符分段后未重置非数字状态
- Explanation: 前一个分段包含字母时，非数字标记会错误地延续到后续分段。例如 1.2.3-alpha.01 原本应触发前导零错误，变异后会被接受，导致非法预发布版本通过校验。
- Skeptic rationale: 删除重置操作后，前一段包含非数字字符会使 segment_has_nondigit 持续为 true，导致后续纯数字预发布段跳过前导零检查。原实现拒绝该版本，补丁会接受。
- Trigger: Version::parse("1.2.3-alpha.01")
- Missing test: assert!(Version::parse("1.2.3-alpha.01").is_err());
```diff
diff --git a/src/parse.rs b/src/parse.rs
index 12e8840..3abe0da 100644
--- a/src/parse.rs
+++ b/src/parse.rs
@@ -251,5 +251,4 @@ fn identifier(input: &str, pos: Position) -> Result<(&str, &str), Error> {
                     accumulated_len += 1;
                     segment_len = 0;
-                    segment_has_nondigit = false;
                 } else {
                     return Ok(input.split_at(accumulated_len));
```

## S26 | rust-semver | `src/eval.rs:157` | high | compatibility_rule
- Test cmd: `cargo test`
- Title: 错误放宽零主版本零次版本的兼容范围
- Explanation: 对于 ^0.0.3，原逻辑要求补丁版本保持为 3。变异后会进入允许补丁递增的分支，使 0.0.4 等原本不兼容的版本也能匹配。
- Skeptic rationale: 当主版本和次版本均为零且补丁版本大于零时，原实现要求补丁版本完全相同。修改后的条件会进入允许更高补丁版本的分支，使 ^0.0.1 错误匹配 0.0.2。
- Trigger: VersionReq::parse("^0.0.1").unwrap().matches(&Version::new(0, 0, 2))
- Missing test: assert!(!VersionReq::parse("^0.0.1").unwrap().matches(&Version::new(0, 0, 2)));
```diff
diff --git a/src/eval.rs b/src/eval.rs
index a3cedd8..3342547 100644
--- a/src/eval.rs
+++ b/src/eval.rs
@@ -155,5 +155,5 @@ fn matches_caret(cmp: &Comparator, ver: &Version) -> bool {
             return ver.patch > patch;
         }
-    } else if minor > 0 {
+    } else if minor > 0 || patch > 0 {
         if ver.minor != minor {
             return false;
```

## S27 | serde-json | `src/de.rs:146` | high | 错误处理
- Test cmd: `cargo test --test test --test stream --test map --test lexical --test debug --test regression`
- Title: 将输入结束检查时的读取错误视为正常结束
- Explanation: 当读取器成功提供一个完整 JSON 值，随后在检查剩余输入时发生 I/O 错误，反序列化仍会返回成功。调用方无法发现输入流读取失败。
- Skeptic rationale: unwrap_or(None) 会将检查尾部空白时发生的 I/O 错误视为正常 EOF，导致原本应失败的反序列化返回成功。
- Trigger: 使用自定义 std::io::Read，依次提供字节 true，随后返回 ErrorKind::Other，通过 serde_json::from_reader::<_, bool> 解析。
- Missing test: 断言解析结果为 Err 且 err.is_io() 为 true。补丁会返回 Ok(true)。
```diff
diff --git a/src/de.rs b/src/de.rs
index 835bb56..72fabb1 100644
--- a/src/de.rs
+++ b/src/de.rs
@@ -145,5 +145,5 @@ impl<'de, R: Read<'de>> Deserializer<R> {
     /// only has trailing whitespace.
     pub fn end(&mut self) -> Result<()> {
-        match tri!(self.parse_whitespace()) {
+        match self.parse_whitespace().unwrap_or(None) {
             Some(_) => Err(self.peek_error(ErrorCode::TrailingCharacters)),
             None => Ok(()),
```

## S28 | serde-json | `src/de.rs:351` | high | 状态恢复
- Test cmd: `cargo test --test test --test stream --test map --test lexical --test debug --test regression`
- Title: 解析 f32 后未恢复双精度模式
- Explanation: 启用 float_roundtrip 时，解析 f32 后会持续使用单精度模式。将 [1.0,16777217.0] 解析为 (f32, f64) 时，第二个值会被舍入为 16777216.0，造成静默精度损失。
- Skeptic rationale: 启用 float_roundtrip 后，解析 f32 结束时未重置 single_precision，导致同一反序列化器后续解析 f64 时仍使用 f32 精度。
- Trigger: 启用 float_roundtrip，调用 serde_json::from_str::<(f32, f64)>("[0.0,16777217.0]")。
- Missing test: 断言解析成功且元组第二个元素等于 16777217.0_f64。补丁会将其舍入为 16777216.0。
```diff
diff --git a/src/de.rs b/src/de.rs
index 835bb56..b169ab3 100644
--- a/src/de.rs
+++ b/src/de.rs
@@ -349,7 +349,5 @@ impl<'de, R: Read<'de>> Deserializer<R> {
     {
         self.single_precision = true;
-        let val = self.deserialize_number(visitor);
-        self.single_precision = false;
-        val
+        self.deserialize_number(visitor)
     }
```

## S29 | serde-json | `src/de.rs:452` | medium | 语法校验
- Test cmd: `cargo test --test test --test stream --test map --test lexical --test debug --test regression`
- Title: 错误接受大小写混合的 JSON 字面量
- Explanation: 字面量首字符之后的匹配变为忽略大小写，导致 tRUE、fAlse 和 nULL 等非法输入被接受，破坏严格 JSON 校验的一致性。
- Skeptic rationale: parse_ident 改为忽略 ASCII 大小写后，虽然首字符仍须为小写，但后续字符可以为大写，使非法 JSON 字面量被接受。
- Trigger: 调用 serde_json::from_str::<bool>("tRue")。
- Missing test: 断言解析结果为 Err，且 err.is_syntax() 为 true、err.column() 为 2。补丁会返回 Ok(true)。
```diff
diff --git a/src/de.rs b/src/de.rs
index 835bb56..e9838b0 100644
--- a/src/de.rs
+++ b/src/de.rs
@@ -450,5 +450,5 @@ impl<'de, R: Read<'de>> Deserializer<R> {
                 }
                 Some(next) => {
-                    if next != *expected {
+                    if !next.eq_ignore_ascii_case(expected) {
                         return Err(self.error(ErrorCode::ExpectedSomeIdent));
                     }
```

## S30 | testify | `assert/assertions.go:1462` | high | input_validation
- Test cmd: `go test -count=1 ./assert`
- Title: 数值误差断言忽略单侧转换失败
- Explanation: 仅当两个参数都无法转换时才报告错误。单侧转换失败会留下默认值 0，导致 InDelta(t, "invalid", 0, 0) 错误通过，掩盖输入类型异常。
- Skeptic rationale: 当仅一个参数无法转换为数值时，原实现直接失败。补丁会继续比较，并将转换失败的参数视为零，可能错误地返回 true。
- Trigger: InDelta(new(CollectT), "abc", 0, 0)
- Missing test: 在 assert 包内创建 c := new(CollectT)，断言 InDelta(c, "abc", 0, 0) 返回 false，且 len(c.errors) == 1、错误信息包含 "Parameters must be numerical"。补丁会返回 true 且不记录错误。
```diff
diff --git a/assert/assertions.go b/assert/assertions.go
index 166f637..03eeb6d 100644
--- a/assert/assertions.go
+++ b/assert/assertions.go
@@ -1460,5 +1460,5 @@ func InDelta(t TestingT, expected, actual interface{}, delta float64, msgAndArgs
 	bf, bok := toFloat(actual)
 
-	if !aok || !bok {
+	if !aok && !bok {
 		return Fail(t, "Parameters must be numerical", msgAndArgs...)
 	}
```

## S31 | uuid | `uuid.go:237` | high | 校验逻辑错误
- Test cmd: `go test -count=1 .`
- Title: 仅在两侧括号同时错误时拒绝输入
- Explanation: 对于长度为 38 且内部 UUID 合法的字符串，只要任意一侧括号正确，Validate 就会返回成功。缺少正确闭合括号或起始括号的输入将绕过格式校验。
- Skeptic rationale: 原实现只要任一端括号错误就返回 ErrInvalidBracketedFormat。补丁仅在两端都错误时返回该错误，导致单端括号错误且内部 UUID 合法的输入通过校验。
- Trigger: Validate("{550e8400-e29b-41d4-a716-446655440000]")
- Missing test: 分别测试 "{550e8400-e29b-41d4-a716-446655440000]" 和 "[550e8400-e29b-41d4-a716-446655440000}"，断言 Validate(s) == ErrInvalidBracketedFormat。补丁对这两个输入均返回 nil。
```diff
diff --git a/uuid.go b/uuid.go
index dc75cee..6536e71 100644
--- a/uuid.go
+++ b/uuid.go
@@ -235,5 +235,5 @@ func Validate(s string) error {
 	// UUID enclosed in braces
 	case 36 + 2:
-		if s[0] != '{' || s[len(s)-1] != '}' {
+		if s[0] != '{' && s[len(s)-1] != '}' {
 			return ErrInvalidBracketedFormat
 		}
```

## S32 | zap | `level.go:144` | high | shared_state
- Test cmd: `go test -count=1 .`
- Title: 配置反序列化破坏日志级别的共享状态
- Explanation: 成功解析新级别后重新分配原子变量。此前复制的 AtomicLevel 仍引用旧变量，导致配置对象显示新级别，而已经创建的日志器继续使用旧级别。
- Skeptic rationale: AtomicLevel 的值拷贝共享底层原子指针。原实现通过 SetLevel 更新共享值，补丁通过 NewAtomicLevelAt 分配新指针，导致已有副本仍保留旧级别。
- Trigger: 执行 a := NewAtomicLevelAt(InfoLevel)，然后 b := a，再调用 a.UnmarshalText([]byte("debug"))。
- Missing test: 断言 UnmarshalText 返回 nil，且 a.Level() 和 b.Level() 均为 DebugLevel。补丁下 b.Level() 仍为 InfoLevel。
```diff
diff --git a/level.go b/level.go
index 155b208..d573539 100644
--- a/level.go
+++ b/level.go
@@ -142,5 +142,5 @@ func (lvl *AtomicLevel) UnmarshalText(text []byte) error {
 	}
 
-	lvl.SetLevel(l)
+	*lvl = NewAtomicLevelAt(l)
 	return nil
 }
```
