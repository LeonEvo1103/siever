# siever · Mutation report

ALERT · 1 survivors · 1 proven


## 5. PROVEN · Failed body reads populate the reusable binding cache

context.go:965 · high · error\_handling · 2497 ms

A body reader can return partial data together with an error. Caching those bytes before checking the error allows subsequent binding attempts to consume incomplete data without encountering the original read failure.

Trigger — Use a fresh Context with a request body whose Read returns the bytes \`{}\` together with io.ErrUnexpectedEOF. Call ShouldBindBodyWithJSON.

Missing test — Assert that ShouldBindBodyWithJSON returns io.ErrUnexpectedEOF and that c.Get(BodyBytesKey) returns (nil, false). The patch instead stores the partial bytes and returns true for the cache lookup.

Skeptic — io.ReadAll can return partial bytes alongside an error. The patch caches those bytes before checking the error, allowing subsequent binding calls to reuse an incomplete body. The original leaves the cache untouched on read failure.

Mutation diff

```diff
diff --git a/context.go b/context.go
index 956ec70..db80c43 100644
--- a/context.go
+++ b/context.go
@@ -963,8 +963,8 @@ func (c *Context) ShouldBindBodyWith(obj any, bb binding.BindingBody) (err error
 	if body == nil {
 		body, err = io.ReadAll(c.Request.Body)
+		c.Set(BodyBytesKey, body)
 		if err != nil {
 			return err
 		}
-		c.Set(BodyBytesKey, body)
 	}
 	return bb.BindBody(body, obj)
```

Verified test patch · git apply

```diff
diff --git a/context_body_read_error_test.go b/context_body_read_error_test.go
new file mode 100644
index 0000000..d88503c
--- /dev/null
+++ b/context_body_read_error_test.go
@@ -0,0 +1,26 @@
+package gin
+
+import (
+	"io"
+	"net/http"
+	"net/http/httptest"
+	"strings"
+	"testing"
+	"testing/iotest"
+)
+
+func TestShouldBindBodyWithJSONDoesNotCachePartialBodyOnReadError(t *testing.T) {
+	body := iotest.DataErrReader(io.MultiReader(
+		strings.NewReader("{}"),
+		iotest.ErrReader(io.ErrUnexpectedEOF),
+	))
+	c := &Context{Request: httptest.NewRequest(http.MethodPost, "/", body)}
+
+	var dst struct{}
+	if err := c.ShouldBindBodyWithJSON(&dst); err != io.ErrUnexpectedEOF {
+		t.Fatalf("ShouldBindBodyWithJSON returned %v, want io.ErrUnexpectedEOF", err)
+	}
+	if value, exists := c.Get(BodyBytesKey); exists || value != nil {
+		t.Fatalf("Get(BodyBytesKey) returned (%v, %t), want (nil, false)", value, exists)
+	}
+}
```

## 1. KILLED · Wildcard fallback overrides a valid trailing-slash redirect

tree.go:662 · high · routing\_precedence · 2608 ms

Backtracking proceeds even when a static route already provides a valid trailing-slash redirect. With routes /reports/new/ and /reports/:id, a request for /reports/new can reach the parameter handler with id=new instead of receiving the redirect.

Mutation diff

```diff
diff --git a/tree.go b/tree.go
index 6de4a35..6bf1b7f 100644
--- a/tree.go
+++ b/tree.go
@@ -660,5 +660,5 @@ walk: // Outer loop for walking the tree
 
 		// roll back to last valid skippedNode
-		if !value.tsr && path != "/" {
+		if path != "/" {
 			for length := len(*skippedNodes); length > 0; length-- {
 				skippedNode := (*skippedNodes)[length-1]
```

```text
exit status 1
2026/12/20 20:37:50 The AppEngine flag is going to be deprecated. Please check issues #2723 and #2739 and use 'TrustedPlatform: gin.PlatformGoogleAppEngine' instead.
[GIN] 2026/12/20 - 20:37:50 | 200 |  1.292µs |       192.0.2.1 | GET      "/name1/api"
[GIN] 2026/12/20 - 20:37:50 | 200 |  1.375µs |       192.0.2.1 | GET      "/name2/api"
[GIN] 2026/12/20 - 20:37:50 | 200 |    791ns |       127.0.0.1 | GET      "/"
[GIN] 2026/12/20 - 20:37:50 | 200 | 14.917µs |       192.0.2.1 | GET      "/test?birthday=2000-01-01"
[GIN] 2026/12/20 - 20:37:50 | 200 | 12.458µs |       192.0.2.1 | GET      "/test/copy/race"
--- FAIL: TestTreeTrailingSlashRedirect (0.00s)
    tree_test.go:1005: expected TSR recommendation for route '/api/hello/x/bar'
    tree_test.go:1005: expected TSR recommendation for route '/posts/b/c/d'
FAIL
FAIL	github.com/gin-gonic/gin	0.606s
FAIL
```

## 2. KILLED · Case correction alters case-sensitive route parameters

tree.go:916 · high · parameter\_preservation · 3062 ms

Case-insensitive path correction lowercases captured parameter values alongside static route segments. A request for /PRODUCTS/AbC123 can be corrected to /products/abc123, potentially resolving a different resource.

Mutation diff

```diff
diff --git a/tree.go b/tree.go
index 6de4a35..fcdd99f 100644
--- a/tree.go
+++ b/tree.go
@@ -914,5 +914,5 @@ walk: // Outer loop for walking the tree
 
 			// Add param value to case insensitive path
-			ciPath = append(ciPath, path[:end]...)
+			ciPath = append(ciPath, strings.ToLower(path[:end])...)
 
 			// We need to go deeper!
```

```text
exit status 1
2026/12/20 20:37:50 The AppEngine flag is going to be deprecated. Please check issues #2723 and #2739 and use 'TrustedPlatform: gin.PlatformGoogleAppEngine' instead.
[GIN] 2026/12/20 - 20:37:50 | 200 |   1.75µs |       192.0.2.1 | GET      "/name1/api"
[GIN] 2026/12/20 - 20:37:50 | 200 |  4.375µs |       192.0.2.1 | GET      "/name2/api"
[GIN] 2026/12/20 - 20:37:50 | 200 |   1.25µs |       127.0.0.1 | GET      "/"
[GIN] 2026/12/20 - 20:37:50 | 200 |  16.75µs |       192.0.2.1 | GET      "/test?birthday=2000-01-01"
[GIN] 2026/12/20 - 20:37:50 | 200 | 11.958µs |       192.0.2.1 | GET      "/test/copy/race"
--- FAIL: TestTreeFindCaseInsensitivePath (0.00s)
    tree_test.go:1207: Wrong result for '/SEARCH/QUERY': got /search/query, true; want /search/QUERY, true
FAIL
FAIL	github.com/gin-gonic/gin	0.621s
FAIL
```

## 3. KILLED · Aborted requests lose their reported abort state during middleware unwinding

context.go:209 · high · state\_transition · 2463 ms

Next increments the handler index after a handler returns. Once an aborted handler returns, the index can exceed abortIndex, causing IsAborted to report false. Earlier middleware can consequently execute success-only processing for an aborted request.

Mutation diff

```diff
diff --git a/context.go b/context.go
index 956ec70..997b205 100644
--- a/context.go
+++ b/context.go
@@ -207,5 +207,5 @@ func (c *Context) Next() {
 // IsAborted returns true if the current context was aborted.
 func (c *Context) IsAborted() bool {
-	return c.index >= abortIndex
+	return c.index == abortIndex
 }
 
```

```text
exit status 1
--- FAIL: TestContextIsAborted (0.00s)
    context_test.go:2085: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-1266954634/tree/context_test.go:2085
        	Error:      	Should be true
        	Test:       	TestContextIsAborted
    context_test.go:2088: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-1266954634/tree/context_test.go:2088
        	Error:      	Should be true
        	Test:       	TestContextIsAborted
2026/12/20 20:37:52 The AppEngine flag is going to be deprecated. Please check issues #2723 and #2739 and use 'TrustedPlatform: gin.PlatformGoogleAppEngine' instead.
[GIN] 2026/12/20 - 20:37:52 | 200 |    917ns |       192.0.2.1 | GET      "/name1/api"
[GIN] 2026/12/20 - 20:37:52 | 200 |  1.042µs |       192.0.2.1 | GET      "/name2/api"
[GIN] 2026/12/20 - 20:37:52 | 200 |    875ns |       127.0.0.1 | GET      "/"
[GIN] 2026/12/20 - 20:37:52 | 200 | 37.416µs |       192.0.2.1 | GET      "/test?birthday=2000-01-01"
[GIN] 2026/12/20 - 20:37:52 | 200 | 127.042µs |       192.0.2.1 | GET      "/test/copy/race"
FAIL
FAIL	github.com/gin-gonic/gin	0.626s
FAIL
```

## 4. KILLED · Explicitly empty form fields are treated as missing

context.go:635 · high · input\_presence · 2467 ms

GetPostForm reports false when a submitted field contains an empty string. Partial-update handlers can silently ignore requests to clear existing values, and DefaultPostForm can substitute a default for an explicitly supplied empty value.

Mutation diff

```diff
diff --git a/context.go b/context.go
index 956ec70..5f178bb 100644
--- a/context.go
+++ b/context.go
@@ -633,5 +633,5 @@ func (c *Context) DefaultPostForm(key, defaultValue string) string {
 func (c *Context) GetPostForm(key string) (string, bool) {
 	if values, ok := c.GetPostFormArray(key); ok {
-		return values[0], ok
+		return values[0], values[0] != ""
 	}
 	return "", false
```

```text
exit status 1
--- FAIL: TestContextQueryAndPostForm (0.00s)
    context_test.go:970: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-3788174404/tree/context_test.go:970
        	Error:      	Should be true
        	Test:       	TestContextQueryAndPostForm
    context_test.go:973: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-3788174404/tree/context_test.go:973
        	Error:      	Should be empty, but was nothing
        	Test:       	TestContextQueryAndPostForm
--- FAIL: TestContextPostFormMultipart (0.00s)
    context_test.go:1098: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-3788174404/tree/context_test.go:1098
        	Error:      	Should be true
        	Test:       	TestContextPostFormMultipart
    context_test.go:1101: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-3788174404/tree/context_test.go:1101
        	Error:      	Should be empty, but was nothing
        	Test:       	TestContextPostFormMultipart
2026/12/20 20:37:53 The AppEngine flag is going to be deprecated. Please check issues #2723 and #2739 and use 'TrustedPlatform: gin.PlatformGoogleAppEngine' instead.
[GIN] 2026/12/20 - 20:37:53 | 200 |  1.291µs |       192.0.2.1 | GET      "/name1/api"
[GIN] 2026/12/20 - 20:37:53 | 200 |  1.541µs |       192.0.2.1 | GET      "/name2/api"
[GIN] 2026/12/20 - 20:37:53 | 200 |    708ns |       127.0.0.1 | GET      "/"
[GIN] 2026/12/20 - 20:37:53 | 200 | 18.959µs |       192.0.2.1 | GET      "/test?birthday=2000-01-01"
[GIN] 2026/12/20 - 20:37:53 | 200 | 11.666µs |       192.0.2.1 | GET      "/test/copy/race"
FAIL
FAIL	github.com/gin-gonic/gin	0.613s
FAIL
```

## 6. KILLED · Server offer order overrides client format preferences

context.go:1487 · medium · content\_negotiation · 2531 ms

Reversing the nested loops selects the first server-offered format that matches any accepted format. When multiple formats are compatible, a client that prefers JSON over HTML can receive HTML whenever the server lists HTML first.

Mutation diff

```diff
diff --git a/context.go b/context.go
index 956ec70..ef3839c 100644
--- a/context.go
+++ b/context.go
@@ -1485,6 +1485,6 @@ func (c *Context) NegotiateFormat(offered ...string) string {
 		return offered[0]
 	}
-	for _, accepted := range c.Accepted {
-		for _, offer := range offered {
+	for _, offer := range offered {
+		for _, accepted := range c.Accepted {
 			// According to RFC 2616 and RFC 2396, non-ASCII characters are not allowed in headers,
 			// therefore we can just iterate over the string without casting it into []rune
```

```text
exit status 1
--- FAIL: TestContextNegotiationFormatWithAccept (0.00s)
    context_test.go:2025: 
        	Error Trace:	/var/folders/8c/vhz0llrx0bb69c1j16jqms6w0000gn/T/siever-3847655253/tree/context_test.go:2025
        	Error:      	Not equal: 
        	            	expected: "text/html"
        	            	actual  : "application/xml"
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1 +1 @@
        	            	-text/html
        	            	+application/xml
        	Test:       	TestContextNegotiationFormatWithAccept
2026/12/20 20:37:55 The AppEngine flag is going to be deprecated. Please check issues #2723 and #2739 and use 'TrustedPlatform: gin.PlatformGoogleAppEngine' instead.
[GIN] 2026/12/20 - 20:37:55 | 200 |  2.084µs |       192.0.2.1 | GET      "/name1/api"
[GIN] 2026/12/20 - 20:37:55 | 200 |  2.584µs |       192.0.2.1 | GET      "/name2/api"
[GIN] 2026/12/20 - 20:37:55 | 200 |  1.542µs |       127.0.0.1 | GET      "/"
[GIN] 2026/12/20 - 20:37:55 | 200 | 18.958µs |       192.0.2.1 | GET      "/test?birthday=2000-01-01"
[GIN] 2026/12/20 - 20:37:55 | 200 | 13.792µs |       192.0.2.1 | GET      "/test/copy/race"
FAIL
FAIL	github.com/gin-gonic/gin	0.667s
FAIL
```

## Summary

PROVEN 1 · SURVIVED 1 · KILLED 5 · TIMEOUT 0 · EQUIVALENT 0

UNCOVERED 0 · UNCOMPILED 0 · REJECTED 0 · COMPILE_ERROR 0 · APPLY_ERROR 0

Baseline 487 passed in 2011 ms · Timeout 30000 ms · Total 209719 ms

codex gpt-6.3-astra high · 6/6 generated · Skeptic on

Tokens · 140804 input · 8498 output

Revision fb80bbdcf8d22f4e2fdc49adaae49ea2b58509f7 · tree.go, context.go

Semantic mutation score 83.3%  (5/6 caught)
