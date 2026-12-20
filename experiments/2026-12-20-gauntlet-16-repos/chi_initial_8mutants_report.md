# siever · Mutation report

Semantic mutation score 75.0%  (6/8 caught)

KILLED 6 · TIMEOUT 0 · SURVIVED 2 · EQUIVALENT 0 · COMPILE_ERROR 0 · APPLY_ERROR 0

Baseline passed in 2784 ms · Timeout 30000 ms · codex · 8/8 generated · Skeptic on

Revision 7a71d40988a63728d8a700c0667325ed29fd3933 · tree.go, mux.go

ALERT · Surviving mutations to review — 2

## 1. KILLED · 正则路由拒绝单字符参数

tree.go:453 · high · boundary · 3334 ms

当参数后存在分隔符时，长度为 1 的合法正则参数也会被跳过。例如 /users/{id:\[0-9\]+}/profile 无法匹配 /users/7/profile，而两位数 ID 仍可正常匹配。

```diff
diff --git a/tree.go b/tree.go
index 33751dd..8bb2508 100644
--- a/tree.go
+++ b/tree.go
@@ -451,5 +451,5 @@ func (n *node) findRoute(rctx *Context, method methodTyp, path string) *node {
 						continue
 					}
-				} else if ntyp == ntRegexp && p == 0 {
+				} else if ntyp == ntRegexp && p <= 1 {
 					continue
 				}
```

```text
exit status 1
--- FAIL: TestMuxRegexpSuffixSlash (0.00s)
    --- FAIL: TestMuxRegexpSuffixSlash/single_segment (0.00s)
        mux_test.go:1721: response = 404 "404 page not found\n", want 200 "flat: [\"name\"] = [\"a\"]"
    --- FAIL: TestMuxRegexpSuffixSlash/deeper_route_fallback (0.00s)
        mux_test.go:1721: response = 404 "404 page not found\n", want 200 "nested: [\"category\" \"id\"] = [\"a\" \"b\"]"
--- FAIL: TestTreeRegexp (0.00s)
    tree_test.go:327: input [6]: find '/articles/1/run' expecting handler:0x10487dc30 , got:<nil>
    tree_test.go:330: input [6]: find '/articles/1/run' expecting paramKeys:(1)[op] , got:(0)[]
    tree_test.go:333: input [6]: find '/articles/1/run' expecting paramValues:(1)[1] , got:(0)[]
--- FAIL: TestTreeRegexMatchWholeParam (0.00s)
    tree_test.go:414: url /a/foo: expecting handler:0x10487dbc0 , got:<nil>
FAIL
FAIL	github.com/go-chi/chi/v5	1.301s
FAIL
```

## 2. KILLED · 父路由更新 404 处理器时反向覆盖子路由配置

mux.go:215 · high · state\_transition · 3724 ms

在挂载子路由后设置父路由的 404 处理器，会覆盖子路由已有的自定义处理器，同时使尚未配置处理器的子路由无法继承父级配置。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..c4fdf3f 100644
--- a/mux.go
+++ b/mux.go
@@ -213,5 +213,5 @@ func (mx *Mux) NotFound(handlerFn http.HandlerFunc) {
 	m.notFoundHandler = hFn
 	m.updateSubRoutes(func(subMux *Mux) {
-		if subMux.notFoundHandler == nil {
+		if subMux.notFoundHandler != nil {
 			subMux.NotFound(hFn)
 		}
```

```text
exit status 1
--- FAIL: TestMuxComplicatedNotFound (0.00s)
    --- FAIL: TestMuxComplicatedNotFound/pre (0.00s)
        mux_test.go:560: 404 page not found
            
    --- FAIL: TestMuxComplicatedNotFound/post (0.00s)
        mux_test.go:554: 404 page not found
            
FAIL
FAIL	github.com/go-chi/chi/v5	1.327s
FAIL
```

## 3. SURVIVED · 嵌套 With 中间件执行顺序颠倒

mux.go:255 · high · execution\_order · 3231 ms

连续调用 With(A).With(B) 时，生成的中间件列表变为 B、A。依赖 A 初始化请求上下文的 B 会提前执行，导致请求处理结果异常。

Skeptic — 嵌套调用 With 时，原实现将新增中间件追加到已有中间件之后，补丁颠倒了两组中间件的顺序，改变了执行顺序。

Trigger — 注册 mx.With(A).With(B).Get("/test", handler)，让 A 和 B 在调用 next 前分别记录自己的名称，然后发送 GET /test。

Missing test — 断言执行记录为 \["A", "B", "handler"\]。补丁会产生 \["B", "A", "handler"\]。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..9d57d4d 100644
--- a/mux.go
+++ b/mux.go
@@ -253,5 +253,5 @@ func (mx *Mux) With(middlewares ...func(http.Handler) http.Handler) Router {
 		copy(mws, mx.middlewares)
 	}
-	mws = append(mws, middlewares...)
+	mws = append(middlewares, mws...)
 
 	im := &Mux{
```

## 4. KILLED · 子路由查找失败时错误返回父级挂载模式

mux.go:399 · high · error\_handling · 3070 ms

子路由没有匹配路径时，Find 仍会返回父级通配模式。例如仅注册 /api/users 后，Match 对 /api/missing 也可能返回 true，导致路由预检结果与实际请求处理不一致。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..ca6de4d 100644
--- a/mux.go
+++ b/mux.go
@@ -398,5 +398,5 @@ func (mx *Mux) Find(rctx *Context, method, path string) string {
 		subPattern := node.subroutes.Find(rctx, method, rctx.RoutePath)
 		if subPattern == "" {
-			return ""
+			return pattern
 		}
 
```

```text
exit status 1
--- FAIL: TestMuxMatch (0.00s)
    mux_test.go:1966: not expecting to find match for route: HEAD /articles/10
--- FAIL: TestMuxFind (0.00s)
    mux_test.go:2061: not expecting to find pattern for route: HEAD /articles/10
FAIL
FAIL	github.com/go-chi/chi/v5	1.233s
FAIL
```

## 5. KILLED · 忽略原始编码路径导致参数分段错误

mux.go:463 · high · path\_normalization · 3345 ms

当 RawPath 包含编码斜杠时，路由匹配会使用解码后的路径。例如 /files/a%2Fb 会被拆成多个路径段，导致原本可匹配的 /files/{name} 返回 404 或命中其他路由。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..28e1719 100644
--- a/mux.go
+++ b/mux.go
@@ -461,5 +461,5 @@ func (mx *Mux) routeHTTP(w http.ResponseWriter, r *http.Request) {
 	if routePath == "" {
 		if r.URL.RawPath != "" {
-			routePath = r.URL.RawPath
+			routePath = r.URL.Path
 		} else {
 			routePath = r.URL.Path
```

```text
exit status 1
--- FAIL: TestEscapedURLParams (0.00s)
    mux_test.go:1806: identifier path parameter incorrect http:
    mux_test.go:1831: 
FAIL
FAIL	github.com/go-chi/chi/v5	1.817s
FAIL
```

## 6. SURVIVED · 路由分发忽略上下文中的请求方法覆盖

mux.go:476 · high · state\_transition · 3276 ms

中间件将 RouteMethod 从 POST 改为 PUT 后，路由仍按原始 POST 查找处理器。依赖方法覆盖的请求会进入错误的处理器或收到 405。

Skeptic — 原实现允许通过路由上下文的 RouteMethod 覆盖请求方法。补丁直接读取 r.Method，导致预先设置的路由方法失效。

Trigger — 使用 mx.Use 注册中间件，将 RouteContext(r.Context()).RouteMethod 设置为 "GET"，仅注册 GET /test 并返回 200，然后发送 POST /test。

Missing test — 断言响应状态码为 200，且 GET 处理器被调用。补丁会返回 405，GET 处理器不会执行。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..0a499ba 100644
--- a/mux.go
+++ b/mux.go
@@ -474,5 +474,5 @@ func (mx *Mux) routeHTTP(w http.ResponseWriter, r *http.Request) {
 		rctx.RouteMethod = r.Method
 	}
-	method, ok := methodMap[rctx.RouteMethod]
+	method, ok := methodMap[r.Method]
 	if !ok {
 		mx.MethodNotAllowedHandler().ServeHTTP(w, r)
```

## 7. KILLED · 唯一通配参数无法传递给挂载的子路由

mux.go:504 · high · boundary · 3357 ms

当挂载路径没有其他命名参数时，通配参数索引为 0。修改后 nextRoutePath 会返回根路径 /，导致 /api/users 被子路由按 / 处理。带有前置命名参数的挂载路径仍能正常工作。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..84d5c5c 100644
--- a/mux.go
+++ b/mux.go
@@ -502,5 +502,5 @@ func (mx *Mux) nextRoutePath(rctx *Context) string {
 	routePath := "/"
 	nx := len(rctx.routeParams.Keys) - 1 // index of last param in list
-	if nx >= 0 && rctx.routeParams.Keys[nx] == "*" && len(rctx.routeParams.Values) > nx {
+	if nx > 0 && rctx.routeParams.Keys[nx] == "*" && len(rctx.routeParams.Values) > nx {
 		routePath = "/" + rctx.routeParams.Values[nx]
 	}
```

```text
exit status 1
--- FAIL: TestMuxMounts (0.00s)
    mux_test.go:235: 404 page not found
        
--- FAIL: TestMuxNestedNotFound (0.00s)
    mux_test.go:379: sub 404 mw2
--- FAIL: TestMuxNestedMethodNotAllowed (0.00s)
    mux_test.go:482: 404 page not found
        
--- FAIL: TestMuxComplicatedNotFound (0.00s)
    --- FAIL: TestMuxComplicatedNotFound/pre (0.00s)
        mux_test.go:547: custom not-found
    --- FAIL: TestMuxComplicatedNotFound/post (0.00s)
        mux_test.go:547: custom not-found
--- FAIL: TestMuxBig (0.00s)
    mux_test.go:928: expected:/hubs/123 reqid:1 session:elvis got:404 page not found
--- FAIL: TestMuxSubroutesBasic (0.00s)
    mux_test.go:1167: expected:search-articles got:articles-list
--- FAIL: TestMuxSubroutes (0.00s)
    mux_test.go:1258: expected:account2 got:account1
--- FAIL: TestNestedGroups (0.00s)
    mux_test.go:1447: expected 4, got 404 page not found
    mux_test.go:1447: expected 5, got 404 page not found
    mux_test.go:1447: expected 6, got 404 page not found
--- FAIL: TestMuxRegexp3 (0.00s)
    mux_test.go:1690: 404 page not found
        
--- FAIL: TestMuxSubrouterWildcardParam (0.00s)
    mux_test.go:1752: 404 page not found
        
--- FAIL: TestMuxMatch (0.00s)
    mux_test.go:1961: expecting to find match for route: GET /users/1
--- FAIL: TestMuxFind (0.00s)
    mux_test.go:2056: expecting to find pattern /users/{id} for route: GET /users/1
FAIL
FAIL	github.com/go-chi/chi/v5	1.810s
FAIL
```

## 8. KILLED · 405 响应仅保留最后一个允许的方法

mux.go:535 · medium · response\_metadata · 3420 ms

对同时支持 GET 和 POST 的路径发送不支持的方法时，每次设置 Allow 都会覆盖之前的值。客户端只能获知其中一种可用方法，且具体保留的方法可能随遍历顺序变化。

```diff
diff --git a/mux.go b/mux.go
index 7cfc614..c60fd1f 100644
--- a/mux.go
+++ b/mux.go
@@ -533,5 +533,5 @@ func methodNotAllowedHandler(methodsAllowed ...methodTyp) func(w http.ResponseWr
 	return func(w http.ResponseWriter, r *http.Request) {
 		for _, m := range methodsAllowed {
-			w.Header().Add("Allow", reverseMethodMap[m])
+			w.Header().Set("Allow", reverseMethodMap[m])
 		}
 		w.WriteHeader(405)
```

```text
exit status 1
--- FAIL: TestMethodNotAllowed (0.00s)
    --- FAIL: TestMethodNotAllowed/Unregistered_Method (0.00s)
        mux_test.go:430: Allow header should contain 2 headers: GET, HEAD. Received:  [HEAD]
--- FAIL: TestQueryHTTPMethod (0.00s)
    mux_test.go:1928: Allow header should contain 2 headers: GET, QUERY. Received:  [QUERY]
FAIL
FAIL	github.com/go-chi/chi/v5	1.246s
FAIL
```
