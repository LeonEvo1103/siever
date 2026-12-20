# Anonymized Mutation Diff Pool (Experiment C)

## C001 · labstack/echo · `router.go`

```diff
diff --git a/router.go b/router.go
index c30c8aa..a0f15c5 100644
--- a/router.go
+++ b/router.go
@@ -558,5 +558,5 @@ func (r *DefaultRouter) Add(route Route) (RouteInfo, error) {
 
 			paramNames = append(paramNames, path[j:i])
-			paramMarkers = append(paramMarkers, j-1)
+			paramMarkers = append(paramMarkers, len([]rune(path[:j-1])))
 			path = path[:j] + path[i:]
 			i, lcpIndex = j, len(path)
```

## C002 · labstack/echo · `context.go`

```diff
diff --git a/context.go b/context.go
index 07b24e0..c633852 100644
--- a/context.go
+++ b/context.go
@@ -301,5 +301,5 @@ func (c *context) RealIP() string {
 	}
 	// Forwarding headers are client-controlled unless a trusted proxy extractor is configured.
-	return extractIP(c.request)
+	return ExtractIPFromRealIPHeader()(c.request)
 }
```

## C003 · gofiber/fiber · `middleware/csrf/csrf.go`

```diff
diff --git a/middleware/csrf/csrf.go b/middleware/csrf/csrf.go
index ac88627a..a2d1fa3d 100644
--- a/middleware/csrf/csrf.go
+++ b/middleware/csrf/csrf.go
@@ -307,5 +307,5 @@ func setCSRFCookie(c fiber.Ctx, cfg *Config, token string, expires time.Time) {
 		Value:    token,
 		Domain:   cfg.CookieDomain,
-		Path:     cfg.CookiePath,
+		Path:     "/",
 		Secure:   cfg.CookieSecure,
 		HTTPOnly: cfg.CookieHTTPOnly,
```

## C004 · github/github-mcp-server · `internal/oauth/manager.go`

```diff
diff --git a/internal/oauth/manager.go b/internal/oauth/manager.go
index ef3b5de..64a454e 100644
--- a/internal/oauth/manager.go
+++ b/internal/oauth/manager.go
@@ -171,5 +171,5 @@ func (m *Manager) accessToken() (string, uint64) {
 			// source only on terminal grant/client errors so transient failures can
 			// recover if the token endpoint comes back.
-			if m.tokenGeneration == generation {
+			if m.tokenGeneration >= generation {
 				if isTerminalRefreshError(err) {
 					m.source = nil
```

## C005 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..b1c434ad 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -120,4 +120,5 @@ func isReadConnResetError(err error) bool {
 	}
 
-	return isReadConnResetError(oerr.Err)
+	inner, ok := errors.AsType[*net.OpError](oerr.Err)
+	return ok && inner.Op == "read" && errors.Is(inner.Err, errConnReset)
 }
```

## C006 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..dee7495 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -75,9 +75,9 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 		var pder ProblemErrorer
 		switch {
-		case errors.As(err, &pe):
 		case errors.As(err, &pder):
 			if pe = pder.ProblemError(); pe == nil {
 				pe = &ProblemError{}
 			}
+		case errors.As(err, &pe):
 		default:
 			pe = &ProblemError{}
```

## C007 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/build.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/build.go b/pkg/provider/kubernetes/ingress-nginx/build.go
index 16571866..f4a2b5c9 100644
--- a/pkg/provider/kubernetes/ingress-nginx/build.go
+++ b/pkg/provider/kubernetes/ingress-nginx/build.go
@@ -917,5 +917,5 @@ func (p *Provider) applyDefaultBackendAuth(namespace string, cfg IngressConfig,
 // backend applies, buildCustomHTTPErrors falls back to the provider-level one.
 func (p *Provider) resolveDefaultBackendCustomErrors(mc *model, namespace string, cfg IngressConfig, loc *location) {
-	if len(ptr.Deref(cfg.CustomHTTPErrors, nil)) == 0 {
+	if len(ptr.Deref(cfg.CustomHTTPErrors, nil)) <= 1 {
 		return
 	}
```

## C008 · gofiber/fiber · `middleware/cache/cachecontrol.go`

```diff
diff --git a/middleware/cache/cachecontrol.go b/middleware/cache/cachecontrol.go
index b6e66c49..3decd7a4 100644
--- a/middleware/cache/cachecontrol.go
+++ b/middleware/cache/cachecontrol.go
@@ -139,5 +139,5 @@ func parseResponseCacheControl(cc []byte) responseCacheControl {
 			if v, ok := parseUintDirective(value); ok {
 				parsed.maxAgeSet = true
-				parsed.maxAge = min(v, maxDeltaSeconds)
+				parsed.maxAge = min(uint64(uint32(v)), maxDeltaSeconds)
 			}
 		case utils.EqualFold(utils.UnsafeString(key), "s-maxage"):
```

## C009 · github/github-mcp-server · `pkg/github/repositories_helper.go`

```diff
diff --git a/pkg/github/repositories_helper.go b/pkg/github/repositories_helper.go
index 187ea67..96b3725 100644
--- a/pkg/github/repositories_helper.go
+++ b/pkg/github/repositories_helper.go
@@ -244,5 +244,5 @@ func gitBlobSHAMatches(content []byte, sha string) bool {
 
 func hashGitBlob(h hash.Hash, content []byte) string {
-	_, _ = fmt.Fprintf(h, "blob %d\x00", len(content))
+	_, _ = fmt.Fprintf(h, "blob %d\x00", utf8.RuneCount(content))
 	_, _ = h.Write(content)
 	return hex.EncodeToString(h.Sum(nil))
```

## C010 · gohugoio/hugo · `markup/highlight/config.go`

```diff
diff --git a/markup/highlight/config.go b/markup/highlight/config.go
index 92515c4a..ab7c91c8 100644
--- a/markup/highlight/config.go
+++ b/markup/highlight/config.go
@@ -96,5 +96,5 @@ func (cfg Config) toHTMLOptions() ([]html.Option, error) {
 
 	if cfg.LineAnchors != "" {
-		lineAnchors = cfg.LineAnchors + "-"
+		lineAnchors = strings.ReplaceAll(cfg.LineAnchors, "&", "&amp;") + "-"
 	}
```

## C011 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..9861b3e 100644
--- a/json.go
+++ b/json.go
@@ -50,5 +50,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 	defer func() {
 		// Do not return oversized buffers to the pool — they would pin memory.
-		if buf.Cap() <= maxPooledJSONBuf {
+		if buf.Cap() > maxPooledJSONBuf {
 			jsonBufPool.Put(buf)
 		}
```

## C012 · gofiber/fiber · `middleware/openapi/schema.go`

```diff
diff --git a/middleware/openapi/schema.go b/middleware/openapi/schema.go
index 859f5bba..5c245049 100644
--- a/middleware/openapi/schema.go
+++ b/middleware/openapi/schema.go
@@ -702,5 +702,5 @@ func applyValidateTag(field *reflect.StructField, schema map[string]any) bool {
 	rules.top = true
 	// Only a JSON body quotes the number; a parameter schema keeps its numeric type.
-	rules.numeric = quotedNumber(field) && schema[schemaKeyType] == schemaTypeString
+	rules.numeric = quotedNumber(field) && schema[schemaKeyType] != schemaTypeInteger
 	required := false
 	inKeys := false
```

## C013 · cli/cli · `pkg/cmd/auth/logout/logout.go`

```diff
diff --git a/pkg/cmd/auth/logout/logout.go b/pkg/cmd/auth/logout/logout.go
index eabb3fd22..21d0c6fbe 100644
--- a/pkg/cmd/auth/logout/logout.go
+++ b/pkg/cmd/auth/logout/logout.go
@@ -84,5 +84,5 @@ func NewCmdLogout(f *cmdutil.Factory, runF func(*LogoutOptions) error) *cobra.Co
 		`),
 		RunE: func(cmd *cobra.Command, args []string) error {
-			opts.Context = cmd.Context()
+			opts.Context = context.Background()
 			if runF != nil {
 				return runF(opts)
```

## C014 · labstack/echo · `bind.go`

```diff
diff --git a/bind.go b/bind.go
index 87fe1e7..dd4ceda 100644
--- a/bind.go
+++ b/bind.go
@@ -138,5 +138,5 @@ func (b *DefaultBinder) Bind(c *Context, target any) error {
 	if err := bindPathAndQuery(c, target); err != nil {
 		req := c.Request()
-		if !errors.Is(err, errUnsupportedBindMapValue) || req.ContentLength == 0 {
+		if !errors.Is(err, errUnsupportedBindMapValue) || req.ContentLength <= 0 {
 			return err
 		}
```

## C015 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..580a50f 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -83,6 +83,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 			pe = &ProblemError{}
 
-			var sc HTTPStatusCoder
-			if errors.As(err, &sc) {
+			if sc, ok := err.(HTTPStatusCoder); ok {
 				pe.Status = sc.StatusCode()
 			}
```

## C016 · cli/cli · `internal/skills/registry/registry.go`

```diff
diff --git a/internal/skills/registry/registry.go b/internal/skills/registry/registry.go
index e9e0c21c8..1a9651776 100644
--- a/internal/skills/registry/registry.go
+++ b/internal/skills/registry/registry.go
@@ -96,4 +96,5 @@ var Agents = []AgentHost{
 		UserDir:    ".gemini/antigravity-cli/skills",
 	},
+	{ID: "antigravity-cli", Name: "Antigravity CLI", ProjectDir: sharedProjectSkillsDir, UserDir: ".gemini/antigravity-cli/skills"},
 	{
 		// https://antigravity.google/docs/skills
```

## C017 · gohugoio/hugo · `markup/highlight/highlight.go`

```diff
diff --git a/markup/highlight/highlight.go b/markup/highlight/highlight.go
index 015f095b..ab98cd8b 100644
--- a/markup/highlight/highlight.go
+++ b/markup/highlight/highlight.go
@@ -221,5 +221,5 @@ func highlight(fw hugio.FlexiWriter, code, lang string, attributes []attributes.
 	lexer = chroma.Coalesce(lexer)
 
-	iterator, err := lexer.Tokenise(code)
+	iterator, err := lexer.Tokenise(strings.TrimSpace(code))
 	if err != nil {
 		return 0, 0, err
```

## C018 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/build.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/build.go b/pkg/provider/kubernetes/ingress-nginx/build.go
index 16571866..9fb421b8 100644
--- a/pkg/provider/kubernetes/ingress-nginx/build.go
+++ b/pkg/provider/kubernetes/ingress-nginx/build.go
@@ -531,5 +531,5 @@ func (p *Provider) build(ctx context.Context, ingressClasses []*netv1.IngressCla
 					if err := p.applyDefaultBackendAuth(ing.Namespace, ing.config, loc); err != nil {
 						logger.Error().Err(err).Msg("Cannot resolve auth secret for default backend, skipping ingress")
-						continue
+						break
 					}
 					p.resolveDefaultBackendCustomErrors(mc, ing.Namespace, ing.config, loc)
```

## C019 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..b6b64f28 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -120,4 +120,4 @@ func isReadConnResetError(err error) bool {
 	}
 
-	return isReadConnResetError(oerr.Err)
+	return errors.Is(oerr.Err, errConnReset)
 }
```

## C020 · github/github-mcp-server · `pkg/github/pullrequests.go`

```diff
diff --git a/pkg/github/pullrequests.go b/pkg/github/pullrequests.go
index 19885ca..15dd3cd 100644
--- a/pkg/github/pullrequests.go
+++ b/pkg/github/pullrequests.go
@@ -2270,5 +2270,5 @@ func getPendingPullRequestReviewForViewer(ctx context.Context, client *githubv4.
 		}
 
-		if !getPendingReviewsQuery.Repository.PullRequest.Reviews.PageInfo.HasNextPage {
+		if !getPendingReviewsQuery.Repository.PullRequest.Reviews.PageInfo.HasNextPage || vars["after"] != (*githubv4.String)(nil) {
 			return nil, utils.NewToolResultError("No pending review found for the viewer")
 		}
```

## C021 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..75e5dda6 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1117,5 +1117,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 	}
 	if _, filed := d.values[key]; !filed && len(values) > 0 &&
-		(!enableSplitting || !slices.ContainsFunc(values, hasComma)) {
+		(!enableSplitting || !hasComma(values[0])) {
 		// Clipped, so that a later append for the same key copies the slice.
 		d.values[key] = slices.Clip(values)
```

## C022 · cli/cli · `pkg/cmd/auth/logout/logout.go`

```diff
diff --git a/pkg/cmd/auth/logout/logout.go b/pkg/cmd/auth/logout/logout.go
index eabb3fd22..21d0c6fbe 100644
--- a/pkg/cmd/auth/logout/logout.go
+++ b/pkg/cmd/auth/logout/logout.go
@@ -84,5 +84,5 @@ func NewCmdLogout(f *cmdutil.Factory, runF func(*LogoutOptions) error) *cobra.Co
 		`),
 		RunE: func(cmd *cobra.Command, args []string) error {
-			opts.Context = cmd.Context()
+			opts.Context = context.Background()
 			if runF != nil {
 				return runF(opts)
```

## C023 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..4d25289 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -91,5 +91,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 			if errors.As(err, &he) {
 				pe.Detail = he.Message
-				if exposeError {
+				if exposeError || pe.Detail == "" {
 					if wrapped := he.Unwrap(); wrapped != nil {
 						if pe.Detail == "" {
```

## C024 · gofiber/fiber · `binder/form.go`

```diff
diff --git a/binder/form.go b/binder/form.go
index 246bf2d8..158393b5 100644
--- a/binder/form.go
+++ b/binder/form.go
@@ -103,5 +103,5 @@ func (b *FormBinding) bindMultipart(req *fasthttp.Request, out any) error {
 			err = data.bindValues(b.Name(), out, key, values, b.EnableSplitting)
 		} else {
-			err = data.bindAll(b.Name(), out, key, values, b.EnableSplitting, true)
+			err = data.bindAll(b.Name(), out, key, values, b.EnableSplitting, false)
 		}
 		if err != nil {
```

## C025 · gofiber/fiber · `middleware/csrf/csrf.go`

```diff
diff --git a/middleware/csrf/csrf.go b/middleware/csrf/csrf.go
index ac88627a..8069c961 100644
--- a/middleware/csrf/csrf.go
+++ b/middleware/csrf/csrf.go
@@ -306,5 +306,5 @@ func setCSRFCookie(c fiber.Ctx, cfg *Config, token string, expires time.Time) {
 		Name:     cfg.CookieName,
 		Value:    token,
-		Domain:   cfg.CookieDomain,
+		Domain:   "",
 		Path:     cfg.CookiePath,
 		Secure:   cfg.CookieSecure,
```

## C026 · gofiber/fiber · `middleware/session/middleware.go`

```diff
diff --git a/middleware/session/middleware.go b/middleware/session/middleware.go
index e4160916..6a1b6877 100644
--- a/middleware/session/middleware.go
+++ b/middleware/session/middleware.go
@@ -841,5 +841,5 @@ func restoreMiddlewareContext(c fiber.Ctx, outer *Middleware) {
 	valuesMu.Lock()
 	defer valuesMu.Unlock()
-	fiber.StoreInContext(c, sessionIDContextKey, id)
+	ctxlocal.Set(c, sessionIDContextKey, id)
 	fiber.StoreInContext(c, middlewareContextKey, outer)
 }
```

## C027 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index 29420679..0d9ee737 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -860,5 +860,5 @@ func applyRewriteTargetConfiguration(rulePath, routerName string, ingressConfig
 	}
 
-	rt.Middlewares = append(rt.Middlewares, rewriteTargetMiddlewareName)
+	rt.Middlewares = []string{rewriteTargetMiddlewareName}
 }
```

## C028 · gohugoio/hugo · `commands/hugobuilder.go`

```diff
diff --git a/commands/hugobuilder.go b/commands/hugobuilder.go
index a3b9b99b..0a712b5f 100644
--- a/commands/hugobuilder.go
+++ b/commands/hugobuilder.go
@@ -757,5 +757,5 @@ type fullRebuildScheduler struct {
 
 func newFullRebuildScheduler() *fullRebuildScheduler {
-	return &fullRebuildScheduler{sem: semaphore.NewWeighted(1)}
+	return &fullRebuildScheduler{sem: semaphore.NewWeighted(2)}
 }
```

## C029 · gofiber/fiber · `middleware/session/middleware.go`

```diff
diff --git a/middleware/session/middleware.go b/middleware/session/middleware.go
index e4160916..cac89cde 100644
--- a/middleware/session/middleware.go
+++ b/middleware/session/middleware.go
@@ -838,8 +838,6 @@ func restoreMiddlewareContext(c fiber.Ctx, outer *Middleware) {
 		return
 	}
-	id := outer.Session.ID() // before valuesMu, which is never held around the lock of a session
 	valuesMu.Lock()
 	defer valuesMu.Unlock()
-	fiber.StoreInContext(c, sessionIDContextKey, id)
 	fiber.StoreInContext(c, middlewareContextKey, outer)
 }
```

## C030 · d2lang/d2 · `internal/d2layouts/d2grid/diagonal_routes.go`

```diff
diff --git a/internal/d2layouts/d2grid/diagonal_routes.go b/internal/d2layouts/d2grid/diagonal_routes.go
index 54be2b4f5..ca0157f74 100644
--- a/internal/d2layouts/d2grid/diagonal_routes.go
+++ b/internal/d2layouts/d2grid/diagonal_routes.go
@@ -125,5 +125,5 @@ func (p *loopPlan) clearLine(e *d2graph.Edge, path geo.Route, old, other *geo.Po
 				}
 			}
-			if s.Intersects(wire) && (old == nil || !crossesLane(wire, old, other) || !crossesLane(wire, a, b)) {
+			if s.Intersects(wire) && old != nil && (!crossesLane(wire, old, other) || !crossesLane(wire, a, b)) {
 				return false
 			}
```

## C031 · github/github-mcp-server · `pkg/github/pullrequests.go`

```diff
diff --git a/pkg/github/pullrequests.go b/pkg/github/pullrequests.go
index 19885ca..b1a855b 100644
--- a/pkg/github/pullrequests.go
+++ b/pkg/github/pullrequests.go
@@ -2264,5 +2264,5 @@ func getPendingPullRequestReviewForViewer(ctx context.Context, client *githubv4.
 
 		for _, review := range getPendingReviewsQuery.Repository.PullRequest.Reviews.Nodes {
-			if review.Author.id() == getViewerQuery.Viewer.ID {
+			if review.Author.id() == nil || review.Author.id() == getViewerQuery.Viewer.ID {
 				reviewID := review.ID
 				return &reviewID, nil
```

## C032 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..1f96a31 100644
--- a/json.go
+++ b/json.go
@@ -50,5 +50,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 	defer func() {
 		// Do not return oversized buffers to the pool — they would pin memory.
-		if buf.Cap() <= maxPooledJSONBuf {
+		if buf.Len() <= maxPooledJSONBuf {
 			jsonBufPool.Put(buf)
 		}
```

## C033 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..6b112df 100644
--- a/json.go
+++ b/json.go
@@ -57,5 +57,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 		return ErrBadRequest.Wrap(err)
 	}
-	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
+	if err := json.Unmarshal(buf.Bytes(), &target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}
```

## C034 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..8ee29446 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1129,5 +1129,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 
 func hasComma(s string) bool {
-	return strings.IndexByte(s, ',') >= 0
+	return strings.IndexByte(s, ',') > 0
 }
```

## C035 · cli/cli · `pkg/cmd/auth/logout/logout.go`

```diff
diff --git a/pkg/cmd/auth/logout/logout.go b/pkg/cmd/auth/logout/logout.go
index eabb3fd22..ded6b0ed6 100644
--- a/pkg/cmd/auth/logout/logout.go
+++ b/pkg/cmd/auth/logout/logout.go
@@ -41,5 +41,5 @@ func NewCmdLogout(f *cmdutil.Factory, runF func(*LogoutOptions) error) *cobra.Co
 		GitClient:          f.GitClient,
 		Prompter:           f.Prompter,
-		OAuthAppHttpClient: f.OAuthAppHttpClient,
+		OAuthAppHttpClient: nil,
 	}
```

## C036 · github/github-mcp-server · `internal/oauth/manager.go`

```diff
diff --git a/internal/oauth/manager.go b/internal/oauth/manager.go
index ef3b5de..d45aae2 100644
--- a/internal/oauth/manager.go
+++ b/internal/oauth/manager.go
@@ -203,5 +203,4 @@ func (m *Manager) accessToken() (string, uint64) {
 		}
 		m.refreshErrLogged = false
-		flight.token = tok.AccessToken
 		m.mu.Unlock()
 		close(flight.done)
```

## C037 · github/github-mcp-server · `pkg/github/pullrequests.go`

```diff
diff --git a/pkg/github/pullrequests.go b/pkg/github/pullrequests.go
index 19885ca..0e32425 100644
--- a/pkg/github/pullrequests.go
+++ b/pkg/github/pullrequests.go
@@ -2256,5 +2256,5 @@ func getPendingPullRequestReviewForViewer(ctx context.Context, client *githubv4.
 		}
 
-		if err := client.Query(ctx, &getPendingReviewsQuery, vars); err != nil {
+		if err := client.Query(ctx, &getPendingReviewsQuery, vars); err != nil && len(getPendingReviewsQuery.Repository.PullRequest.Reviews.Nodes) == 0 {
 			return nil, ghErrors.NewGitHubGraphQLErrorResponse(ctx,
 				"failed to get pending pull request reviews",
```

## C038 · d2lang/d2 · `d2ir/compile.go`

```diff
diff --git a/d2ir/compile.go b/d2ir/compile.go
index 2ae7f77a7..e425056aa 100644
--- a/d2ir/compile.go
+++ b/d2ir/compile.go
@@ -3001,5 +3001,5 @@ func (c *compiler) _compileField(f *Field, refctx *RefContext) {
 				return
 			}
-			c.extendNearKeys(n, n, BoardIDA(f))
+			c.extendNearKeys(n, n, BoardIDA(ParentField(ParentMap(f))))
 			overlayMapIndexed(f.Map(), n)
 			impDir := refctx.Key.Value.Import.Dir()
```

## C039 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..8efd2c8 100644
--- a/json.go
+++ b/json.go
@@ -54,5 +54,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 		}
 	}()
-	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+	if n, err := buf.ReadFrom(c.Request().Body); err != nil && n == 0 {
 		return ErrBadRequest.Wrap(err)
 	}
```

## C040 · d2lang/d2 · `d2ir/compile.go`

```diff
diff --git a/d2ir/compile.go b/d2ir/compile.go
index 2ae7f77a7..b4e51c743 100644
--- a/d2ir/compile.go
+++ b/d2ir/compile.go
@@ -1866,5 +1866,5 @@ func (c *compiler) compileMapWithChecks(dst *Map, ast, scopeAST *d2ast.Map, chec
 				return
 			}
-			c.extendNearKeys(impn.Map(), impn.Map(), BoardIDA(ParentField(dst)))
+			c.extendNearKeys(impn.Map(), dst, BoardIDA(ParentField(dst)))
 			if impnf, ok := impn.(*Field); ok {
 				if dstf := ParentField(dst); dstf != nil {
```

## C041 · labstack/echo · `bind.go`

```diff
diff --git a/bind.go b/bind.go
index 87fe1e7..7346fc0 100644
--- a/bind.go
+++ b/bind.go
@@ -144,5 +144,5 @@ func (b *DefaultBinder) Bind(c *Context, target any) error {
 		// own decoders, and BindBody handles unsupported media types.
 		switch bindBodyMediaType(req) {
-		case MIMEApplicationForm, MIMEMultipartForm:
+		case MIMEApplicationForm:
 			return err
 		}
```

## C042 · labstack/echo · `bind.go`

```diff
diff --git a/bind.go b/bind.go
index 87fe1e7..a35a745 100644
--- a/bind.go
+++ b/bind.go
@@ -250,5 +250,5 @@ func bindData(destination any, data map[string][]string, tag string, dataFiles m
 		keyType, elemType := typ.Key(), typ.Elem()
 		stringType := reflect.TypeFor[string]()
-		bindsSlice := elemType.Kind() == reflect.Slice && reflect.TypeFor[[]string]().AssignableTo(elemType)
+		bindsSlice := elemType.Kind() == reflect.Slice && elemType.Elem().Kind() == reflect.String
 		if !bindsSlice && !stringType.AssignableTo(elemType) {
 			return errUnsupportedBindMapValue
```

## C043 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..84c93f9 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -115,5 +115,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 		}
 
-		c.Response().Header().Set(HeaderContentType, MIMEApplicationProblemJSON)
+		c.Response().Header().Add(HeaderContentType, MIMEApplicationProblemJSON)
 
 		var cErr error
```

## C044 · gohugoio/hugo · `commands/hugobuilder.go`

```diff
diff --git a/commands/hugobuilder.go b/commands/hugobuilder.go
index a3b9b99b..9c229a7d 100644
--- a/commands/hugobuilder.go
+++ b/commands/hugobuilder.go
@@ -764,5 +764,5 @@ func (s *fullRebuildScheduler) busy() bool {
 		return true
 	}
-	s.sem.Release(1)
+	s.sem.Release(0)
 	return false
 }
```

## C045 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..6b112df 100644
--- a/json.go
+++ b/json.go
@@ -57,5 +57,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 		return ErrBadRequest.Wrap(err)
 	}
-	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
+	if err := json.Unmarshal(buf.Bytes(), &target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}
```

## C046 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..e697d32a 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -111,5 +111,5 @@ func isSocketNotConnectedError(err error) bool {
 // as io.Copy relies on (*net.TCPConn).ReadFrom or (*net.TCPConn).WriteTo when available.
 func isReadConnResetError(err error) bool {
-	oerr, ok := errors.AsType[*net.OpError](err)
+	oerr, ok := err.(*net.OpError)
 	if !ok {
 		return false
```

## C047 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..84c93f9 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -115,5 +115,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 		}
 
-		c.Response().Header().Set(HeaderContentType, MIMEApplicationProblemJSON)
+		c.Response().Header().Add(HeaderContentType, MIMEApplicationProblemJSON)
 
 		var cErr error
```

## C048 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..580a50f 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -83,6 +83,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 			pe = &ProblemError{}
 
-			var sc HTTPStatusCoder
-			if errors.As(err, &sc) {
+			if sc, ok := err.(HTTPStatusCoder); ok {
 				pe.Status = sc.StatusCode()
 			}
```

## C049 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..c9f5ebe 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -75,5 +75,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 		var pder ProblemErrorer
 		switch {
-		case errors.As(err, &pe):
+		case errors.As(err, &pe) && !errors.As(err, &pder):
 		case errors.As(err, &pder):
 			if pe = pder.ProblemError(); pe == nil {
```

## C050 · github/github-mcp-server · `internal/oauth/manager.go`

```diff
diff --git a/internal/oauth/manager.go b/internal/oauth/manager.go
index ef3b5de..ee2a1cb 100644
--- a/internal/oauth/manager.go
+++ b/internal/oauth/manager.go
@@ -221,5 +221,5 @@ func isTerminalRefreshError(err error) bool {
 		re.Response.StatusCode == http.StatusRequestTimeout ||
 		re.Response.StatusCode == http.StatusTooManyRequests ||
-		(re.Response.StatusCode == http.StatusForbidden && re.Response.Header.Get("Retry-After") != "")) {
+		(re.Response.StatusCode == http.StatusForbidden && re.ErrorCode == "" && re.Response.Header.Get("Retry-After") != "")) {
 		return false
 	}
```

## C051 · gohugoio/hugo · `markup/highlight/highlight.go`

```diff
diff --git a/markup/highlight/highlight.go b/markup/highlight/highlight.go
index 015f095b..58fcb4d9 100644
--- a/markup/highlight/highlight.go
+++ b/markup/highlight/highlight.go
@@ -221,5 +221,5 @@ func highlight(fw hugio.FlexiWriter, code, lang string, attributes []attributes.
 	lexer = chroma.Coalesce(lexer)
 
-	iterator, err := lexer.Tokenise(code)
+	iterator, err := lexer.Tokenise(strings.TrimLeft(code, " \t"))
 	if err != nil {
 		return 0, 0, err
```

## C052 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index 29420679..ef3366a2 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -489,5 +489,5 @@ func (p *Provider) loadConfiguration(ctx context.Context) *dynamic.Configuration
 				}
 
-				if err := p.applyMiddlewares(ingress.Namespace, routerKey, pa.Path, ingressConfig, hasTLS, rt, conf); err != nil {
+				if err := p.applyMiddlewares(ingress.Namespace, routerKey, rule.HTTP.Paths[0].Path, ingressConfig, hasTLS, rt, conf); err != nil {
 					logger.Error().Err(err).Msg("Error applying middlewares")
 				}
```

## C053 · gohugoio/hugo · `markup/highlight/config.go`

```diff
diff --git a/markup/highlight/config.go b/markup/highlight/config.go
index 92515c4a..12533bb1 100644
--- a/markup/highlight/config.go
+++ b/markup/highlight/config.go
@@ -96,5 +96,5 @@ func (cfg Config) toHTMLOptions() ([]html.Option, error) {
 
 	if cfg.LineAnchors != "" {
-		lineAnchors = cfg.LineAnchors + "-"
+		lineAnchors = strings.ToLower(cfg.LineAnchors) + "-"
 	}
```

## C054 · gofiber/fiber · `middleware/csrf/csrf.go`

```diff
diff --git a/middleware/csrf/csrf.go b/middleware/csrf/csrf.go
index ac88627a..0276d564 100644
--- a/middleware/csrf/csrf.go
+++ b/middleware/csrf/csrf.go
@@ -309,5 +309,5 @@ func setCSRFCookie(c fiber.Ctx, cfg *Config, token string, expires time.Time) {
 		Path:     cfg.CookiePath,
 		Secure:   cfg.CookieSecure,
-		HTTPOnly: cfg.CookieHTTPOnly,
+		HTTPOnly: true,
 		SameSite: cfg.CookieSameSite,
 		// A session-only cookie carries no Expires, so the one that expires the cookie cannot be one.
```

## C055 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..de359cc5 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -116,5 +116,5 @@ func isReadConnResetError(err error) bool {
 	}
 
-	if oerr.Op == "read" {
+	if oerr.Op == "read" || oerr.Op == "write" {
 		return errors.Is(oerr.Err, errConnReset)
 	}
```

## C056 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index 29420679..b38127ac 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -848,5 +848,5 @@ func (p *Provider) applyCustomHeaders(routerName string, ingressConfig ingressCo
 
 func applyRewriteTargetConfiguration(rulePath, routerName string, ingressConfig ingressConfig, rt *dynamic.Router, conf *dynamic.Configuration) {
-	if ingressConfig.RewriteTarget == nil || !ptr.Deref(ingressConfig.UseRegex, false) {
+	if ingressConfig.RewriteTarget == nil || !ptr.Deref(ingressConfig.UseRegex, true) {
 		return
 	}
```

## C057 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index 29420679..b38127ac 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -848,5 +848,5 @@ func (p *Provider) applyCustomHeaders(routerName string, ingressConfig ingressCo
 
 func applyRewriteTargetConfiguration(rulePath, routerName string, ingressConfig ingressConfig, rt *dynamic.Router, conf *dynamic.Configuration) {
-	if ingressConfig.RewriteTarget == nil || !ptr.Deref(ingressConfig.UseRegex, false) {
+	if ingressConfig.RewriteTarget == nil || !ptr.Deref(ingressConfig.UseRegex, true) {
 		return
 	}
```

## C058 · labstack/echo · `bind.go`

```diff
diff --git a/bind.go b/bind.go
index 87fe1e7..dd4ceda 100644
--- a/bind.go
+++ b/bind.go
@@ -138,5 +138,5 @@ func (b *DefaultBinder) Bind(c *Context, target any) error {
 	if err := bindPathAndQuery(c, target); err != nil {
 		req := c.Request()
-		if !errors.Is(err, errUnsupportedBindMapValue) || req.ContentLength == 0 {
+		if !errors.Is(err, errUnsupportedBindMapValue) || req.ContentLength <= 0 {
 			return err
 		}
```

## C059 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..bea0c070 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1116,5 +1116,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 		return err
 	}
-	if _, filed := d.values[key]; !filed && len(values) > 0 &&
+	if len(values) > 0 &&
 		(!enableSplitting || !slices.ContainsFunc(values, hasComma)) {
 		// Clipped, so that a later append for the same key copies the slice.
```

## C060 · labstack/echo · `middleware/proxy.go`

```diff
diff --git a/middleware/proxy.go b/middleware/proxy.go
index 5631f99..c72621c 100644
--- a/middleware/proxy.go
+++ b/middleware/proxy.go
@@ -424,5 +424,5 @@ type proxyClientIPTransport struct {
 
 func (t proxyClientIPTransport) RoundTrip(req *http.Request) (*http.Response, error) {
-	req = req.Clone(req.Context())
+	req = req.WithContext(req.Context())
 	req.Header.Set(echo.HeaderXRealIP, t.clientIP)
 	return t.transport.RoundTrip(req)
```

## C061 · github/github-mcp-server · `internal/ghmcp/oauth.go`

```diff
diff --git a/internal/ghmcp/oauth.go b/internal/ghmcp/oauth.go
index c5fcc06..d59a6bb 100644
--- a/internal/ghmcp/oauth.go
+++ b/internal/ghmcp/oauth.go
@@ -217,5 +217,6 @@ func resumeMultiRoundTripAuthorization(ctx context.Context, mgr oauthAuthenticat
 		if !mgr.Cancel(flowID) {
 			if mgr.HasToken() {
-				return next(ctx, req)
+				result, _ := next(ctx, req)
+				return result, nil
 			}
 			return expiredAuthorizationResult(), nil
```

## C062 · labstack/echo · `rfc9457.go`

```diff
diff --git a/rfc9457.go b/rfc9457.go
index 90db0ac..3c094e0 100644
--- a/rfc9457.go
+++ b/rfc9457.go
@@ -123,5 +123,5 @@ func ProblemDetailsHTTPErrorHandler(exposeError bool) HTTPErrorHandler {
 			cErr = c.JSON(pe.Status, pe)
 		}
-		if cErr != nil {
+		if cErr == nil {
 			c.Logger().Error("echo RFC 9457 error handler failed to send error to client", "error", cErr) // truly rare case. ala client already disconnected
 		}
```

## C063 · d2lang/d2 · `d2ir/compile.go`

```diff
diff --git a/d2ir/compile.go b/d2ir/compile.go
index 2ae7f77a7..249ad7d3f 100644
--- a/d2ir/compile.go
+++ b/d2ir/compile.go
@@ -3001,5 +3001,5 @@ func (c *compiler) _compileField(f *Field, refctx *RefContext) {
 				return
 			}
-			c.extendNearKeys(n, n, BoardIDA(f))
+			c.extendNearKeys(n, n, []d2ast.String{f.Name})
 			overlayMapIndexed(f.Map(), n)
 			impDir := refctx.Key.Value.Import.Dir()
```

## C064 · gofiber/fiber · `middleware/csrf/csrf.go`

```diff
diff --git a/middleware/csrf/csrf.go b/middleware/csrf/csrf.go
index ac88627a..cbc19418 100644
--- a/middleware/csrf/csrf.go
+++ b/middleware/csrf/csrf.go
@@ -307,5 +307,5 @@ func setCSRFCookie(c fiber.Ctx, cfg *Config, token string, expires time.Time) {
 		Value:    token,
 		Domain:   cfg.CookieDomain,
-		Path:     cfg.CookiePath,
+		Path:     "",
 		Secure:   cfg.CookieSecure,
 		HTTPOnly: cfg.CookieHTTPOnly,
```

## C065 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..6be88ef8 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1119,5 +1119,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 		(!enableSplitting || !slices.ContainsFunc(values, hasComma)) {
 		// Clipped, so that a later append for the same key copies the slice.
-		d.values[key] = slices.Clip(values)
+		d.values[key] = values
 		return nil
 	}
```

## C066 · gohugoio/hugo · `commands/hugobuilder.go`

```diff
diff --git a/commands/hugobuilder.go b/commands/hugobuilder.go
index a3b9b99b..764cebb7 100644
--- a/commands/hugobuilder.go
+++ b/commands/hugobuilder.go
@@ -703,5 +703,5 @@ func (c *hugoBuilder) fullRebuild(changeType string) {
 		// go.mod may be changed during the build itself, and
 		// we really want to prevent superfluous builds.
-		if c.fullRebuilds.busy() {
+		if c.fullRebuilds.pending.Load() {
 			return
 		}
```

## C067 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index a8681c48..d64580ce 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -616,5 +616,5 @@ func (p *Provider) loadConfiguration(ctx context.Context) *dynamic.Configuration
 		var defaultBackendObs *dynamic.RouterObservabilityConfig
 		if ingress.Spec.DefaultBackend != nil && ingress.Spec.DefaultBackend.Service != nil {
-			defaultBackendService = p.buildService(ctxIngress, ingress.Namespace, *ingress.Spec.DefaultBackend, &namedServersTransport, ingress.IngressConfig)
+			defaultBackendService = p.buildService(ctxIngress, ingress.Namespace, *ingress.Spec.DefaultBackend, nil, ingress.IngressConfig)
 
 			defaultBackendObs = &dynamic.RouterObservabilityConfig{
```

## C068 · gohugoio/hugo · `commands/hugobuilder.go`

```diff
diff --git a/commands/hugobuilder.go b/commands/hugobuilder.go
index a3b9b99b..0f0a41f0 100644
--- a/commands/hugobuilder.go
+++ b/commands/hugobuilder.go
@@ -770,7 +770,8 @@ func (s *fullRebuildScheduler) busy() bool {
 // schedule queues rebuild unless one is already queued and not yet started.
 func (s *fullRebuildScheduler) schedule(rebuild func()) {
-	if !s.pending.CompareAndSwap(false, true) {
+	if s.pending.Load() {
 		return
 	}
+	s.pending.Store(true)
 	go func() {
 		s.sem.Acquire(context.Background(), 1)
```

## C069 · github/github-mcp-server · `internal/oauth/manager.go`

```diff
diff --git a/internal/oauth/manager.go b/internal/oauth/manager.go
index ef3b5de..5cc0f27 100644
--- a/internal/oauth/manager.go
+++ b/internal/oauth/manager.go
@@ -162,5 +162,5 @@ func (m *Manager) accessToken() (string, uint64) {
 
 		m.mu.Lock()
-		if m.refreshing == flight {
+		if m.refreshing != nil {
 			m.refreshing = nil
 		}
```

## C070 · gofiber/fiber · `middleware/openapi/schema.go`

```diff
diff --git a/middleware/openapi/schema.go b/middleware/openapi/schema.go
index 859f5bba..39a50944 100644
--- a/middleware/openapi/schema.go
+++ b/middleware/openapi/schema.go
@@ -762,5 +762,5 @@ func (t validateTarget) dive() validateTarget {
 	if t.typ != nil {
 		switch typ := derefType(t.typ); typ.Kind() {
-		case reflect.Slice, reflect.Array, reflect.Map:
+		case reflect.Slice, reflect.Map:
 			next = newValidateTarget(nil, typ.Elem())
 		default:
```

## C071 · d2lang/d2 · `internal/d2layouts/d2grid/parallel_labels.go`

```diff
diff --git a/internal/d2layouts/d2grid/parallel_labels.go b/internal/d2layouts/d2grid/parallel_labels.go
index 4b4c155f9..c95c2c1df 100644
--- a/internal/d2layouts/d2grid/parallel_labels.go
+++ b/internal/d2layouts/d2grid/parallel_labels.go
@@ -167,5 +167,5 @@ func (p *loopPlan) placeParallelLabels(trial *loopPlan, e, o, third *d2graph.Edg
 	occupied := captionObstacles(p.objects, p.edges, p.frame, 0)
 	base := len(trial.captions)
-	for _, edge := range [...]*d2graph.Edge{e, o, third} {
+	for _, edge := range [...]*d2graph.Edge{e, o} {
 		if edge == nil || edge.Label.Value == "" {
 			continue
```

## C072 · d2lang/d2 · `d2renderers/d2svg/d2svg.go`

```diff
diff --git a/d2renderers/d2svg/d2svg.go b/d2renderers/d2svg/d2svg.go
index ba153a414..9e6900c98 100644
--- a/d2renderers/d2svg/d2svg.go
+++ b/d2renderers/d2svg/d2svg.go
@@ -2496,5 +2496,5 @@ func addFocusTooltip(targetShape *d2target.Shape, iconX, iconY int, markdown *ma
 		tip.close = "</svg>" + tip.close
 	}
-	if p := targetShape.MotionOffset; p != nil && (p.X != 0 || p.Y != 0) {
+	if p := targetShape.MotionOffset; p != nil && (p.X != 0 && p.Y != 0) {
 		open.WriteString(svg.OpenElement("g", motionTranslation(p)))
 		tip.close = "</g>" + tip.close
```

## C073 · labstack/echo · `bind.go`

```diff
diff --git a/bind.go b/bind.go
index 87fe1e7..c7b207d 100644
--- a/bind.go
+++ b/bind.go
@@ -113,5 +113,5 @@ func BindBody(c *Context, target any) (err error) {
 
 func bindBodyMediaType(req *http.Request) string {
-	base, _, _ := strings.Cut(req.Header.Get(HeaderContentType), ";")
+	base, _, _ := strings.Cut(req.Header.Get(HeaderContentType), "; ")
 	return strings.TrimSpace(base)
 }
```

## C074 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..bea0c070 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1116,5 +1116,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 		return err
 	}
-	if _, filed := d.values[key]; !filed && len(values) > 0 &&
+	if len(values) > 0 &&
 		(!enableSplitting || !slices.ContainsFunc(values, hasComma)) {
 		// Clipped, so that a later append for the same key copies the slice.
```

## C075 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..e697d32a 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -111,5 +111,5 @@ func isSocketNotConnectedError(err error) bool {
 // as io.Copy relies on (*net.TCPConn).ReadFrom or (*net.TCPConn).WriteTo when available.
 func isReadConnResetError(err error) bool {
-	oerr, ok := errors.AsType[*net.OpError](err)
+	oerr, ok := err.(*net.OpError)
 	if !ok {
 		return false
```

## C076 · labstack/echo · `json.go`

```diff
diff --git a/json.go b/json.go
index d5fc929..ed4e1dc 100644
--- a/json.go
+++ b/json.go
@@ -57,5 +57,5 @@ func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
 		return ErrBadRequest.Wrap(err)
 	}
-	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
+	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}
```

## C077 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..4f4c3b66 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -117,5 +117,5 @@ func isReadConnResetError(err error) bool {
 
 	if oerr.Op == "read" {
-		return errors.Is(oerr.Err, errConnReset)
+		return oerr.Err != nil
 	}
```

## C078 · d2lang/d2 · `d2ir/compile.go`

```diff
diff --git a/d2ir/compile.go b/d2ir/compile.go
index 2ae7f77a7..c375ec064 100644
--- a/d2ir/compile.go
+++ b/d2ir/compile.go
@@ -3221,5 +3221,5 @@ func (c *compiler) extendNearKeys(m, importM *Map, prefix []d2ast.String) {
 			}
 			ida := near.IDA()
-			if len(ida) == 0 || importM.GetField(ida...) == nil {
+			if len(ida) == 0 || importM.GetField(ida[0]) == nil {
 				continue
 			}
```

## C079 · traefik/traefik · `pkg/tcp/proxy.go`

```diff
diff --git a/pkg/tcp/proxy.go b/pkg/tcp/proxy.go
index f5d62849..6f821e8f 100644
--- a/pkg/tcp/proxy.go
+++ b/pkg/tcp/proxy.go
@@ -116,5 +116,5 @@ func isReadConnResetError(err error) bool {
 	}
 
-	if oerr.Op == "read" {
+	if oerr.Op != "read" {
 		return errors.Is(oerr.Err, errConnReset)
 	}
```

## C080 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index 29420679..64312438 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -489,5 +489,5 @@ func (p *Provider) loadConfiguration(ctx context.Context) *dynamic.Configuration
 				}
 
-				if err := p.applyMiddlewares(ingress.Namespace, routerKey, pa.Path, ingressConfig, hasTLS, rt, conf); err != nil {
+				if err := p.applyMiddlewares(ingress.Namespace, routerKey, pa.Path, ingressConfig, hasTLS, rt, conf); err == nil {
 					logger.Error().Err(err).Msg("Error applying middlewares")
 				}
```

## C081 · traefik/traefik · `pkg/provider/kubernetes/ingress-nginx/kubernetes.go`

```diff
diff --git a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
index a8681c48..e7554b75 100644
--- a/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
+++ b/pkg/provider/kubernetes/ingress-nginx/kubernetes.go
@@ -741,5 +741,5 @@ func (p *Provider) loadConfiguration(ctx context.Context) *dynamic.Configuration
 				}
 
-				if err := p.applyMiddlewares(ctxIngress, ingress, key, "", "", ingress.Spec.DefaultBackend, hosts, rt, conf, serverSnippets[rule.Host]); err != nil {
+				if err := p.applyMiddlewares(ctxIngress, ingress, key, "", "", ingress.Spec.DefaultBackend, hosts, rt, conf, serverSnippets[rule.Host]); err == nil {
 					logger.Error().Err(err).Msg("Error applying middlewares")
```

## C082 · cli/cli · `pkg/cmd/auth/logout/logout.go`

```diff
diff --git a/pkg/cmd/auth/logout/logout.go b/pkg/cmd/auth/logout/logout.go
index eabb3fd22..99efb33b9 100644
--- a/pkg/cmd/auth/logout/logout.go
+++ b/pkg/cmd/auth/logout/logout.go
@@ -239,5 +239,5 @@ func logoutWithRevocation(opts *LogoutOptions, authCfg gh.AuthConfig, hostname,
 				ctx = context.Background()
 			}
-			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
+			ctx, cancel := context.WithTimeout(ctx, 15/time.Second)
 			defer cancel()
 			err = authflow.RevokeToken(ctx, client, hostname, credential.Token)
```

## C083 · cli/cli · `pkg/cmd/auth/logout/logout.go`

```diff
diff --git a/pkg/cmd/auth/logout/logout.go b/pkg/cmd/auth/logout/logout.go
index eabb3fd22..b04387b06 100644
--- a/pkg/cmd/auth/logout/logout.go
+++ b/pkg/cmd/auth/logout/logout.go
@@ -236,5 +236,5 @@ func logoutWithRevocation(opts *LogoutOptions, authCfg gh.AuthConfig, hostname,
 			}
 			ctx := opts.Context
-			if ctx == nil {
+			if ctx != nil {
 				ctx = context.Background()
 			}
```

## C084 · gofiber/fiber · `binder/mapping.go`

```diff
diff --git a/binder/mapping.go b/binder/mapping.go
index 631a1f8f..8ee29446 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -1129,5 +1129,5 @@ func (d *bindData) bindValues(aliasTag string, out any, key string, values []str
 
 func hasComma(s string) bool {
-	return strings.IndexByte(s, ',') >= 0
+	return strings.IndexByte(s, ',') > 0
 }
```

## C085 · github/github-mcp-server · `internal/oauth/manager.go`

```diff
diff --git a/internal/oauth/manager.go b/internal/oauth/manager.go
index ef3b5de..a104d93 100644
--- a/internal/oauth/manager.go
+++ b/internal/oauth/manager.go
@@ -218,5 +218,5 @@ func isTerminalRefreshError(err error) bool {
 		return false
 	}
-	if re.Response != nil && (re.Response.StatusCode >= http.StatusInternalServerError ||
+	if re.Response != nil && (re.Response.StatusCode > http.StatusInternalServerError ||
 		re.Response.StatusCode == http.StatusRequestTimeout ||
 		re.Response.StatusCode == http.StatusTooManyRequests ||
```

## C086 · d2lang/d2 · `d2layouts/d2talalayout/internal/routing/nested_channels.go`

```diff
diff --git a/d2layouts/d2talalayout/internal/routing/nested_channels.go b/d2layouts/d2talalayout/internal/routing/nested_channels.go
index 522d78b70..b96e5012c 100644
--- a/d2layouts/d2talalayout/internal/routing/nested_channels.go
+++ b/d2layouts/d2talalayout/internal/routing/nested_channels.go
@@ -272,5 +272,5 @@ func allocateNestedTracks(g *layoutgraph.Graph, tracks []*nestedTrack, labels *n
 				}
 				slot := [2]float64{slotLo, slotHi}
-				reach := [2]float64{l + min((h-l)/2, loNear), h - min((h-l)/2, hiNear)}
+				reach := [2]float64{l + min((h-l)*2, loNear), h - min((h-l)/2, hiNear)}
 				p.Y = min(slot[1], max(slot[0], p.Y))
 				if out {
```

## C087 · d2lang/d2 · `d2layouts/d2talalayout/internal/routing/nested_port_alignment.go`

```diff
diff --git a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
index 024a5ccdd..633741ea7 100644
--- a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
+++ b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
@@ -65,5 +65,5 @@ func alignNestedPorts(tracks []*nestedTrack, guard *routeWorkGuard) error {
 		for _, r := range owners {
 			sort.SliceStable(r.list, func(i, j int) bool { return *r.list[i].p < *r.list[j].p })
-			if room := r.span / float64(len(r.list)+1); room < fanMarkerPitch {
+			if room := r.span / float64(len(r.list)+1); room <= fanMarkerPitch {
 				// On a short or crowded face, half a pitch at the corners will do.
 				// Source tails have no arrowheads, so half a pitch between them will
```

## C088 · d2lang/d2 · `d2layouts/d2talalayout/internal/routing/nested_port_alignment.go`

```diff
diff --git a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
index 024a5ccdd..5d54036d7 100644
--- a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
+++ b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
@@ -72,5 +72,5 @@ func alignNestedPorts(tracks []*nestedTrack, guard *routeWorkGuard) error {
 				if !r.marked {
 					r.pitch = fanMarkerPitch / 2
-					if room < r.pitch {
+					if room <= r.pitch {
 						r.margin = layoutgraph.MinPortClearance / 4
 					}
```

## C089 · d2lang/d2 · `d2ir/compile.go`

```diff
diff --git a/d2ir/compile.go b/d2ir/compile.go
index 2ae7f77a7..144ccce5d 100644
--- a/d2ir/compile.go
+++ b/d2ir/compile.go
@@ -3202,5 +3202,5 @@ func isImagePath(m *Map, f *Field, keyword string) bool {
 // and are skipped.
 func (c *compiler) extendNearKeys(m, importM *Map, prefix []d2ast.String) {
-	if len(prefix) == 0 {
+	if len(prefix) != 0 {
 		return
 	}
```
