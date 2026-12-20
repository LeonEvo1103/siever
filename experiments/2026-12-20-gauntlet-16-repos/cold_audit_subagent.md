# Siever 独立冷启动审计报告（Subagent）

已逐一核对全部 16 个仓库的真实源码、全仓测试文件及 CI/测试脚本（严格只读，未改动任何仓库文件）。结果很反直觉：**等价死代码真为 0 条，硬核真盲区多得吓人；但测试跑漏（D 级）和“对着单测钻空子”的刷题式变异也确实存在。**

## 一、S01–S32 逐条严苛核查打分表

| 编号 | 仓库 | 文件:行 | 评级 | 一句话毒辣实证理由 |
| :--- | :--- | :--- | :---: | :--- |
| S01 | chi | `tree.go:899` | **A** | 全仓 36 个测试文件里所有 `Walk` 回调全返回 `nil`，子路由报错被静默吞掉且中断后续遍历，导出 API 契约真盲区。 |
| S02 | cobra | `args.go:119` | **A** | `args_test.go` 对 `RangeArgs(2, 4)` 全程只测 1 个或 3 个参数，从未测边界 `len==4`，核心校验器经典 off-by-one 盲区。 |
| S03 | cobra | `command.go:1015` | **A** | 翻遍 `spf13/cobra` 全仓竟无一条单测覆盖 `RunE` 返回非 nil 错误并向上传播。 |
| S04 | cobra | `command.go:1144` | **B** | `ExecuteC` 入口必初始化 `c.ctx`，变异会无条件覆盖子命令预置的 `SetContext`，全仓未测；属边缘用法。 |
| S05 | cobra | `command.go:1197` | **A** | `command_test.go` 两个必填 flag 测试分别缺 2 个和 4 个 flag，竟从未测过最高频的“只缺 1 个必填 flag”场景。 |
| S06 | dayjs | `src/index.js:372` | **D** | `package.json` 的 `npm test` 明确跑 `TZ=Europe/London` + `test/timezone.test.js:32` (`Diff (DST)`)，直接击杀该变异；工具只跑了 4 个 jest 文件。 |
| S07 | dayjs | `src/index.js:402` | **D** | `test/locale.test.js:23` (`set locale for one instance only`) 逐行测了实例 `.locale(es)` 不污染全局，工具根本没跑这文件。 |
| S08 | gin | `tree.go:31` | **B** | `routes_test.go` 只测了精确匹配键和无关 `"wtf"`，没测大小写敏感；真实未测但 `==` 改 `EqualFold` 偏琐碎。 |
| S09 | gin | `context.go:112` | **A** | `context_test.go:335` (`TestContextReset`) 写了 `assert.Nil(t, c.Accepted)` 却忘了先赋值导致空测；真实 `sync.Pool` 复用 `Context` 会让后续请求的 `Accept` 协商全失效。 |
| S10 | gjson | `gjson.go:199` | **A** | `gjson_test.go` 30+ 条 `Uint()` 断言全是非负数，去掉 `i >= 0` 后 `Parse("-1").Uint()` 下溢成 `MaxUint64` 而非钳位为 0。 |
| S11 | gjson | `gjson.go:362` | **B** | 全仓所有 `r.Indexes` 断言都调顶层 `Get`，链式 `Result.Get` 的偏移修正循环从未被断言；偏小众。 |
| S12 | go-toml | `marshaler.go:261` | **B** | `marshaler_test.go:2624` 已用 `failWriter` 测 `(0, err)`，变异器硬塞 `&& n == 0` 专躲现有测试；属刷题式绕过。 |
| S13 | go-toml | `marshaler.go:1283` | **B** | 现有测试只测父子不同深度的字段遮蔽，未测同深度重名 `toml` tag 的“first wins”契约；罕见场景。 |
| S14 | go-toml | `marshaler.go:1509` | **B** | `marshaler_test.go:2175` 只测了正偏移 `3661`/`30`，漏测负偏移；非整分钟负时区实务偏门。 |
| S15 | golang-lru | `simplelru/lru.go:25` | **A** | 全仓 `go test ./...` 从未测 `NewLRU(0, ...)`，放行后 0 容量缓存每次 `Add` 都自逐出，核心构造边界盲区。 |
| S16 | golang-lru | `simplelru/lru.go:53` | **A** | 全仓所有 `Add` 测试都写 `Add(i, i)` 或 `struct{}{}`，删掉 `ent.Value = value` 让缓存覆盖彻底瘫痪，测试竟全绿。 |
| S17 | golang-lru | `lru.go:153` | **A** | `TestLRUPeekOrAdd` 调完 `Add(1, 1)` 又传 `PeekOrAdd(1, 1)`，新旧值相等导致返回值 `previous` 契约形同虚设。 |
| S18 | gorilla-mux | `route.go:58` | **A** | 全仓测试几乎都按 `.Path().Methods()` 顺序注册，`.Methods("POST").Path("/users")` 时 `break` 会让 `GET /other` 错返 405 而非 404。 |
| S19 | gorilla-mux | `route.go:535` | **B** | `TestBuildVarsFunc` 父子回调改了互不重叠的 `v1`/`v2` 键导致顺序颠倒无感；次要特性。 |
| S20 | gorilla-mux | `route.go:632` | **A** | 注释明文规定所有路由变量必填，全仓零测试覆盖 `Route.URL()` 缺 `Queries` 变量报错，变异后静默丢弃 query 参数且返回 `nil` 错。 |
| S21 | httprouter | `router.go:432` | **B** | 未测 `GET /foo` 下 `POST /foo/` 尾斜杠不匹配错返 405；真实但偏边缘。 |
| S22 | httprouter | `router.go:482` | **B** | `router_test.go:454` 已用 `PATCH` 测过非 GET 返 308，变异器硬加 `&& req.Method != http.MethodPost` 绕过现有测试。 |
| S23 | node-semver | `classes/semver.js:212` | **B** | 测试已测过 `''` + `false` 抛错，变异器收窄为 `identifier === ''` 钻 `undefined` 空子；真实但偏窄。 |
| S24 | rust-semver | `src/parse.rs:114` | **B** | `test_version_req.rs:403` 已测尾随非法字符，变异器硬塞 `&& !rest.starts_with(',')` 绕过。 |
| S25 | rust-semver | `src/parse.rs:252` | **A** | 全仓只测了首段前导零 `1.2.3-01`，漏测非数字段后的数字段 `1.2.3-alpha.01`，删掉重置后放行非法 SemVer 2.0。 |
| S26 | rust-semver | `src/eval.rs:157` | **A** | `test_version_req.rs:247` 对 `^0.0.2` 只测了不匹配 `0.0.1`，忘测不匹配 `0.0.3`，炸毁 Cargo `0.0.x` 核心规则。 |
| S27 | serde-json | `src/de.rs:146` | **B** | `FailReader` 只测了首字节 I/O 报错，从未测完整值之后 `end()` 扫尾部空白时发生 I/O 错。 |
| S28 | serde-json | `src/de.rs:351` | **D** | `do_deserialize_f32` 被 `#[cfg(feature = "float_roundtrip")]` 门控，工具未传 `--features float_roundtrip`，变异函数压根没编译。 |
| S29 | serde-json | `src/de.rs:452` | **B** | 外层 `match b't'/'f'/'n'` 仍拒绝 `"True"`/`"TRUE"`，变异仅放行 `"tRue"`/`"fAlse"`/`"nUll"` 怪异混写。 |
| S30 | testify | `assert/assertions.go:1462` | **A** | 全仓只测了双非数字 `InDelta("", nil, 1)`，从未测单边非数字；`||` 改 `&&` 后 `InDelta(t, "abc", 0, 0)` 静默通过。 |
| S31 | uuid | `uuid.go:237` | **A** | `TestValidate` 只测了双边都错的 `[...]`，漏测单边错 `{...]`/`[...}`，`||` 改 `&&` 后放行畸形带括号 UUID。 |
| S32 | zap | `level.go:144` | **A** | `AtomicLevel` 值拷贝共享底层 `*atomic.Int32` 是热更新日志级别的核心契约，变异后 `UnmarshalText` 重分配指针导致共享副本失联且引入竞态。 |

## 二、汇总统计
- **A 级**：16 / 32（50.0%）
- **B 级**：13 / 32（40.6%）
- **C 级**：0 / 32（0.0%）
- **D 级**：3 / 32（9.4%）
- **真实未测覆盖率 (A + B)**：29 / 32（90.6%）

## 三、关键修复建议
1. **强制测试完整性 + 编译/覆盖硬门禁**：自动对齐仓库完整测试矩阵，未编译/未覆盖的变异绝不报 `SURVIVED`。
2. **抑制“刷题式绕过变异”**：禁止 Mutator 凭空往代码里塞针对单一输入的豁免子句，只允许真实缺陷模式。
3. **端到端 Red-Green 单测自证**：自动把最小单测跑出“原版绿 + 变异版红”，直接吐出可提 PR 的 test diff。
