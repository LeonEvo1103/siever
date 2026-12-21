# Anonymized Flagged Newly-Added Tests Pool (Experiment D)

## D01 · d2lang/d2 · `d2renderers/d2svg/tooltip_focus_test.go` · `TestPositionedTooltipHasNoFocusBox`
Mechanical signals: flags=['ZERO_KILL'] | diff_lines_hit=12/248 | revert_verdict=COMPILE_FAIL_ON_REVERT | kill_class=ZERO_KILL (covered_mutants=1, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/d2renderers/d2svg/d2svg.go b/d2renderers/d2svg/d2svg.go
index 3b59a2dcd..ba153a414 100644
--- a/d2renderers/d2svg/d2svg.go
+++ b/d2renderers/d2svg/d2svg.go
@@ -26,4 +26,5 @@ import (
 	"github.com/alecthomas/chroma/v2"
 	"github.com/alecthomas/chroma/v2/lexers"
+	"github.com/rivo/uniseg"
 
 	"github.com/d2lang/d2/d2ast"
@@ -2365,4 +2366,7 @@ func addAppendixItems(writer io.Writer, diagramHash string, targetShape *d2targe
 				fmt.Sprintf(svgassets.TooltipIcon, diagramHash, svg.SVGID(targetShape.ID)),
 			)
+			if err := addFocusTooltip(targetShape, x, y, markdown); err != nil {
+				return err
+			}
 		}
 	}
@@ -2475,4 +2479,220 @@ func renderTooltipTail(tailDirection string, tailX, tailY float64, inlineTheme *
 }
 
+// Keep the overlay in the same viewport and at the same offset as the icon.
+func addFocusTooltip(targetShape *d2target.Shape, iconX, iconY int, markdown *markdownRenderer) error {
+	box, err := renderFocusTooltip(targetShape, iconX, iconY, markdown)
+	if err != nil {
+		return err
+	}
+	tip := focusTip{
+		label: targetShape.Tooltip,
+		box:   box,
+		iconX: iconX,
+		iconY: iconY,
+	}
+	var open strings.Builder
+	if c := targetShape.MotionClip; c != nil {
+		openMotionViewport(&open, c)
+		tip.close = "</svg>" + tip.close
+	}
+	if p := targetShape.MotionOffset; p != nil && (p.X != 0 || p.Y != 0) {
+		open.WriteString(svg.OpenElement("g", motionTranslation(p)))
+		tip.close = "</g>" + tip.close
+	}
+	if targetShape.Opacity != 1 {
+		open.WriteString(svg.OpenElement("g", svg.Attr("opacity", svg.FormatFloat(targetShape.Opacity))))
+		tip.close = "</g>" + tip.close
+	}
+	tip.open = open.String()
+	markdown.focusTips = append(markdown.focusTips, tip)
+	return nil
+}
+
+type focusTip struct {
+	label, box   string
+	open, close  string
+	iconX, iconY int
+}
+
+// Put all the transparent focus targets below all the boxes. A tap on
+// a visible box can never hit an icon underneath it, even if that icon
+// was drawn later. No pairwise hit testing is needed.
+func writeFocusTooltips(w io.Writer, tips []focusTip) {
+	if len(tips) == 0 {
+		return
+	}
+	fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "focus-tooltips")))
+	for _, tip := range tips {
+		fmt.Fprint(w, svg.OpenElement("g",
+			svg.Attr("class", "tooltip-trigger"),
+			svg.Attr("tabindex", "0"),
+			svg.Attr("role", "button"),
+			svg.Attr("aria-label", tip.label),
+		))
+		fmt.Fprint(w, "<title>"+svg.EscapeText(tip.label)+"</title>")
+		fmt.Fprint(w, tip.open, svg.EmptyElement("circle",
+			svg.IntAttr("cx", tip.iconX),
+			svg.IntAttr("cy", tip.iconY),
+			svg.IntAttr("r", appendixIconRadius),
+			svg.Attr("fill", "transparent"),
+		), tip.close, svg.CloseElement("g"))
+	}
+	fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "tooltip-boxes"), svg.Attr("aria-hidden", "true")))
+	for _, tip := range tips {
+		// Hide the box even when a host strips the stylesheet.
+		fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "focus-tooltip"), svg.Attr("display", "none")),
+			tip.open, tip.box, tip.close, svg.CloseElement("g"))
+	}
+	fmt.Fprint(w, svg.CloseElement("g"), svg.CloseElement("g"))
+}
+
+// tooltipArea is a rectangle in diagram coordinates.
+type tooltipArea struct {
+	left, top, right, bottom float64
+}
+
+// focusTooltipGap separates a focus tooltip from its icon.
+const focusTooltipGap = 6
+
+// renderFocusTooltip renders the box shown while a tooltip icon has focus. It
+// sits below the icon, or above it if there is no room below, and is kept
+// inside the diagram's viewport. Like the hover <title>, it shows the tooltip
+// as plain text in the system font, one line per line of the tooltip. Each
+// line is fitted to its measured width, so the box fits without embedding
+// another font face.
+func renderFocusTooltip(targetShape *d2target.Shape, iconX, iconY int, markdown *markdownRenderer) (string, error) {
+	if err := markdown.ensureRuler(); err != nil {
+		return "", err
+	}
+	fontSize := d2fonts.FONT_SIZE_M
+	family := d2fonts.SourceSansPro
+	if markdown.fontFamily != nil {
+		family = *markdown.fontFamily
+	}
+	font := family.Font(fontSize, d2fonts.FONT_STYLE_REGULAR)
+	measure := func(s string) int {
+		width, _ := markdown.ruler.Measure(font, s)
+		return width
+	}
+	_, lineHeight := markdown.ruler.Measure(font, "Mg")
+	lineHeight = max(lineHeight, fontSize)
+	const padding = 10
+	maxWidth, maxLines := math.MaxInt, math.MaxInt
+	padY := padding
+	if area := markdown.tooltipArea; area != nil {
+		maxWidth = max(1, int(area.right-area.left)-2*padding)
+		height := int(area.bottom - area.top)
+		padY = min(padding, max(0, (height-lineHeight)/2))
+		maxLines = max(1, (height-2*padY)/lineHeight)
+	}
+	lines := wrapTooltipLines(targetShape.Tooltip, maxWidth, maxLines, measure)
+	textWidth := 0
+	for _, line := range lines {
+		textWidth = max(textWidth, min(maxWidth, measure(line)))
+	}
+	tooltipWidth := float64(textWidth + 2*padding)
+	tooltipHeight := float64(lineHeight*len(lines) + 2*padY)
+	x := float64(iconX) - tooltipWidth/2
+	y := float64(iconY + appendixIconRadius + focusTooltipGap)
+	if area := markdown.tooltipArea; area != nil {
+		if y+tooltipHeight > area.bottom {
+			y = float64(iconY-appendixIconRadius-focusTooltipGap) - tooltipHeight
+		}
+		// Prefer the top-left corner when the box is larger than the area.
+		x = math.Max(area.left, math.Min(x, area.right-tooltipWidth))
+		y = math.Max(area.top, math.Min(y, area.bottom-tooltipHeight))
+	}
+
+	tooltipBox := svgtheme.NewThemableElement("rect", markdown.inlineTheme)
+	tooltipBox.X = x
+	tooltipBox.Y = y
+	tooltipBox.Width = tooltipWidth
+	tooltipBox.Height = tooltipHeight
+	tooltipBox.Rx = 4
+	tooltipBox.Ry = 4
+	tooltipBox.Fill = color.N7
+	tooltipBox.Stroke = color.N5
+	tooltipBox.AddAttributes(svg.IntAttr("stroke-width", 1))
+
+	var out strings.Builder
+	out.WriteString(tooltipBox.Render())
+	for i, line := range lines {
+		text := svgtheme.NewThemableElement("text", markdown.inlineTheme)
+		text.X = x + padding
+		// Tex
... [truncated]
```

### Newly Added Test Function (`TestPositionedTooltipHasNoFocusBox`)
```go
func TestPositionedTooltipHasNoFocusBox(t *testing.T) {
	t.Parallel()

	out, doc := renderTooltipSVG(t, "x: {tooltip: \"shown\"; tooltip.near: top-center}")
	if doc.Find("g.tooltip-trigger, g.focus-tooltip").Length() != 0 {
		t.Fatal("a positioned tooltip must not get a focus box")
	}
	if !strings.Contains(string(out), `class="positioned-tooltip"`) {
		t.Fatal("positioned tooltip was not rendered")
	}
	if strings.Contains(string(out), "tooltip-trigger") {
		t.Fatal("CSS for focus tooltips must only be added when they are used")
	}
}
```

## D02 · github/github-mcp-server · `pkg/github/pullrequests_test.go` · `TestGetPendingPullRequestReviewForViewerPaginates`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=53/106 | revert_verdict=COMPILE_FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=7, killed=4, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/pkg/github/pullrequests.go b/pkg/github/pullrequests.go
index 5cee8b3..19885ca 100644
--- a/pkg/github/pullrequests.go
+++ b/pkg/github/pullrequests.go
@@ -1990,55 +1990,7 @@ func CreatePullRequestReview(ctx context.Context, client *githubv4.Client, param
 
 func SubmitPendingPullRequestReview(ctx context.Context, client *githubv4.Client, params PullRequestReviewWriteParams) (*mcp.CallToolResult, error) {
-	// First we'll get the current user
-	var getViewerQuery struct {
-		Viewer struct {
-			Login githubv4.String
-		}
-	}
-
-	if err := client.Query(ctx, &getViewerQuery, nil); err != nil {
-		return ghErrors.NewGitHubGraphQLErrorResponse(ctx,
-			"failed to get current user",
-			err,
-		), nil
-	}
-
-	var getLatestReviewForViewerQuery struct {
-		Repository struct {
-			PullRequest struct {
-				Reviews struct {
-					Nodes []struct {
-						ID    githubv4.ID
-						State githubv4.PullRequestReviewState
-						URL   githubv4.URI
-					}
-				} `graphql:"reviews(first: 1, author: $author)"`
-			} `graphql:"pullRequest(number: $prNum)"`
-		} `graphql:"repository(owner: $owner, name: $name)"`
-	}
-
-	vars := map[string]any{
-		"author": githubv4.String(getViewerQuery.Viewer.Login),
-		"owner":  githubv4.String(params.Owner),
-		"name":   githubv4.String(params.Repo),
-		"prNum":  githubv4.Int(params.PullNumber),
-	}
-
-	if err := client.Query(ctx, &getLatestReviewForViewerQuery, vars); err != nil {
-		return ghErrors.NewGitHubGraphQLErrorResponse(ctx,
-			"failed to get latest review for current user",
-			err,
-		), nil
-	}
-
-	// Validate there is one review and the state is pending
-	if len(getLatestReviewForViewerQuery.Repository.PullRequest.Reviews.Nodes) == 0 {
-		return utils.NewToolResultError("No pending review found for the viewer"), nil
-	}
-
-	review := getLatestReviewForViewerQuery.Repository.PullRequest.Reviews.Nodes[0]
-	if review.State != githubv4.PullRequestReviewStatePending {
-		errText := fmt.Sprintf("The latest review, found at %s is not pending", review.URL)
-		return utils.NewToolResultError(errText), nil
+	review, result := getPendingPullRequestReviewForViewer(ctx, client, params.Owner, params.Repo, params.PullNumber)
+	if result != nil {
+		return result, nil
 	}
 
@@ -2056,5 +2008,5 @@ func SubmitPendingPullRequestReview(ctx context.Context, client *githubv4.Client
 		&submitPullRequestReviewMutation,
 		githubv4.SubmitPullRequestReviewInput{
-			PullRequestReviewID: &review.ID,
+			PullRequestReviewID: review,
 			Event:               githubv4.PullRequestReviewEvent(params.Event),
 			Body:                newGQLStringlikePtr[githubv4.String](&params.Body),
@@ -2075,55 +2027,7 @@ func SubmitPendingPullRequestReview(ctx context.Context, client *githubv4.Client
 
 func DeletePendingPullRequestReview(ctx context.Context, client *githubv4.Client, params PullRequestReviewWriteParams) (*mcp.CallToolResult, error) {
-	// First we'll get the current user
-	var getViewerQuery struct {
-		Viewer struct {
-			Login githubv4.String
-		}
-	}
-
-	if err := client.Query(ctx, &getViewerQuery, nil); err != nil {
-		return ghErrors.NewGitHubGraphQLErrorResponse(ctx,
-			"failed to get current user",
-			err,
-		), nil
-	}
-
-	var getLatestReviewForViewerQuery struct {
-		Repository struct {
-			PullRequest struct {
-				Reviews struct {
-					Nodes []struct {
-						ID    githubv4.ID
-						State githubv4.PullRequestReviewState
-						URL   githubv4.URI
-					}
-				} `graphql:"reviews(first: 1, author: $author)"`
-			} `graphql:"pullRequest(number: $prNum)"`
-		} `graphql:"repository(owner: $owner, name: $name)"`
-	}
-
-	vars := map[string]any{
-		"author": githubv4.String(getViewerQuery.Viewer.Login),
-		"owner":  githubv4.String(params.Owner),
-		"name":   githubv4.String(params.Repo),
-		"prNum":  githubv4.Int(params.PullNumber),
-	}
-
-	if err := client.Query(ctx, &getLatestReviewForViewerQuery, vars); err != nil {
-		return ghErrors.NewGitHubGraphQLErrorResponse(ctx,
-			"failed to get latest review for current user",
-			err,
-		), nil
-	}
-
-	// Validate there is one review and the state is pending
-	if len(getLatestReviewForViewerQuery.Repository.PullRequest.Reviews.Nodes) == 0 {
-		return utils.NewToolResultError("No pending review found for the viewer"), nil
-	}
-
-	review := getLatestReviewForViewerQuery.Repository.PullRequest.Reviews.Nodes[0]
-	if review.State != githubv4.PullRequestReviewStatePending {
-		errText := fmt.Sprintf("The latest review, found at %s is not pending", review.URL)
-		return utils.NewToolResultError(errText), nil
+	review, result := getPendingPullRequestReviewForViewer(ctx, client, params.Owner, params.Repo, params.PullNumber)
+	if result != nil {
+		return result, nil
 	}
 
@@ -2141,5 +2045,5 @@ func DeletePendingPullRequestReview(ctx context.Context, client *githubv4.Client
 		&deletePullRequestReviewMutation,
 		githubv4.DeletePullRequestReviewInput{
-			PullRequestReviewID: &review.ID,
+			PullRequestReviewID: review,
 		},
 		nil,
@@ -2236,55 +2140,7 @@ type AddCommentToPendingReviewParams struct {
 // AddCommentToPendingReviewCall adds a review comment to the viewer's pending pull request review.
 func AddCommentToPendingReviewCall(ctx context.Context, client *githubv4.Client, params AddCommentToPendingReviewParams) (*mcp.CallToolResult, error) {
-	// Get the current user
-	var getViewerQuery struct {
-		Viewer struct {
-			Login githubv4.String
-		}
-	}
-
-	if err := client.Query(ctx, &getViewerQuery, nil); err != nil {
-		return ghErrors.NewGitHubGraphQLErrorResponse(ctx,
-			"failed to get current user",
-			err,
-		), nil
-	}
-
-	var getLatestReviewForViewerQuery struct {
-		Repository struct {
-			PullRequest struct {
-				Reviews struct {
-					Nodes []struct {
-						ID    githubv4.ID
-						State githubv4.PullRequestReviewState
-						URL   githubv4.URI
-					}
-				} `graphql:"reviews(first: 1, author: $author)"`
-			} `graphql:"pullRequest(number: $prNum)"`
-		} `graphql:"repository(owner: $owner, name: $name)"`
-	
... [truncated]
```

### Newly Added Test Function (`TestGetPendingPullRequestReviewForViewerPaginates`)
```go
func TestGetPendingPullRequestReviewForViewerPaginates(t *testing.T) {
	t.Parallel()

	var reviewQueries atomic.Int32
	transport := NewMockRoundTripper().OnRequest(http.MethodPost, "/graphql", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))

		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(request.Query, "viewer"):
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"viewer": map[string]any{"id": "U_viewer"},
				},
			}))
		case strings.Contains(request.Query, "reviews"):
			queryNumber := reviewQueries.Add(1)
			if queryNumber == 1 {
				assert.Nil(t, request.Variables["after"])
				require.NoError(t, json.NewEncoder(w).Encode(pendingReviewsResponse(
					[]pendingReviewQueryReview{{id: "PR_other", authorID: "U_other"}},
					true,
					"cursor-1",
				)))
				return
			}

			assert.Equal(t, "cursor-1", request.Variables["after"])
			require.NoError(t, json.NewEncoder(w).Encode(pendingReviewsResponse(
				[]pendingReviewQueryReview{{id: "PR_viewer", authorID: "U_viewer"}},
				false,
				"",
			)))
		default:
			t.Fatalf("unexpected GraphQL query: %s", request.Query)
		}
	})

	client := githubv4.NewClient(&http.Client{Transport: transport})
	reviewID, result := getPendingPullRequestReviewForViewer(context.Background(), client, "owner", "repo", 42)

	require.Nil(t, result)
	require.NotNil(t, reviewID)
	assert.Equal(t, githubv4.ID("PR_viewer"), *reviewID)
	assert.Equal(t, int32(2), reviewQueries.Load())
}
```

## D03 · gofiber/fiber · `binder/form_test.go` · `Test_FormBinder_BindMultipart_SameKeyTwice`
Mechanical signals: flags=['PASS_ON_REVERT', 'REDUNDANT'] | diff_lines_hit=18/34 | revert_verdict=PASS_ON_REVERT | kill_class=REDUNDANT (covered_mutants=10, killed=3, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/binder/form.go b/binder/form.go
index 29db95fa..246bf2d8 100644
--- a/binder/form.go
+++ b/binder/form.go
@@ -91,5 +91,7 @@ func (b *FormBinding) bindMultipart(req *fasthttp.Request, out any) error {
 	// multipart form is always filed into one.
 	mode := bindModeFor(out)
-	if mode == bindPairs {
+	// The struct decoder only reads the map, so its values need no copy.
+	readOnly := mode == bindPairs
+	if readOnly {
 		mode = bindMap
 	}
@@ -98,5 +100,9 @@ func (b *FormBinding) bindMultipart(req *fasthttp.Request, out any) error {
 
 	for key, values := range multipartForm.Value {
-		err = data.bindAll(b.Name(), out, key, values, b.EnableSplitting, true)
+		if readOnly {
+			err = data.bindValues(b.Name(), out, key, values, b.EnableSplitting)
+		} else {
+			err = data.bindAll(b.Name(), out, key, values, b.EnableSplitting, true)
+		}
 		if err != nil {
 			return err
diff --git a/binder/mapping.go b/binder/mapping.go
index 02296d3c..631a1f8f 100644
--- a/binder/mapping.go
+++ b/binder/mapping.go
@@ -419,5 +419,5 @@ func parseToStruct(aliasTag string, out any, data map[string][]string, files ...
 	// would reset the decoder's type cache on every request.
 	if err := schemaDecoder.Decode(out, data, files...); err != nil {
-		return fmt.Errorf("%w", err)
+		return err //nolint:wrapcheck // a wrap adds no context and costs a formatted message per failed bind
 	}
 
@@ -460,5 +460,5 @@ func parseValuesToStruct(aliasTag string, out any, keys, values []string) error
 
 	if err := schemaDecoder.DecodeValues(out, keys, values); err != nil {
-		return fmt.Errorf("%w", err)
+		return err //nolint:wrapcheck // a wrap adds no context and costs a formatted message per failed bind
 	}
 
@@ -1108,4 +1108,28 @@ func (d *bindData) bindAll(aliasTag string, out any, key string, values []string
 }
 
+// bindValues files values under key as bindAll does. The struct decoder only
+// reads them, so the slice is filed without a copy when key is new and no
+// value splits.
+func (d *bindData) bindValues(aliasTag string, out any, key string, values []string, enableSplitting bool) error { //nolint:revive // the flag is the binder's setting
+	key, err := bindKey(key, true)
+	if err != nil {
+		return err
+	}
+	if _, filed := d.values[key]; !filed && len(values) > 0 &&
+		(!enableSplitting || !slices.ContainsFunc(values, hasComma)) {
+		// Clipped, so that a later append for the same key copies the slice.
+		d.values[key] = slices.Clip(values)
+		return nil
+	}
+	for _, value := range values {
+		d.split(aliasTag, out, key, value, enableSplitting)
+	}
+	return nil
+}
+
+func hasComma(s string) bool {
+	return strings.IndexByte(s, ',') >= 0
+}
+
 // split files value under key, split at its commas when splitting is on and
 // the key names a slice of out's.

```

### Newly Added Test Function (`Test_FormBinder_BindMultipart_SameKeyTwice`)
```go
func Test_FormBinder_BindMultipart_SameKeyTwice(t *testing.T) {
	t.Parallel()
	b := &FormBinding{EnableSplitting: true}

	type payload struct {
		Tags []string `form:"tags"`
	}

	req := newMultipartRequestWith(t, func(mw *multipart.Writer) {
		require.NoError(t, mw.WriteField("tags", "a"))
		require.NoError(t, mw.WriteField("tags", "b"))
		require.NoError(t, mw.WriteField("tags", "c"))
		require.NoError(t, mw.WriteField("tags[]", "d,e"))
	})

	var p payload
	require.NoError(t, b.Bind(req, &p))
	require.ElementsMatch(t, []string{"a", "b", "c", "d", "e"}, p.Tags)

	form, err := req.MultipartForm()
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b", "c"}, form.Value["tags"])
	require.Equal(t, []string{"d,e"}, form.Value["tags[]"])
}
```

## D04 · labstack/echo · `json_test.go` · `TestDefaultJSONCodec_Decode_LargeBodyThenNormal`
Mechanical signals: flags=['PASS_ON_REVERT', 'REDUNDANT'] | diff_lines_hit=10/35 | revert_verdict=PASS_ON_REVERT | kill_class=REDUNDANT (covered_mutants=8, killed=2, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/json.go b/json.go
index a969ccb..d5fc929 100644
--- a/json.go
+++ b/json.go
@@ -5,5 +5,7 @@ package echo
 
 import (
+	"bytes"
 	"encoding/json"
+	"sync"
 )
 
@@ -11,4 +13,15 @@ import (
 type DefaultJSONSerializer struct{}
 
+// jsonBufPool reuses buffers for reading request bodies during JSON
+// deserialization, avoiding the per-request decoder and its internal read
+// buffer that json.NewDecoder allocates.
+var jsonBufPool = sync.Pool{New: newJSONBuf}
+
+func newJSONBuf() any { return new(bytes.Buffer) }
+
+// maxPooledJSONBuf caps the capacity of buffers returned to jsonBufPool so a
+// single large request body cannot pin an oversized buffer in the pool.
+const maxPooledJSONBuf = 1 << 16 // 64 KiB
+
 // Serialize converts an interface into a json and writes it to the response.
 // You can optionally use the indent parameter to produce pretty JSONs.
@@ -22,6 +35,27 @@ func (d DefaultJSONSerializer) Serialize(c *Context, target any, indent string)
 
 // Deserialize reads a JSON from a request body and converts it into an interface.
+//
+// The body is read into a pooled buffer and decoded with json.Unmarshal rather
+// than streaming through json.NewDecoder. This avoids allocating a decoder and
+// its internal read buffer on every request. json.Unmarshal does not retain a
+// reference to the input slice, so the buffer is safe to reuse afterwards.
+//
+// Note: the full request body is read into memory before decoding. As with any
+// JSON parser, decoding untrusted input can allocate large amounts of memory;
+// guard such endpoints with middleware.BodyLimit (or http.MaxBytesReader),
+// which makes the body read here fail fast once the limit is exceeded.
 func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
-	if err := json.NewDecoder(c.Request().Body).Decode(target); err != nil {
+	buf := jsonBufPool.Get().(*bytes.Buffer)
+	buf.Reset()
+	defer func() {
+		// Do not return oversized buffers to the pool — they would pin memory.
+		if buf.Cap() <= maxPooledJSONBuf {
+			jsonBufPool.Put(buf)
+		}
+	}()
+	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+		return ErrBadRequest.Wrap(err)
+	}
+	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}

```

### Newly Added Test Function (`TestDefaultJSONCodec_Decode_LargeBodyThenNormal`)
```go
func TestDefaultJSONCodec_Decode_LargeBodyThenNormal(t *testing.T) {
	e := New()
	bigName := strings.Repeat("z", 100*1024) // 100 KiB > 64 KiB cap
	var big user
	err := deserializeJSON(e, fmt.Sprintf(`{"id":1,"name":%q}`, bigName), &big)
	assert.NoError(t, err)
	assert.Equal(t, user{ID: 1, Name: bigName}, big)

	var small user
	err = deserializeJSON(e, userJSON, &small)
	assert.NoError(t, err)
	assert.Equal(t, user{ID: 1, Name: "Jon Snow"}, small)
}
```

## D05 · d2lang/d2 · `d2layouts/d2talalayout/internal/routing/nested_channels_test.go` · `TestNestedChannelsKeepPortsApart`
Mechanical signals: flags=['PASS_ON_REVERT'] | diff_lines_hit=11/31 | revert_verdict=PASS_ON_REVERT | kill_class=SOLE_KILLER (covered_mutants=7, killed=3, sole_killed=2)

### PR Production Code Diff
```diff
diff --git a/d2layouts/d2talalayout/internal/routing/nested_channels.go b/d2layouts/d2talalayout/internal/routing/nested_channels.go
index 693f3eaa6..522d78b70 100644
--- a/d2layouts/d2talalayout/internal/routing/nested_channels.go
+++ b/d2layouts/d2talalayout/internal/routing/nested_channels.go
@@ -139,4 +139,8 @@ func fanTraversal(e *layoutgraph.Edge, fromBlock, toBlock *layoutgraph.Node) (*l
 }
 
+// How near a corner a port may normally slide for its connection to run straight.
+// A standard arrowhead is 12px across, so it clears the corner by half its width.
+const nestedCornerInset = 12
+
 type nestedTrack struct {
 	edge                         *layoutgraph.Edge
@@ -145,4 +149,5 @@ type nestedTrack struct {
 	start, end, fromPort, toPort geo.Point // flow-axis x, transverse y
 	fromSlot, toSlot             [2]float64
+	fromReach, toReach           [2]float64 // slots widened toward a corner
 	channel                      float64
 	sharedFace                   bool
@@ -235,10 +240,11 @@ func allocateNestedTracks(g *layoutgraph.Graph, tracks []*nestedTrack, labels *n
 			if len(group) > 1 && step*span < fanMarkerPitch && span >= float64(len(group))*fanMarkerPitch &&
 				slices.ContainsFunc(group, func(t *nestedTrack) bool { return t.edge.HasArrowTo(n) }) {
-				// Arrowheads need a full pitch between middle ports; the two
-				// end margins each need only half a pitch (and at least 5% of the face).
+				// Arrowheads need a full pitch between ports, which leaves at
+				// least half a pitch at either end.
 				step = max(step, fanMarkerPitch/span)
 				slotMargin = fanMarkerPitch / 2
 			}
-			cornerMargin := faceCornerMargin(span, slotMargin)
+			cornerMargin := faceCornerMargin(span, nestedCornerInset)
+			nearMargin := faceCornerMargin(span, min(fanMarkerPitch/2, span/3))
 			for i, t := range group {
 				t.sharedFace = t.sharedFace || len(group) > 1
@@ -246,15 +252,16 @@ func allocateNestedTracks(g *layoutgraph.Graph, tracks []*nestedTrack, labels *n
 				p := t.face(n, out, center)
 				// Slot edges are halfway to the adjacent default ports; inset
-				// each by half the marker clearance so separated arrivals stay visible,
-				// while keeping the outer face ends clear of the closed 5% corners.
+				// each by slotMargin so separated arrivals stay visible, and the
+				// outer ends by cornerMargin.
 				l, h := t.face(n, out, center-step/2).Y, t.face(n, out, center+step/2).Y
 				loMargin, hiMargin := slotMargin, slotMargin
+				loNear, hiNear := slotMargin, slotMargin
 				if i == 0 {
 					l = faceLo
-					loMargin = cornerMargin
+					loMargin, loNear = cornerMargin, nearMargin
 				}
 				if i == len(group)-1 {
 					h = faceHi
-					hiMargin = cornerMargin
+					hiMargin, hiNear = cornerMargin, nearMargin
 				}
 				slotLo := l + min((h-l)/2, loMargin)
@@ -265,9 +272,10 @@ func allocateNestedTracks(g *layoutgraph.Graph, tracks []*nestedTrack, labels *n
 				}
 				slot := [2]float64{slotLo, slotHi}
+				reach := [2]float64{l + min((h-l)/2, loNear), h - min((h-l)/2, hiNear)}
 				p.Y = min(slot[1], max(slot[0], p.Y))
 				if out {
-					t.fromPort, t.fromSlot = p, slot
+					t.fromPort, t.fromSlot, t.fromReach = p, slot, reach
 				} else {
-					t.toPort, t.toSlot = p, slot
+					t.toPort, t.toSlot, t.toReach = p, slot, reach
 				}
 			}
@@ -278,4 +286,8 @@ func allocateNestedTracks(g *layoutgraph.Graph, tracks []*nestedTrack, labels *n
 	for _, t := range tracks {
 		lo, hi := max(t.fromSlot[0], t.toSlot[0]), min(t.fromSlot[1], t.toSlot[1])
+		if lo > hi && math.Abs(t.fromPort.Y-t.toPort.Y) < fanMarkerPitch {
+			// So small a bend looks like a mistake. Come nearer a corner instead.
+			lo, hi = max(t.fromReach[0], t.toReach[0]), min(t.fromReach[1], t.toReach[1])
+		}
 		if lo <= hi {
 			y := min(hi, max(lo, (t.fromPort.Y+t.toPort.Y)/2))
diff --git a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
index b0935e58d..024a5ccdd 100644
--- a/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
+++ b/d2layouts/d2talalayout/internal/routing/nested_port_alignment.go
@@ -47,5 +47,5 @@ func alignNestedPorts(tracks []*nestedTrack, guard *routeWorkGuard) error {
 			rr := owners[n]
 			if rr == nil {
-				rr = &row{span: faceHi - faceLo, pitch: fanMarkerPitch, margin: layoutgraph.MinPortClearance / 2}
+				rr = &row{span: faceHi - faceLo, pitch: fanMarkerPitch, margin: nestedCornerInset}
 				owners[n] = rr
 				rows = append(rows, rr)
@@ -65,16 +65,15 @@ func alignNestedPorts(tracks []*nestedTrack, guard *routeWorkGuard) error {
 		for _, r := range owners {
 			sort.SliceStable(r.list, func(i, j int) bool { return *r.list[i].p < *r.list[j].p })
-			span := r.span
-			if !r.marked {
-				// Unmarked source tails have no arrowheads; on compact boxes
-				// match allocateNestedTracks's corner margin and tighter tail pitch.
-				if span < float64(len(r.list)+1)*fanMarkerPitch {
-					r.margin = layoutgraph.MinPortClearance / 4
+			if room := r.span / float64(len(r.list)+1); room < fanMarkerPitch {
+				// On a short or crowded face, half a pitch at the corners will do.
+				// Source tails have no arrowheads, so half a pitch between them will
+				// do too. With less room than that, they also come nearer the corners.
+				r.margin = fanMarkerPitch / 2
+				if !r.marked {
 					r.pitch = fanMarkerPitch / 2
+					if room < r.pitch {
+						r.margin = layoutgraph.MinPortClearance / 4
+					}
 				}
-			} else if span < float64(len(r.list)+1)*fanMarkerPitch && span >= float64(len(r.list))*fanMarkerPitch {
-				// Match allocateNestedTracks: arrowheads need fanMarkerPitch between
-				// neighbors and half a pitch at the box corners.
-				r.margin = fanMarkerPitch / 2
 			}
 			for _, s := range r.list {

```

### Newly Added Test Function (`TestNestedChannelsKeepPortsApart`)
```go
func TestNestedChannelsKeepPortsApart(t *testing.T) {
	for _, mirror := range []float64{1, -1} {
		t.Run(fmt.Sprintf("mirror=%g", mirror), func(t *testing.T) {
			g, add := corridorFixture()
			centered := func(x, y, width, height float64) *layoutgraph.Node {
				return add(mirror*x-width/2, y, width, height)
			}
			from := centered(22, 0, 44, 40)
			frame := centered(0, 140, 160, 100)
			frame.Hierarchy.Levels()[frame] = 1
			for _, to := range []*layoutgraph.Node{centered(-40, 160, 40, 40), centered(16, 160, 20, 40)} {
				g.AddNodeToContainer(frame, to)
				g.Connect(from, to).TargetArrowhead = layoutgraph.TriangleArrowhead
			}

			if err := RouteNestedChannels(t.Context(), g, nil, false); err != nil {
				t.Fatal(err)
			}
			p := g.Edges[1].Points
			if len(p) != 4 || math.Abs(p[0].X-mirror*88/3) > 1e-9 || p[3].X != mirror*16 {
				t.Fatalf("got %s", geo.Points(p).ToString())
			}
		})
	}
}
```

## D06 · labstack/echo · `client_ip_security_test.go` · `TestContextRealIPPreservesCustomExtractor`
Mechanical signals: flags=['ZERO_DIFF_HIT', 'PASS_ON_REVERT'] | diff_lines_hit=0/46 | revert_verdict=PASS_ON_REVERT | kill_class=NO_MUTANT_ON_COVERED_LINES (covered_mutants=0, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/context.go b/context.go
index dd5f11c..07b24e0 100644
--- a/context.go
+++ b/context.go
@@ -10,5 +10,4 @@ import (
 	"io"
 	"mime/multipart"
-	"net"
 	"net/http"
 	"net/url"
@@ -41,7 +40,8 @@ type Context interface {
 	Scheme() string
 
-	// RealIP returns the client's network address based on `X-Forwarded-For`
-	// or `X-Real-IP` request header.
-	// The behavior can be configured using `Echo#IPExtractor`.
+	// RealIP returns the client IP from Echo#IPExtractor, or the connection peer
+	// when no extractor is configured. Forwarding headers are ignored by default.
+	// Applications behind proxies must configure an extractor that trusts only
+	// their own proxies to recover individual client addresses.
 	RealIP() string
 
@@ -300,22 +300,6 @@ func (c *context) RealIP() string {
 		return c.echo.IPExtractor(c.request)
 	}
-	// Fall back to legacy behavior
-	if ip := c.request.Header.Get(HeaderXForwardedFor); ip != "" {
-		i := strings.IndexAny(ip, ",")
-		if i > 0 {
-			xffip := strings.TrimSpace(ip[:i])
-			xffip = strings.TrimPrefix(xffip, "[")
-			xffip = strings.TrimSuffix(xffip, "]")
-			return xffip
-		}
-		return ip
-	}
-	if ip := c.request.Header.Get(HeaderXRealIP); ip != "" {
-		ip = strings.TrimPrefix(ip, "[")
-		ip = strings.TrimSuffix(ip, "]")
-		return ip
-	}
-	ra, _, _ := net.SplitHostPort(c.request.RemoteAddr)
-	return ra
+	// Forwarding headers are client-controlled unless a trusted proxy extractor is configured.
+	return extractIP(c.request)
 }
 
diff --git a/echo.go b/echo.go
index 99debe7..6455e8c 100644
--- a/echo.go
+++ b/echo.go
@@ -98,5 +98,8 @@ type Echo struct {
 	Renderer         Renderer
 	Logger           Logger
-	IPExtractor      IPExtractor
+	// IPExtractor defines how Context.RealIP determines the client IP address.
+	// If nil, only the connection peer is used. Applications behind a proxy must
+	// configure a header extractor that trusts only their own proxies.
+	IPExtractor IPExtractor
 	// SchemeExtractor defines the strategy for determining the request scheme (`http` or `https`),
 	// particularly important when behind proxies or load balancers that terminate TLS.
diff --git a/ip.go b/ip.go
index dce51f5..4de5e65 100644
--- a/ip.go
+++ b/ip.go
@@ -25,5 +25,6 @@ In Echo, this can be done by configuring `Echo#IPExtractor` appropriately.
 This guides show you why and how.
 
-> Note: if you don't set `Echo#IPExtractor` explicitly, Echo fallback to legacy behavior, which is not a good choice.
+> Note: if you don't set `Echo#IPExtractor` explicitly, Echo uses the connection peer and ignores forwarding headers.
+> Applications behind proxies must configure a trusted proxy extractor to recover individual client addresses.
 
 Let's start from two questions to know the right direction:
@@ -115,8 +116,8 @@ To control this behavior, use [`TrustOption`](https://godoc.org/github.com/labst
 ## About default behavior
 
-In default behavior, Echo sees all of first XFF header, X-Real-IP header and IP from network layer.
-
-As you might already notice, after reading this article, this is not good.
-Sole reason this is default is just backward compatibility.
+By default, Echo uses the connection peer from req.RemoteAddr and ignores X-Forwarded-For and X-Real-IP.
+This prevents clients from choosing their own identity for rate limiting, access control, or proxy forwarding.
+Behind a proxy, all clients share that proxy's address unless Echo#IPExtractor is configured.
+Configure a header extractor with trust options limited to your own proxies before relying on individual client IPs.
 
 ## Private IP ranges
diff --git a/middleware/proxy.go b/middleware/proxy.go
index a619e9e..5631f99 100644
--- a/middleware/proxy.go
+++ b/middleware/proxy.go
@@ -233,6 +233,7 @@ func (b *roundRobinBalancer) Next(c echo.Context) *ProxyTarget {
 //
 // Proxy middleware forwards the request to upstream server using a configured load balancing technique.
-// The unvalidated Forwarded header is removed. Configure Echo#IPExtractor to
-// validate proxy-supplied client identities before trusting X-Real-IP upstream.
+// The unvalidated Forwarded header is removed. X-Real-IP is overwritten with
+// Context.RealIP(), which uses the connection peer unless Echo#IPExtractor is configured.
+// Configure a trusted proxy extractor when Echo is behind a proxy.
 func Proxy(balancer ProxyBalancer) echo.MiddlewareFunc {
 	c := DefaultProxyConfig
@@ -288,9 +289,7 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 			// Fix header
-			// Basically it's not good practice to unconditionally pass incoming x-real-ip header to upstream.
-			// However, for backward compatibility, legacy behavior is preserved unless you configure Echo#IPExtractor.
-			if req.Header.Get(echo.HeaderXRealIP) == "" || c.Echo().IPExtractor != nil {
-				req.Header.Set(echo.HeaderXRealIP, c.RealIP())
-			}
+			// Derive the upstream identity from the configured extractor or the connection peer.
+			clientIP := c.RealIP()
+			req.Header.Set(echo.HeaderXRealIP, clientIP)
 			// Always overwrite X-Forwarded-Proto. c.Scheme() uses an incoming X-Forwarded-Proto header only when it comes
 			// from a trusted address (see Echo#SchemeExtractor), so clients cannot spoof the scheme seen by the upstream.
@@ -331,5 +330,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 				// ReverseProxy validates upgrades and closes both sides when a tunnel ends.
-				proxyHTTP(tgt, c, config).ServeHTTP(res, req)
+				proxyHTTP(tgt, c, config, clientIP).ServeHTTP(res, req)
 
 				err, hasError := c.Get("_error").(error)
@@ -356,5 +355,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 const StatusCodeContextCanceled = 499
 
-func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig) http.Handler {
+func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig, clientIP string) http.Handler {
 	// The HTTP transport also handles WebSocket upgrades. Normalize WebSocket
 	// target sche
... [truncated]
```

### Newly Added Test Function (`TestContextRealIPPreservesCustomExtractor`)
```go
func TestContextRealIPPreservesCustomExtractor(t *testing.T) {
	e := New()
	e.IPExtractor = func(r *http.Request) string {
		return r.Header.Get("Custom-Client-IP")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Custom-Client-IP", "203.0.113.10")
	assert.Equal(t, "203.0.113.10", e.NewContext(req, httptest.NewRecorder()).RealIP())
}
```

## D07 · labstack/echo · `middleware/redirect_test.go` · `TestRedirectValidAuthority`
Mechanical signals: flags=['PASS_ON_REVERT', 'REDUNDANT'] | diff_lines_hit=18/52 | revert_verdict=PASS_ON_REVERT | kill_class=REDUNDANT (covered_mutants=14, killed=3, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/middleware/redirect.go b/middleware/redirect.go
index bb7045c..45f0bd0 100644
--- a/middleware/redirect.go
+++ b/middleware/redirect.go
@@ -135,14 +135,55 @@ func (config RedirectConfig) ToMiddleware() (echo.MiddlewareFunc, error) {
 
 			req, scheme := c.Request(), c.Scheme()
+			if req.URL.Path == "*" {
+				return next(c)
+			}
+			switch scheme {
+			case "ws":
+				scheme = "http"
+			case "wss":
+				scheme = "https"
+			}
 			host := req.Host
-			if ok, url := config.redirect(scheme, host, req.RequestURI); ok {
-				return c.Redirect(config.Code, url)
+			ok, target := config.redirect(scheme, host, "")
+			if !ok {
+				return next(c)
 			}
-
-			return next(c)
+			if !isValidRedirectHost(host) {
+				return echo.ErrBadRequest
+			}
+			uri := req.RequestURI
+			if uri == "" || uri[0] != '/' {
+				uri = req.URL.RequestURI()
+			}
+			// The host already anchors this absolute URL, so preserve leading path
+			// slashes. Only control characters need escaping here.
+			return c.Redirect(config.Code, target+escapeControlChars(uri))
 		}
 	}, nil
 }
 
+func hasWWWPrefix(host string) bool {
+	return len(host) >= len(www) && strings.EqualFold(host[:len(www)], www)
+}
+
+func stripWWWPrefix(host string) string {
+	if hasWWWPrefix(host) {
+		return host[len(www):]
+	}
+	return host
+}
+
+// isValidRedirectHost checks the authority before it is used in a Location.
+// Check the stripped host too, as removing a bare www. would leave no hostname.
+func isValidRedirectHost(host string) bool {
+	host = stripWWWPrefix(host)
+	if host == "" || host[0] == ':' || host[0] == '.' {
+		return false
+	}
+	// net/http validates Host syntax. Reject percent escapes too, since a
+	// browser could interpret them as authority delimiters in Location.
+	return !strings.Contains(host, "%")
+}
+
 var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 	if scheme != "https" {
@@ -154,6 +195,6 @@ var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 	// Redirect if not HTTPS OR missing www prefix (needs either fix)
-	if scheme != "https" || !strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www) // Remove www if present to avoid duplication
+	if scheme != "https" || !hasWWWPrefix(host) {
+		host = stripWWWPrefix(host) // Remove www if present to avoid duplication
 		return true, "https://www." + host + uri
 	}
@@ -163,6 +204,6 @@ var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 	// Redirect if not HTTPS OR has www prefix (needs either fix)
-	if scheme != "https" || strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www)
+	if scheme != "https" || hasWWWPrefix(host) {
+		host = stripWWWPrefix(host)
 		return true, "https://" + host + uri
 	}
@@ -171,5 +212,5 @@ var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 
 var redirectWWW = func(scheme, host, uri string) (bool, string) {
-	if !strings.HasPrefix(host, www) {
+	if !hasWWWPrefix(host) {
 		return true, scheme + "://www." + host + uri
 	}
@@ -178,6 +219,6 @@ var redirectWWW = func(scheme, host, uri string) (bool, string) {
 
 var redirectNonWWW = func(scheme, host, uri string) (bool, string) {
-	if strings.HasPrefix(host, www) {
-		return true, scheme + "://" + host[4:] + uri
+	if hasWWWPrefix(host) {
+		return true, scheme + "://" + host[len(www):] + uri
 	}
 	return false, ""

```

### Newly Added Test Function (`TestRedirectValidAuthority`)
```go
func TestRedirectValidAuthority(t *testing.T) {
	for _, host := range []string{"example.com", "example.com:8080", "[::1]", "[::1]:8080"} {
		t.Run(host, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/docs", nil)
			req.Host = host
			rec := httptest.NewRecorder()
			assert.NoError(t, HTTPSRedirect()(func(*echo.Context) error { return nil })(e.NewContext(req, rec)))
			assert.Equal(t, "https://"+host+"/docs", rec.Header().Get(echo.HeaderLocation))
		})
	}
}
```

## D08 · labstack/echo · `middleware/client_ip_security_test.go` · `TestClientIPTrustedProxySeparatesClients`
Mechanical signals: flags=['ZERO_DIFF_HIT', 'PASS_ON_REVERT'] | diff_lines_hit=0/46 | revert_verdict=PASS_ON_REVERT | kill_class=NO_MUTANT_ON_COVERED_LINES (covered_mutants=0, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/context.go b/context.go
index dd5f11c..07b24e0 100644
--- a/context.go
+++ b/context.go
@@ -10,5 +10,4 @@ import (
 	"io"
 	"mime/multipart"
-	"net"
 	"net/http"
 	"net/url"
@@ -41,7 +40,8 @@ type Context interface {
 	Scheme() string
 
-	// RealIP returns the client's network address based on `X-Forwarded-For`
-	// or `X-Real-IP` request header.
-	// The behavior can be configured using `Echo#IPExtractor`.
+	// RealIP returns the client IP from Echo#IPExtractor, or the connection peer
+	// when no extractor is configured. Forwarding headers are ignored by default.
+	// Applications behind proxies must configure an extractor that trusts only
+	// their own proxies to recover individual client addresses.
 	RealIP() string
 
@@ -300,22 +300,6 @@ func (c *context) RealIP() string {
 		return c.echo.IPExtractor(c.request)
 	}
-	// Fall back to legacy behavior
-	if ip := c.request.Header.Get(HeaderXForwardedFor); ip != "" {
-		i := strings.IndexAny(ip, ",")
-		if i > 0 {
-			xffip := strings.TrimSpace(ip[:i])
-			xffip = strings.TrimPrefix(xffip, "[")
-			xffip = strings.TrimSuffix(xffip, "]")
-			return xffip
-		}
-		return ip
-	}
-	if ip := c.request.Header.Get(HeaderXRealIP); ip != "" {
-		ip = strings.TrimPrefix(ip, "[")
-		ip = strings.TrimSuffix(ip, "]")
-		return ip
-	}
-	ra, _, _ := net.SplitHostPort(c.request.RemoteAddr)
-	return ra
+	// Forwarding headers are client-controlled unless a trusted proxy extractor is configured.
+	return extractIP(c.request)
 }
 
diff --git a/echo.go b/echo.go
index 99debe7..6455e8c 100644
--- a/echo.go
+++ b/echo.go
@@ -98,5 +98,8 @@ type Echo struct {
 	Renderer         Renderer
 	Logger           Logger
-	IPExtractor      IPExtractor
+	// IPExtractor defines how Context.RealIP determines the client IP address.
+	// If nil, only the connection peer is used. Applications behind a proxy must
+	// configure a header extractor that trusts only their own proxies.
+	IPExtractor IPExtractor
 	// SchemeExtractor defines the strategy for determining the request scheme (`http` or `https`),
 	// particularly important when behind proxies or load balancers that terminate TLS.
diff --git a/ip.go b/ip.go
index dce51f5..4de5e65 100644
--- a/ip.go
+++ b/ip.go
@@ -25,5 +25,6 @@ In Echo, this can be done by configuring `Echo#IPExtractor` appropriately.
 This guides show you why and how.
 
-> Note: if you don't set `Echo#IPExtractor` explicitly, Echo fallback to legacy behavior, which is not a good choice.
+> Note: if you don't set `Echo#IPExtractor` explicitly, Echo uses the connection peer and ignores forwarding headers.
+> Applications behind proxies must configure a trusted proxy extractor to recover individual client addresses.
 
 Let's start from two questions to know the right direction:
@@ -115,8 +116,8 @@ To control this behavior, use [`TrustOption`](https://godoc.org/github.com/labst
 ## About default behavior
 
-In default behavior, Echo sees all of first XFF header, X-Real-IP header and IP from network layer.
-
-As you might already notice, after reading this article, this is not good.
-Sole reason this is default is just backward compatibility.
+By default, Echo uses the connection peer from req.RemoteAddr and ignores X-Forwarded-For and X-Real-IP.
+This prevents clients from choosing their own identity for rate limiting, access control, or proxy forwarding.
+Behind a proxy, all clients share that proxy's address unless Echo#IPExtractor is configured.
+Configure a header extractor with trust options limited to your own proxies before relying on individual client IPs.
 
 ## Private IP ranges
diff --git a/middleware/proxy.go b/middleware/proxy.go
index a619e9e..5631f99 100644
--- a/middleware/proxy.go
+++ b/middleware/proxy.go
@@ -233,6 +233,7 @@ func (b *roundRobinBalancer) Next(c echo.Context) *ProxyTarget {
 //
 // Proxy middleware forwards the request to upstream server using a configured load balancing technique.
-// The unvalidated Forwarded header is removed. Configure Echo#IPExtractor to
-// validate proxy-supplied client identities before trusting X-Real-IP upstream.
+// The unvalidated Forwarded header is removed. X-Real-IP is overwritten with
+// Context.RealIP(), which uses the connection peer unless Echo#IPExtractor is configured.
+// Configure a trusted proxy extractor when Echo is behind a proxy.
 func Proxy(balancer ProxyBalancer) echo.MiddlewareFunc {
 	c := DefaultProxyConfig
@@ -288,9 +289,7 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 			// Fix header
-			// Basically it's not good practice to unconditionally pass incoming x-real-ip header to upstream.
-			// However, for backward compatibility, legacy behavior is preserved unless you configure Echo#IPExtractor.
-			if req.Header.Get(echo.HeaderXRealIP) == "" || c.Echo().IPExtractor != nil {
-				req.Header.Set(echo.HeaderXRealIP, c.RealIP())
-			}
+			// Derive the upstream identity from the configured extractor or the connection peer.
+			clientIP := c.RealIP()
+			req.Header.Set(echo.HeaderXRealIP, clientIP)
 			// Always overwrite X-Forwarded-Proto. c.Scheme() uses an incoming X-Forwarded-Proto header only when it comes
 			// from a trusted address (see Echo#SchemeExtractor), so clients cannot spoof the scheme seen by the upstream.
@@ -331,5 +330,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 				// ReverseProxy validates upgrades and closes both sides when a tunnel ends.
-				proxyHTTP(tgt, c, config).ServeHTTP(res, req)
+				proxyHTTP(tgt, c, config, clientIP).ServeHTTP(res, req)
 
 				err, hasError := c.Get("_error").(error)
@@ -356,5 +355,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 const StatusCodeContextCanceled = 499
 
-func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig) http.Handler {
+func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig, clientIP string) http.Handler {
 	// The HTTP transport also handles WebSocket upgrades. Normalize WebSocket
 	// target sche
... [truncated]
```

### Newly Added Test Function (`TestClientIPTrustedProxySeparatesClients`)
```go
func TestClientIPTrustedProxySeparatesClients(t *testing.T) {
	e := echo.New()
	e.IPExtractor = echo.ExtractIPFromXFFHeader()
	store := NewRateLimiterMemoryStoreWithConfig(RateLimiterMemoryStoreConfig{Rate: 1e-9, Burst: 1})
	e.GET("/", func(c echo.Context) error { return c.NoContent(http.StatusOK) }, RateLimiter(store))
	for _, client := range []string{"198.51.100.10", "198.51.100.11"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "10.0.0.10:1234"
		req.Header.Set(echo.HeaderXForwardedFor, client)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	}
}
```

## D09 · labstack/echo · `middleware/redirect_test.go` · `TestRedirectUnchangedHost`
Mechanical signals: flags=['PASS_ON_REVERT'] | diff_lines_hit=5/52 | revert_verdict=PASS_ON_REVERT | kill_class=SOLE_KILLER (covered_mutants=2, killed=1, sole_killed=1)

### PR Production Code Diff
```diff
diff --git a/middleware/redirect.go b/middleware/redirect.go
index bb7045c..45f0bd0 100644
--- a/middleware/redirect.go
+++ b/middleware/redirect.go
@@ -135,14 +135,55 @@ func (config RedirectConfig) ToMiddleware() (echo.MiddlewareFunc, error) {
 
 			req, scheme := c.Request(), c.Scheme()
+			if req.URL.Path == "*" {
+				return next(c)
+			}
+			switch scheme {
+			case "ws":
+				scheme = "http"
+			case "wss":
+				scheme = "https"
+			}
 			host := req.Host
-			if ok, url := config.redirect(scheme, host, req.RequestURI); ok {
-				return c.Redirect(config.Code, url)
+			ok, target := config.redirect(scheme, host, "")
+			if !ok {
+				return next(c)
 			}
-
-			return next(c)
+			if !isValidRedirectHost(host) {
+				return echo.ErrBadRequest
+			}
+			uri := req.RequestURI
+			if uri == "" || uri[0] != '/' {
+				uri = req.URL.RequestURI()
+			}
+			// The host already anchors this absolute URL, so preserve leading path
+			// slashes. Only control characters need escaping here.
+			return c.Redirect(config.Code, target+escapeControlChars(uri))
 		}
 	}, nil
 }
 
+func hasWWWPrefix(host string) bool {
+	return len(host) >= len(www) && strings.EqualFold(host[:len(www)], www)
+}
+
+func stripWWWPrefix(host string) string {
+	if hasWWWPrefix(host) {
+		return host[len(www):]
+	}
+	return host
+}
+
+// isValidRedirectHost checks the authority before it is used in a Location.
+// Check the stripped host too, as removing a bare www. would leave no hostname.
+func isValidRedirectHost(host string) bool {
+	host = stripWWWPrefix(host)
+	if host == "" || host[0] == ':' || host[0] == '.' {
+		return false
+	}
+	// net/http validates Host syntax. Reject percent escapes too, since a
+	// browser could interpret them as authority delimiters in Location.
+	return !strings.Contains(host, "%")
+}
+
 var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 	if scheme != "https" {
@@ -154,6 +195,6 @@ var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 	// Redirect if not HTTPS OR missing www prefix (needs either fix)
-	if scheme != "https" || !strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www) // Remove www if present to avoid duplication
+	if scheme != "https" || !hasWWWPrefix(host) {
+		host = stripWWWPrefix(host) // Remove www if present to avoid duplication
 		return true, "https://www." + host + uri
 	}
@@ -163,6 +204,6 @@ var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 	// Redirect if not HTTPS OR has www prefix (needs either fix)
-	if scheme != "https" || strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www)
+	if scheme != "https" || hasWWWPrefix(host) {
+		host = stripWWWPrefix(host)
 		return true, "https://" + host + uri
 	}
@@ -171,5 +212,5 @@ var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 
 var redirectWWW = func(scheme, host, uri string) (bool, string) {
-	if !strings.HasPrefix(host, www) {
+	if !hasWWWPrefix(host) {
 		return true, scheme + "://www." + host + uri
 	}
@@ -178,6 +219,6 @@ var redirectWWW = func(scheme, host, uri string) (bool, string) {
 
 var redirectNonWWW = func(scheme, host, uri string) (bool, string) {
-	if strings.HasPrefix(host, www) {
-		return true, scheme + "://" + host[4:] + uri
+	if hasWWWPrefix(host) {
+		return true, scheme + "://" + host[len(www):] + uri
 	}
 	return false, ""

```

### Newly Added Test Function (`TestRedirectUnchangedHost`)
```go
func TestRedirectUnchangedHost(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/docs", nil)
	req.Host = ""
	rec := httptest.NewRecorder()
	called := false
	err := HTTPSRedirect()(func(c *echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	})(e.NewContext(req, rec))
	assert.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get(echo.HeaderLocation))
}
```

## D10 · labstack/echo · `middleware/redirect_test.go` · `TestRedirectAsteriskTarget`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=3/52 | revert_verdict=FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=1, killed=1, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/middleware/redirect.go b/middleware/redirect.go
index bb7045c..45f0bd0 100644
--- a/middleware/redirect.go
+++ b/middleware/redirect.go
@@ -135,14 +135,55 @@ func (config RedirectConfig) ToMiddleware() (echo.MiddlewareFunc, error) {
 
 			req, scheme := c.Request(), c.Scheme()
+			if req.URL.Path == "*" {
+				return next(c)
+			}
+			switch scheme {
+			case "ws":
+				scheme = "http"
+			case "wss":
+				scheme = "https"
+			}
 			host := req.Host
-			if ok, url := config.redirect(scheme, host, req.RequestURI); ok {
-				return c.Redirect(config.Code, url)
+			ok, target := config.redirect(scheme, host, "")
+			if !ok {
+				return next(c)
 			}
-
-			return next(c)
+			if !isValidRedirectHost(host) {
+				return echo.ErrBadRequest
+			}
+			uri := req.RequestURI
+			if uri == "" || uri[0] != '/' {
+				uri = req.URL.RequestURI()
+			}
+			// The host already anchors this absolute URL, so preserve leading path
+			// slashes. Only control characters need escaping here.
+			return c.Redirect(config.Code, target+escapeControlChars(uri))
 		}
 	}, nil
 }
 
+func hasWWWPrefix(host string) bool {
+	return len(host) >= len(www) && strings.EqualFold(host[:len(www)], www)
+}
+
+func stripWWWPrefix(host string) string {
+	if hasWWWPrefix(host) {
+		return host[len(www):]
+	}
+	return host
+}
+
+// isValidRedirectHost checks the authority before it is used in a Location.
+// Check the stripped host too, as removing a bare www. would leave no hostname.
+func isValidRedirectHost(host string) bool {
+	host = stripWWWPrefix(host)
+	if host == "" || host[0] == ':' || host[0] == '.' {
+		return false
+	}
+	// net/http validates Host syntax. Reject percent escapes too, since a
+	// browser could interpret them as authority delimiters in Location.
+	return !strings.Contains(host, "%")
+}
+
 var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 	if scheme != "https" {
@@ -154,6 +195,6 @@ var redirectHTTPS = func(scheme, host, uri string) (bool, string) {
 var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 	// Redirect if not HTTPS OR missing www prefix (needs either fix)
-	if scheme != "https" || !strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www) // Remove www if present to avoid duplication
+	if scheme != "https" || !hasWWWPrefix(host) {
+		host = stripWWWPrefix(host) // Remove www if present to avoid duplication
 		return true, "https://www." + host + uri
 	}
@@ -163,6 +204,6 @@ var redirectHTTPSWWW = func(scheme, host, uri string) (bool, string) {
 var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 	// Redirect if not HTTPS OR has www prefix (needs either fix)
-	if scheme != "https" || strings.HasPrefix(host, www) {
-		host = strings.TrimPrefix(host, www)
+	if scheme != "https" || hasWWWPrefix(host) {
+		host = stripWWWPrefix(host)
 		return true, "https://" + host + uri
 	}
@@ -171,5 +212,5 @@ var redirectNonHTTPSWWW = func(scheme, host, uri string) (ok bool, url string) {
 
 var redirectWWW = func(scheme, host, uri string) (bool, string) {
-	if !strings.HasPrefix(host, www) {
+	if !hasWWWPrefix(host) {
 		return true, scheme + "://www." + host + uri
 	}
@@ -178,6 +219,6 @@ var redirectWWW = func(scheme, host, uri string) (bool, string) {
 
 var redirectNonWWW = func(scheme, host, uri string) (bool, string) {
-	if strings.HasPrefix(host, www) {
-		return true, scheme + "://" + host[4:] + uri
+	if hasWWWPrefix(host) {
+		return true, scheme + "://" + host[len(www):] + uri
 	}
 	return false, ""

```

### Newly Added Test Function (`TestRedirectAsteriskTarget`)
```go
func TestRedirectAsteriskTarget(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodOptions, "*", nil)
	req.Host = "example.com"
	rec := httptest.NewRecorder()
	called := false
	err := HTTPSRedirect()(func(c *echo.Context) error { called = true; return c.NoContent(http.StatusNoContent) })(e.NewContext(req, rec))
	assert.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get(echo.HeaderLocation))
}
```

## D11 · gofiber/fiber · `middleware/cache/cache_test.go` · `Test_CacheDeltaSecondsOverflow`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=10/27 | revert_verdict=FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=6, killed=5, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/middleware/cache/cache.go b/middleware/cache/cache.go
index e6cdfc92..8199f3e7 100644
--- a/middleware/cache/cache.go
+++ b/middleware/cache/cache.go
@@ -811,5 +811,4 @@ func New(config ...Config) fiber.Handler {
 					}
 
-					const maxDeltaSeconds = uint64(math.MaxInt32)
 					ageSeconds := min(entryAge, maxDeltaSeconds)
 
@@ -1158,8 +1157,7 @@ func New(config ...Config) fiber.Handler {
 		ageVal := uint64(0)
 		if b := fieldname.First(&c.Response().Header, fiber.HeaderAge, respCanonical); len(b) > 0 {
-			if v, err := fasthttp.ParseUint(b); err == nil {
-				if v >= 0 {
-					ageVal = uint64(v)
-				}
+			// Age is a delta-seconds too (RFC 9111 Section 5.1).
+			if v, ok := parseUintDirective(b); ok {
+				ageVal = v
 			}
 		} else {
diff --git a/middleware/cache/cachecontrol.go b/middleware/cache/cachecontrol.go
index a732d984..b6e66c49 100644
--- a/middleware/cache/cachecontrol.go
+++ b/middleware/cache/cachecontrol.go
@@ -2,8 +2,10 @@ package cache
 
 import (
+	"bytes"
+	"math"
+
 	"github.com/gofiber/fiber/v3/internal/headerlist"
 	"github.com/gofiber/fiber/v3/internal/mediatype"
 	"github.com/gofiber/utils/v2"
-	"github.com/valyala/fasthttp"
 )
 
@@ -47,13 +49,28 @@ func hasDirective(cc, directive string) bool {
 }
 
+// maxDeltaSeconds is the greatest delta-seconds that becomes a stored lifetime:
+// the ceiling of a response max-age and s-maxage. RFC 9111 Section 1.2.2
+// allows 2^31 or the greatest integer that is convenient to represent; one less
+// than 2^31 is used so that a lifetime still fits a storage driver that keeps
+// its TTL as int32 seconds. Age is only subtracted from a lifetime and is not
+// capped, so one above the ceiling leaves nothing of a lifetime cut to it.
+// Request directives are only compared and keep the value they were sent with.
+const maxDeltaSeconds = uint64(math.MaxInt32)
+
+// parseUintDirective reads a delta-seconds. One too large to parse counts as
+// math.MaxUint64, so a larger value never ends up smaller than a smaller one.
 func parseUintDirective(val []byte) (uint64, bool) {
 	if len(val) == 0 {
 		return 0, false
 	}
-	parsed, err := fasthttp.ParseUint(val)
-	if err != nil || parsed < 0 {
-		return 0, false
+	// uint64 on every platform: fasthttp.ParseUint stops at math.MaxInt, which is 2^31-1 on 386.
+	parsed, err := utils.ParseUint(val)
+	if err != nil {
+		if len(bytes.TrimLeft(val, "0123456789")) != 0 {
+			return 0, false
+		}
+		return math.MaxUint64, true
 	}
-	return uint64(parsed), true
+	return parsed, true
 }
 
@@ -122,10 +139,10 @@ func parseResponseCacheControl(cc []byte) responseCacheControl {
 			if v, ok := parseUintDirective(value); ok {
 				parsed.maxAgeSet = true
-				parsed.maxAge = v
+				parsed.maxAge = min(v, maxDeltaSeconds)
 			}
 		case utils.EqualFold(utils.UnsafeString(key), "s-maxage"):
 			if v, ok := parseUintDirective(value); ok {
 				parsed.sMaxAgeSet = true
-				parsed.sMaxAge = v
+				parsed.sMaxAge = min(v, maxDeltaSeconds)
 			}
 		case utils.EqualFold(utils.UnsafeString(key), "must-revalidate"):

```

### Newly Added Test Function (`Test_CacheDeltaSecondsOverflow`)
```go
func Test_CacheDeltaSecondsOverflow(t *testing.T) {
	t.Parallel()
	const huge = "99999999999999999999"

	// A min-fresh above the freshness left is not met, whatever the lifetime comes from and
	// whether or not the two are above the ceiling of a stored max-age.
	for _, tc := range []struct{ name, origin, expires, minFresh string }{
		{name: "max-age", origin: "public, max-age=5", minFresh: huge},
		{name: "Expires", origin: "public", expires: "Fri, 31 Dec 9999 23:59:59 GMT", minFresh: huge},
		{name: "Expires, both above the ceiling", origin: "public", expires: "Thu, 31 Dec 2099 23:59:59 GMT", minFresh: "2400000000"},
	} {
		t.Run("request min-fresh/"+tc.name, func(t *testing.T) {
			t.Parallel()
			headers := []string{fiber.HeaderCacheControl, tc.origin}
			if tc.expires != "" {
				headers = append(headers, fiber.HeaderExpires, tc.expires)
			}
			app, _ := cacheTestAOrigin(New(), "", headers...)
			cacheTestAExpectBody(t, app, "/", cacheMiss, "1")

			cacheTestAExpectBody(t, app, cacheTestAGetCC("/", "min-fresh="+tc.minFresh), cacheMiss, "2")
		})
	}

	t.Run("request max-stale", func(t *testing.T) {
		t.Parallel()
		clock := clocktest.NewClock(time.Now().Truncate(time.Second))
		app, _ := cacheTestAOrigin(New(Config{clock: clock.Now}), "", fiber.HeaderCacheControl, "public, max-age=1")
		cacheTestAExpectBody(t, app, "/", cacheMiss, "1")
		clock.Add(2 * time.Second)

		cacheTestAExpectBody(t, app, cacheTestAGetCC("/", "max-stale="+huge), cacheHit, "1")
	})

	// An age as large as the lifetime: the response is stale on arrival and is not stored. In the
	// second row the lifetime is cut to the ceiling, and the age is above it.
	for _, tc := range []struct{ name, maxAge, age string }{
		{name: "too large to parse", maxAge: "60", age: huge},
		{name: "age and lifetime above the ceiling", maxAge: "4000000000", age: "3000000000"},
	} {
		t.Run("response Age/"+tc.name, func(t *testing.T) {
			t.Parallel()
			app, _ := cacheTestAOrigin(New(), "", fiber.HeaderCacheControl, "public, max-age="+tc.maxAge, fiber.HeaderAge, tc.age)
			cacheTestAExpectBody(t, app, "/", cacheUnreachable, "1")

			cacheTestAExpectBody(t, app, "/", cacheUnreachable, "2")
		})
	}

	// Age is not capped: one above a generated lifetime above the ceiling still uses it up. The
	// generator keeps Expiration small, which New converts to int, 32 bits on 386.
	t.Run("response Age above a generated lifetime", func(t *testing.T) {
		t.Parallel()
		long := func(fiber.Ctx, *Config) time.Duration { return 2_500_000_000 * time.Second }
		app, _ := cacheTestAOrigin(New(Config{ExpirationGenerator: long}), "", fiber.HeaderAge, "3000000000")
		cacheTestAExpectBody(t, app, "/", cacheUnreachable, "1")
	})

	// The lifetime handed to the storage fits a driver that keeps its TTL as int32 seconds.
	for _, directive := range []string{"max-age", "s-maxage"} {
		t.Run("response "+directive, func(t *testing.T) {
			t.Parallel()
			storage := storagetest.New()
			app, _ := cacheTestAOrigin(New(Config{Storage: storage}), "", fiber.HeaderCacheControl, "public, "+directive+"="+huge)
			cacheTestAExpectBody(t, app, "/", cacheMiss, "1")
			cacheTestAExpectBody(t, app, "/", cacheHit, "1")

			sets := storage.Calls(storagetest.OpSet)
			require.NotEmpty(t, sets)
			for _, call := range sets {
				require.LessOrEqual(t, call.TTL, math.MaxInt32*time.Second, call.Key)
			}
		})
	}

	t.Run("response s-maxage with Authorization", func(t *testing.T) {
		t.Parallel()
		// Too large to parse is still an s-maxage, which lets a shared cache store the response
		// to a request with Authorization (RFC 9111 Section 3.5).
		app, _ := cacheTestAOrigin(New(), "", fiber.HeaderCacheControl, "s-maxage="+huge)
		req := func() *http.Request {
			return apptest.Req(fiber.MethodGet, "/", apptest.WithHeader(fiber.HeaderAuthorization, "Bearer token"))
		}
		cacheTestAExpectBody(t, app, req(), cacheMiss, "1")

		cacheTestAExpectBody(t, app, req(), cacheHit, "1")
	})

	t.Run("request directives", func(t *testing.T) {
		t.Parallel()
		// Only compared, so not clamped: a value too large to parse is above every other one.
		parsed := parseRequestCacheControl([]byte("max-age=" + huge + ", max-stale=" + huge + ", min-fresh=" + huge))
		require.True(t, parsed.maxAgeSet)
		require.Equal(t, uint64(math.MaxUint64), parsed.maxAge)
		require.True(t, parsed.maxStaleSet)
		require.Equal(t, uint64(math.MaxUint64), parsed.maxStale)
		require.True(t, parsed.minFreshSet)
		require.Equal(t, uint64(math.MaxUint64), parsed.minFresh)
	})
}
```

## D12 · gofiber/fiber · `middleware/openapi/schema_test.go` · `Test_OpenAPI_ValidateRulesOnByteSlicesWrittenAsText`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=24/46 | revert_verdict=FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=11, killed=4, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/middleware/openapi/schema.go b/middleware/openapi/schema.go
index 0380ef78..859f5bba 100644
--- a/middleware/openapi/schema.go
+++ b/middleware/openapi/schema.go
@@ -699,11 +699,8 @@ func applyValidateTag(field *reflect.StructField, schema map[string]any) bool {
 	}
 
-	rules := validateTarget{
-		schema:  schema,
-		top:     true,
-		bytes:   isByteSlice(field.Type),
-		numeric: quotedNumber(field),
-		pointer: field.Type.Kind() == reflect.Pointer,
-	}
+	rules := newValidateTarget(schema, field.Type)
+	rules.top = true
+	// Only a JSON body quotes the number; a parameter schema keeps its numeric type.
+	rules.numeric = quotedNumber(field) && schema[schemaKeyType] == schemaTypeString
 	required := false
 	inKeys := false
@@ -740,12 +737,34 @@ func applyValidateTag(field *reflect.StructField, schema map[string]any) bool {
 type validateTarget struct {
 	schema map[string]any
-	// bytes: []byte field; numeric: quoted number; pointer: pointer field.
-	bytes, numeric, pointer bool
-	omitted                 bool
-	top                     bool
+	// typ is the Go type of the value the schema describes.
+	typ reflect.Type
+	// bytes: byte slice value; base64: one written as base64; numeric: quoted number; pointer: pointer value.
+	bytes, base64, numeric, pointer bool
+	omitted                         bool
+	top                             bool
 }
 
+// newValidateTarget is the target for a value of type typ described by schema.
+func newValidateTarget(schema map[string]any, typ reflect.Type) validateTarget {
+	return validateTarget{
+		schema:  schema,
+		typ:     typ,
+		bytes:   isByteSlice(typ),
+		base64:  isByteSlice(typ) && !marshalsItself(derefType(typ)),
+		pointer: typ.Kind() == reflect.Pointer,
+	}
+}
+
+// dive is the target for the elements of a list or the values of a map, which the rules after
+// "dive" constrain as they would a field of the element type.
 func (t validateTarget) dive() validateTarget {
 	next := validateTarget{}
+	if t.typ != nil {
+		switch typ := derefType(t.typ); typ.Kind() {
+		case reflect.Slice, reflect.Array, reflect.Map:
+			next = newValidateTarget(nil, typ.Elem())
+		default:
+		}
+	}
 	for _, keyword := range [...]string{"items", schemaKeyAdditional} {
 		child, ok := t.schema[keyword].(map[string]any)
@@ -790,4 +809,7 @@ func (t *validateTarget) apply(key, value string) {
 		t.bound(value, upperBound)
 	case ruleOneOf:
+		if !t.comparedAsJSON() {
+			return
+		}
 		values := splitRuleParams(value)
 		enum := make([]any, len(values))
@@ -832,7 +854,13 @@ func (t *validateTarget) apply(key, value string) {
 }
 
+// comparedAsJSON reports whether the validator compares the value the schema describes: it compares a byte slice by
+// its length, whatever text it is written as, and a json:",string" number as a number, not the quoted text.
+func (t *validateTarget) comparedAsJSON() bool {
+	return !t.bytes && !t.numeric
+}
+
 // pattern adds a regular expression to a string, unless it has one: a schema holds a single pattern.
 func (t *validateTarget) pattern(expression string) {
-	if t.schema[schemaKeyType] != schemaTypeString || t.bytes || t.numeric {
+	if t.schema[schemaKeyType] != schemaTypeString || !t.comparedAsJSON() {
 		return
 	}
@@ -845,5 +873,5 @@ func (t *validateTarget) pattern(expression string) {
 // or whose JSON string form is not compared as a string ([]byte length or json:",string" values).
 func (t *validateTarget) single(value string) []any {
-	if t.bytes || t.numeric {
+	if !t.comparedAsJSON() {
 		return nil
 	}
@@ -872,8 +900,10 @@ func (t *validateTarget) bound(value string, side boundSide) {
 	switch {
 	case t.numeric:
-	case t.bytes:
+	case t.base64:
 		if n, ok := byteCount(value, 0); ok {
 			setBound(t.schema, strconv.FormatInt(encodedLength(n), 10), side)
 		}
+	case t.bytes:
+		// The validator counts the bytes of a slice that marshals itself, its text can be any length.
 	default:
 		setBound(t.schema, value, side)
@@ -884,5 +914,5 @@ func (t *validateTarget) exclusiveBound(value string, side boundSide) {
 	switch {
 	case t.numeric:
-	case t.bytes:
+	case t.base64:
 		step := int64(-1)
 		if side == lowerBound {
@@ -892,4 +922,5 @@ func (t *validateTarget) exclusiveBound(value string, side boundSide) {
 			setBound(t.schema, strconv.FormatInt(encodedLength(n), 10), side)
 		}
+	case t.bytes:
 	default:
 		setExclusiveBound(t.schema, value, side)

```

### Newly Added Test Function (`Test_OpenAPI_ValidateRulesOnByteSlicesWrittenAsText`)
```go
func Test_OpenAPI_ValidateRulesOnByteSlicesWrittenAsText(t *testing.T) {
	t.Parallel()
	// The validator counts the bytes of a byte slice with a text form, so its text gets no length bounds.
	require.Equal(t, map[string]any{
		"text":  rfM{"type": "string"},
		"texts": rfM{"type": "array", "items": rfM{"type": "string"}},
		"ip":    rfM{"type": "string"},
		"gt":    rfM{"type": "string"},
		// The validator compares a byte slice's length for eq and ne, so its text gets no enum or pattern.
		"eq":    rfM{"type": "string"},
		"ne":    rfM{"type": "string"},
		"eq_in": rfM{"type": "array", "items": rfM{"type": "string"}},
	}, requireProps(t, SchemaOf(validateTextModel{})))
}
```

## D13 · gohugoio/hugo · `commands/hugobuilder_test.go` · `TestFullRebuildSchedulerDoesNotBlock`
Mechanical signals: flags=['ZERO_DIFF_HIT'] | diff_lines_hit=0/41 | revert_verdict=COMPILE_FAIL_ON_REVERT | kill_class=SOLE_KILLER (covered_mutants=0, killed=1, sole_killed=1)

### PR Production Code Diff
```diff
diff --git a/commands/hugobuilder.go b/commands/hugobuilder.go
index ace6e3e0..a3b9b99b 100644
--- a/commands/hugobuilder.go
+++ b/commands/hugobuilder.go
@@ -70,6 +70,6 @@ type hugoBuilder struct {
 	visitedURLs    *types.EvictingQueue[string]
 
-	fullRebuildSem *semaphore.Weighted
-	debounce       func(f func())
+	fullRebuilds *fullRebuildScheduler
+	debounce     func(f func())
 
 	onConfigLoaded func(reloaded bool) error
@@ -703,15 +703,10 @@ func (c *hugoBuilder) fullRebuild(changeType string) {
 		// go.mod may be changed during the build itself, and
 		// we really want to prevent superfluous builds.
-		if !c.fullRebuildSem.TryAcquire(1) {
+		if c.fullRebuilds.busy() {
 			return
 		}
-		c.fullRebuildSem.Release(1)
 	}
 
-	c.fullRebuildSem.Acquire(context.Background(), 1)
-
-	go func() {
-		defer c.fullRebuildSem.Release(1)
-
+	c.fullRebuilds.schedule(func() {
 		c.printChangeDetected(changeType)
 
@@ -751,4 +746,36 @@ func (c *hugoBuilder) fullRebuild(changeType string) {
 			}
 		}
+	})
+}
+
+// fullRebuildScheduler runs full rebuilds one at a time without blocking the caller,
+// which may hold the build lock.
+type fullRebuildScheduler struct {
+	sem     *semaphore.Weighted
+	pending atomic.Bool
+}
+
+func newFullRebuildScheduler() *fullRebuildScheduler {
+	return &fullRebuildScheduler{sem: semaphore.NewWeighted(1)}
+}
+
+func (s *fullRebuildScheduler) busy() bool {
+	if s.pending.Load() || !s.sem.TryAcquire(1) {
+		return true
+	}
+	s.sem.Release(1)
+	return false
+}
+
+// schedule queues rebuild unless one is already queued and not yet started.
+func (s *fullRebuildScheduler) schedule(rebuild func()) {
+	if !s.pending.CompareAndSwap(false, true) {
+		return
+	}
+	go func() {
+		s.sem.Acquire(context.Background(), 1)
+		s.pending.Store(false)
+		defer s.sem.Release(1)
+		rebuild()
 	}()
 }
diff --git a/commands/server.go b/commands/server.go
index 9c99cfd0..6e77f76b 100644
--- a/commands/server.go
+++ b/commands/server.go
@@ -68,5 +68,4 @@ import (
 	"github.com/spf13/fsync"
 	"golang.org/x/sync/errgroup"
-	"golang.org/x/sync/semaphore"
 )
 
@@ -98,9 +97,9 @@ func newHugoBuilder(r *rootCommand, s *serverCommand, onConfigLoaded ...func(rel
 	}
 	return &hugoBuilder{
-		r:              r,
-		s:              s,
-		visitedURLs:    visitedURLs,
-		fullRebuildSem: semaphore.NewWeighted(1),
-		debounce:       debounce.New(4 * time.Second),
+		r:            r,
+		s:            s,
+		visitedURLs:  visitedURLs,
+		fullRebuilds: newFullRebuildScheduler(),
+		debounce:     debounce.New(4 * time.Second),
 		onConfigLoaded: func(reloaded bool) error {
 			for _, wc := range onConfigLoaded {

```

### Newly Added Test Function (`TestFullRebuildSchedulerDoesNotBlock`)
```go
func TestFullRebuildSchedulerDoesNotBlock(t *testing.T) {
	c := qt.New(t)

	var buildLock sync.Mutex
	var count atomic.Int32
	rebuild := func() {
		buildLock.Lock()
		count.Add(1)
		buildLock.Unlock()
	}

	s := newFullRebuildScheduler()

	// The watcher loop holds the build lock while scheduling.
	buildLock.Lock()
	s.schedule(rebuild)
	for s.pending.Load() {
		time.Sleep(time.Millisecond)
	}

	// The first rebuild is now running, waiting for the build lock.
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.schedule(rebuild)
		s.schedule(rebuild) // Coalesced with the previous.
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		c.Fatal("deadlock")
	}
	buildLock.Unlock()

	for s.busy() {
		time.Sleep(time.Millisecond)
	}
	c.Assert(count.Load(), qt.Equals, int32(2))
}
```

## D14 · labstack/echo · `client_ip_security_test.go` · `TestContextRealIPIgnoresUntrustedHeaders`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=1/46 | revert_verdict=FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=1, killed=1, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/context.go b/context.go
index dd5f11c..07b24e0 100644
--- a/context.go
+++ b/context.go
@@ -10,5 +10,4 @@ import (
 	"io"
 	"mime/multipart"
-	"net"
 	"net/http"
 	"net/url"
@@ -41,7 +40,8 @@ type Context interface {
 	Scheme() string
 
-	// RealIP returns the client's network address based on `X-Forwarded-For`
-	// or `X-Real-IP` request header.
-	// The behavior can be configured using `Echo#IPExtractor`.
+	// RealIP returns the client IP from Echo#IPExtractor, or the connection peer
+	// when no extractor is configured. Forwarding headers are ignored by default.
+	// Applications behind proxies must configure an extractor that trusts only
+	// their own proxies to recover individual client addresses.
 	RealIP() string
 
@@ -300,22 +300,6 @@ func (c *context) RealIP() string {
 		return c.echo.IPExtractor(c.request)
 	}
-	// Fall back to legacy behavior
-	if ip := c.request.Header.Get(HeaderXForwardedFor); ip != "" {
-		i := strings.IndexAny(ip, ",")
-		if i > 0 {
-			xffip := strings.TrimSpace(ip[:i])
-			xffip = strings.TrimPrefix(xffip, "[")
-			xffip = strings.TrimSuffix(xffip, "]")
-			return xffip
-		}
-		return ip
-	}
-	if ip := c.request.Header.Get(HeaderXRealIP); ip != "" {
-		ip = strings.TrimPrefix(ip, "[")
-		ip = strings.TrimSuffix(ip, "]")
-		return ip
-	}
-	ra, _, _ := net.SplitHostPort(c.request.RemoteAddr)
-	return ra
+	// Forwarding headers are client-controlled unless a trusted proxy extractor is configured.
+	return extractIP(c.request)
 }
 
diff --git a/echo.go b/echo.go
index 99debe7..6455e8c 100644
--- a/echo.go
+++ b/echo.go
@@ -98,5 +98,8 @@ type Echo struct {
 	Renderer         Renderer
 	Logger           Logger
-	IPExtractor      IPExtractor
+	// IPExtractor defines how Context.RealIP determines the client IP address.
+	// If nil, only the connection peer is used. Applications behind a proxy must
+	// configure a header extractor that trusts only their own proxies.
+	IPExtractor IPExtractor
 	// SchemeExtractor defines the strategy for determining the request scheme (`http` or `https`),
 	// particularly important when behind proxies or load balancers that terminate TLS.
diff --git a/ip.go b/ip.go
index dce51f5..4de5e65 100644
--- a/ip.go
+++ b/ip.go
@@ -25,5 +25,6 @@ In Echo, this can be done by configuring `Echo#IPExtractor` appropriately.
 This guides show you why and how.
 
-> Note: if you don't set `Echo#IPExtractor` explicitly, Echo fallback to legacy behavior, which is not a good choice.
+> Note: if you don't set `Echo#IPExtractor` explicitly, Echo uses the connection peer and ignores forwarding headers.
+> Applications behind proxies must configure a trusted proxy extractor to recover individual client addresses.
 
 Let's start from two questions to know the right direction:
@@ -115,8 +116,8 @@ To control this behavior, use [`TrustOption`](https://godoc.org/github.com/labst
 ## About default behavior
 
-In default behavior, Echo sees all of first XFF header, X-Real-IP header and IP from network layer.
-
-As you might already notice, after reading this article, this is not good.
-Sole reason this is default is just backward compatibility.
+By default, Echo uses the connection peer from req.RemoteAddr and ignores X-Forwarded-For and X-Real-IP.
+This prevents clients from choosing their own identity for rate limiting, access control, or proxy forwarding.
+Behind a proxy, all clients share that proxy's address unless Echo#IPExtractor is configured.
+Configure a header extractor with trust options limited to your own proxies before relying on individual client IPs.
 
 ## Private IP ranges
diff --git a/middleware/proxy.go b/middleware/proxy.go
index a619e9e..5631f99 100644
--- a/middleware/proxy.go
+++ b/middleware/proxy.go
@@ -233,6 +233,7 @@ func (b *roundRobinBalancer) Next(c echo.Context) *ProxyTarget {
 //
 // Proxy middleware forwards the request to upstream server using a configured load balancing technique.
-// The unvalidated Forwarded header is removed. Configure Echo#IPExtractor to
-// validate proxy-supplied client identities before trusting X-Real-IP upstream.
+// The unvalidated Forwarded header is removed. X-Real-IP is overwritten with
+// Context.RealIP(), which uses the connection peer unless Echo#IPExtractor is configured.
+// Configure a trusted proxy extractor when Echo is behind a proxy.
 func Proxy(balancer ProxyBalancer) echo.MiddlewareFunc {
 	c := DefaultProxyConfig
@@ -288,9 +289,7 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 			// Fix header
-			// Basically it's not good practice to unconditionally pass incoming x-real-ip header to upstream.
-			// However, for backward compatibility, legacy behavior is preserved unless you configure Echo#IPExtractor.
-			if req.Header.Get(echo.HeaderXRealIP) == "" || c.Echo().IPExtractor != nil {
-				req.Header.Set(echo.HeaderXRealIP, c.RealIP())
-			}
+			// Derive the upstream identity from the configured extractor or the connection peer.
+			clientIP := c.RealIP()
+			req.Header.Set(echo.HeaderXRealIP, clientIP)
 			// Always overwrite X-Forwarded-Proto. c.Scheme() uses an incoming X-Forwarded-Proto header only when it comes
 			// from a trusted address (see Echo#SchemeExtractor), so clients cannot spoof the scheme seen by the upstream.
@@ -331,5 +330,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 
 				// ReverseProxy validates upgrades and closes both sides when a tunnel ends.
-				proxyHTTP(tgt, c, config).ServeHTTP(res, req)
+				proxyHTTP(tgt, c, config, clientIP).ServeHTTP(res, req)
 
 				err, hasError := c.Get("_error").(error)
@@ -356,5 +355,5 @@ func ProxyWithConfig(config ProxyConfig) echo.MiddlewareFunc {
 const StatusCodeContextCanceled = 499
 
-func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig) http.Handler {
+func proxyHTTP(tgt *ProxyTarget, c echo.Context, config ProxyConfig, clientIP string) http.Handler {
 	// The HTTP transport also handles WebSocket upgrades. Normalize WebSocket
 	// target sche
... [truncated]
```

### Newly Added Test Function (`TestContextRealIPIgnoresUntrustedHeaders`)
```go
func TestContextRealIPIgnoresUntrustedHeaders(t *testing.T) {
	for _, remote := range []struct {
		address string
		want    string
	}{
		{"198.51.100.10:1234", "198.51.100.10"},
		{"[2001:db8::10]:1234", "2001:db8::10"},
		{"198.51.100.10", "198.51.100.10"},
		{"2001:db8::10", "2001:db8::10"},
		{"invalid", ""},
	} {
		t.Run(remote.address, func(t *testing.T) {
			for _, headers := range []http.Header{
				{},
				{HeaderXForwardedFor: {"203.0.113.1"}},
				{HeaderXForwardedFor: {"203.0.113.1, 203.0.113.2", "203.0.113.3"}},
				{HeaderXRealIP: {"203.0.113.1"}},
				{HeaderXRealIP: {"[2001:db8::1]"}},
				{HeaderXForwardedFor: {"invalid"}, HeaderXRealIP: {"203.0.113.1"}},
			} {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.RemoteAddr = remote.address
				req.Header = headers
				assert.Equal(t, remote.want, New().NewContext(req, httptest.NewRecorder()).RealIP())
				assert.Equal(t, remote.want, (&context{request: req}).RealIP())
			}
		})
	}
}
```

## D15 · labstack/echo · `json_test.go` · `TestDefaultJSONCodec_Decode_RejectsTrailingData`
Mechanical signals: flags=['REDUNDANT'] | diff_lines_hit=10/35 | revert_verdict=FAIL_ON_REVERT | kill_class=REDUNDANT (covered_mutants=8, killed=2, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/json.go b/json.go
index a969ccb..d5fc929 100644
--- a/json.go
+++ b/json.go
@@ -5,5 +5,7 @@ package echo
 
 import (
+	"bytes"
 	"encoding/json"
+	"sync"
 )
 
@@ -11,4 +13,15 @@ import (
 type DefaultJSONSerializer struct{}
 
+// jsonBufPool reuses buffers for reading request bodies during JSON
+// deserialization, avoiding the per-request decoder and its internal read
+// buffer that json.NewDecoder allocates.
+var jsonBufPool = sync.Pool{New: newJSONBuf}
+
+func newJSONBuf() any { return new(bytes.Buffer) }
+
+// maxPooledJSONBuf caps the capacity of buffers returned to jsonBufPool so a
+// single large request body cannot pin an oversized buffer in the pool.
+const maxPooledJSONBuf = 1 << 16 // 64 KiB
+
 // Serialize converts an interface into a json and writes it to the response.
 // You can optionally use the indent parameter to produce pretty JSONs.
@@ -22,6 +35,27 @@ func (d DefaultJSONSerializer) Serialize(c *Context, target any, indent string)
 
 // Deserialize reads a JSON from a request body and converts it into an interface.
+//
+// The body is read into a pooled buffer and decoded with json.Unmarshal rather
+// than streaming through json.NewDecoder. This avoids allocating a decoder and
+// its internal read buffer on every request. json.Unmarshal does not retain a
+// reference to the input slice, so the buffer is safe to reuse afterwards.
+//
+// Note: the full request body is read into memory before decoding. As with any
+// JSON parser, decoding untrusted input can allocate large amounts of memory;
+// guard such endpoints with middleware.BodyLimit (or http.MaxBytesReader),
+// which makes the body read here fail fast once the limit is exceeded.
 func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
-	if err := json.NewDecoder(c.Request().Body).Decode(target); err != nil {
+	buf := jsonBufPool.Get().(*bytes.Buffer)
+	buf.Reset()
+	defer func() {
+		// Do not return oversized buffers to the pool — they would pin memory.
+		if buf.Cap() <= maxPooledJSONBuf {
+			jsonBufPool.Put(buf)
+		}
+	}()
+	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+		return ErrBadRequest.Wrap(err)
+	}
+	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}

```

### Newly Added Test Function (`TestDefaultJSONCodec_Decode_RejectsTrailingData`)
```go
func TestDefaultJSONCodec_Decode_RejectsTrailingData(t *testing.T) {
	e := New()
	for _, body := range []string{
		userJSON + `{"id":2,"name":"second"}`, // a second JSON object
		userJSON + ` trailing garbage`,        // trailing non-JSON
		userJSON + `,`,                        // trailing token
	} {
		var u user
		err := deserializeJSON(e, body, &u)
		if assert.Error(t, err, "body %q should be rejected", body) {
			assert.IsType(t, &HTTPError{}, err)
			assert.Equal(t, http.StatusBadRequest, err.(*HTTPError).Code)
		}
	}
}
```

## D16 · labstack/echo · `json_test.go` · `TestDefaultJSONCodec_Decode_PooledBufferConcurrent`
Mechanical signals: flags=['PASS_ON_REVERT', 'REDUNDANT'] | diff_lines_hit=10/35 | revert_verdict=PASS_ON_REVERT | kill_class=REDUNDANT (covered_mutants=8, killed=3, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/json.go b/json.go
index a969ccb..d5fc929 100644
--- a/json.go
+++ b/json.go
@@ -5,5 +5,7 @@ package echo
 
 import (
+	"bytes"
 	"encoding/json"
+	"sync"
 )
 
@@ -11,4 +13,15 @@ import (
 type DefaultJSONSerializer struct{}
 
+// jsonBufPool reuses buffers for reading request bodies during JSON
+// deserialization, avoiding the per-request decoder and its internal read
+// buffer that json.NewDecoder allocates.
+var jsonBufPool = sync.Pool{New: newJSONBuf}
+
+func newJSONBuf() any { return new(bytes.Buffer) }
+
+// maxPooledJSONBuf caps the capacity of buffers returned to jsonBufPool so a
+// single large request body cannot pin an oversized buffer in the pool.
+const maxPooledJSONBuf = 1 << 16 // 64 KiB
+
 // Serialize converts an interface into a json and writes it to the response.
 // You can optionally use the indent parameter to produce pretty JSONs.
@@ -22,6 +35,27 @@ func (d DefaultJSONSerializer) Serialize(c *Context, target any, indent string)
 
 // Deserialize reads a JSON from a request body and converts it into an interface.
+//
+// The body is read into a pooled buffer and decoded with json.Unmarshal rather
+// than streaming through json.NewDecoder. This avoids allocating a decoder and
+// its internal read buffer on every request. json.Unmarshal does not retain a
+// reference to the input slice, so the buffer is safe to reuse afterwards.
+//
+// Note: the full request body is read into memory before decoding. As with any
+// JSON parser, decoding untrusted input can allocate large amounts of memory;
+// guard such endpoints with middleware.BodyLimit (or http.MaxBytesReader),
+// which makes the body read here fail fast once the limit is exceeded.
 func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
-	if err := json.NewDecoder(c.Request().Body).Decode(target); err != nil {
+	buf := jsonBufPool.Get().(*bytes.Buffer)
+	buf.Reset()
+	defer func() {
+		// Do not return oversized buffers to the pool — they would pin memory.
+		if buf.Cap() <= maxPooledJSONBuf {
+			jsonBufPool.Put(buf)
+		}
+	}()
+	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+		return ErrBadRequest.Wrap(err)
+	}
+	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}

```

### Newly Added Test Function (`TestDefaultJSONCodec_Decode_PooledBufferConcurrent`)
```go
func TestDefaultJSONCodec_Decode_PooledBufferConcurrent(t *testing.T) {
	e := New()
	const n = 64
	var wg sync.WaitGroup
	errs := make([]error, n)
	got := make([]user, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := fmt.Sprintf(`{"id":%d,"name":%q}`, i, strings.Repeat("n", i+1))
			errs[i] = deserializeJSON(e, body, &got[i])
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		assert.NoError(t, errs[i])
		assert.Equal(t, user{ID: i, Name: strings.Repeat("n", i+1)}, got[i])
	}
}
```

## D17 · labstack/echo · `bind_test.go` · `TestBindUnsupportedMapValueTypes`
Mechanical signals: flags=['ZERO_KILL'] | diff_lines_hit=10/40 | revert_verdict=NOT_RUN | kill_class=ZERO_KILL (covered_mutants=5, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/bind.go b/bind.go
index 0e5ddd4..87fe1e7 100644
--- a/bind.go
+++ b/bind.go
@@ -33,4 +33,6 @@ type Binder interface {
 type DefaultBinder struct{}
 
+var errUnsupportedBindMapValue = errors.New("binding element must be a map with string, []string or any values")
+
 // BindUnmarshaler is the interface used to wrap the UnmarshalParam method.
 // Types that don't implement this, but do implement encoding.TextUnmarshaler
@@ -79,9 +81,5 @@ func BindBody(c *Context, target any) (err error) {
 	}
 
-	// mediatype is found like `mime.ParseMediaType()` does it
-	base, _, _ := strings.Cut(req.Header.Get(HeaderContentType), ";")
-	mediatype := strings.TrimSpace(base)
-
-	switch mediatype {
+	switch bindBodyMediaType(req) {
 	case MIMEApplicationJSON:
 		if err = c.Echo().JSONSerializer.Deserialize(c, target); err != nil {
@@ -114,4 +112,9 @@ func BindBody(c *Context, target any) (err error) {
 }
 
+func bindBodyMediaType(req *http.Request) string {
+	base, _, _ := strings.Cut(req.Header.Get(HeaderContentType), ";")
+	return strings.TrimSpace(base)
+}
+
 func wrapBindBodyError(err error) error {
 	if StatusCode(err) != 0 {
@@ -133,4 +136,20 @@ func BindHeaders(c *Context, target any) error {
 // step bound values. For single source binding use their own methods BindBody, BindQueryParams, BindPathValues.
 func (b *DefaultBinder) Bind(c *Context, target any) error {
+	if err := bindPathAndQuery(c, target); err != nil {
+		req := c.Request()
+		if !errors.Is(err, errUnsupportedBindMapValue) || req.ContentLength == 0 {
+			return err
+		}
+		// Form bodies use the same map binding rules. Other bodies have their
+		// own decoders, and BindBody handles unsupported media types.
+		switch bindBodyMediaType(req) {
+		case MIMEApplicationForm, MIMEMultipartForm:
+			return err
+		}
+	}
+	return BindBody(c, target)
+}
+
+func bindPathAndQuery(c *Context, target any) error {
 	if err := BindPathValues(c, target); err != nil {
 		return err
@@ -141,9 +160,7 @@ func (b *DefaultBinder) Bind(c *Context, target any) error {
 	method := c.Request().Method
 	if method == http.MethodGet || method == http.MethodDelete || method == http.MethodHead || method == QUERY {
-		if err := BindQueryParams(c, target); err != nil {
-			return err
-		}
+		return BindQueryParams(c, target)
 	}
-	return BindBody(c, target)
+	return nil
 }
 
@@ -231,10 +248,9 @@ func bindData(destination any, data map[string][]string, tag string, dataFiles m
 	// params,query,header,form as these sources produce string values, most of the time slice of strings, actually.
 	if typ.Kind() == reflect.Map && typ.Key().Kind() == reflect.String {
-		k := typ.Elem().Kind()
-		isElemInterface := k == reflect.Interface
-		isElemString := k == reflect.String
-		isElemSliceOfStrings := k == reflect.Slice && typ.Elem().Elem().Kind() == reflect.String
-		if !isElemSliceOfStrings && !isElemString && !isElemInterface {
-			return nil
+		keyType, elemType := typ.Key(), typ.Elem()
+		stringType := reflect.TypeFor[string]()
+		bindsSlice := elemType.Kind() == reflect.Slice && reflect.TypeFor[[]string]().AssignableTo(elemType)
+		if !bindsSlice && !stringType.AssignableTo(elemType) {
+			return errUnsupportedBindMapValue
 		}
 		if val.IsNil() {
@@ -244,15 +260,16 @@ func bindData(destination any, data map[string][]string, tag string, dataFiles m
 			// A scalar destination needs a value. Slice destinations can retain
 			// empty slices, which is their existing binding behavior.
-			if len(v) == 0 && !isElemSliceOfStrings {
+			if len(v) == 0 && !bindsSlice {
 				continue
 			}
-			if isElemString {
-				val.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(v[0]))
-			} else if isElemInterface {
-				// To maintain backward compatibility, we always bind to the first string value
-				// and not the slice of strings when dealing with map[string]any{}
-				val.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(v[0]))
+			key := reflect.ValueOf(k)
+			if keyType != stringType {
+				key = key.Convert(keyType)
+			}
+			if bindsSlice {
+				val.SetMapIndex(key, reflect.ValueOf(v))
 			} else {
-				val.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(v))
+				// map[string]any also receives only the first value.
+				val.SetMapIndex(key, reflect.ValueOf(v[0]))
 			}
 		}

```

### Newly Added Test Function (`TestBindUnsupportedMapValueTypes`)
```go
func TestBindUnsupportedMapValueTypes(t *testing.T) {
	e := New()
	tests := []struct {
		name string
		bind func(*Context, any) error
	}{
		{"path", BindPathValues},
		{"query", BindQueryParams},
		{"header", BindHeaders},
		{"form", BindBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/?count=3", strings.NewReader("count=3"))
			req.Header.Set(HeaderContentType, MIMEApplicationForm)
			req.Header.Set("X-Count", "3")
			c := e.NewContext(req, httptest.NewRecorder())
			c.SetPathValues(PathValues{{Name: "count", Value: "3"}})
			var dest map[string]int
			err := tt.bind(c, &dest)
			assert.ErrorContains(t, err, "map with string, []string or any values")
			assert.Equal(t, http.StatusBadRequest, StatusCode(err))
			assert.Nil(t, dest)
		})
	}
}
```

## D18 · d2lang/d2 · `d2renderers/d2svg/tooltip_focus_test.go` · `TestTooltipFocusBoxStaysInViewport`
Mechanical signals: flags=['ZERO_KILL'] | diff_lines_hit=150/248 | revert_verdict=COMPILE_FAIL_ON_REVERT | kill_class=ZERO_KILL (covered_mutants=3, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/d2renderers/d2svg/d2svg.go b/d2renderers/d2svg/d2svg.go
index 3b59a2dcd..ba153a414 100644
--- a/d2renderers/d2svg/d2svg.go
+++ b/d2renderers/d2svg/d2svg.go
@@ -26,4 +26,5 @@ import (
 	"github.com/alecthomas/chroma/v2"
 	"github.com/alecthomas/chroma/v2/lexers"
+	"github.com/rivo/uniseg"
 
 	"github.com/d2lang/d2/d2ast"
@@ -2365,4 +2366,7 @@ func addAppendixItems(writer io.Writer, diagramHash string, targetShape *d2targe
 				fmt.Sprintf(svgassets.TooltipIcon, diagramHash, svg.SVGID(targetShape.ID)),
 			)
+			if err := addFocusTooltip(targetShape, x, y, markdown); err != nil {
+				return err
+			}
 		}
 	}
@@ -2475,4 +2479,220 @@ func renderTooltipTail(tailDirection string, tailX, tailY float64, inlineTheme *
 }
 
+// Keep the overlay in the same viewport and at the same offset as the icon.
+func addFocusTooltip(targetShape *d2target.Shape, iconX, iconY int, markdown *markdownRenderer) error {
+	box, err := renderFocusTooltip(targetShape, iconX, iconY, markdown)
+	if err != nil {
+		return err
+	}
+	tip := focusTip{
+		label: targetShape.Tooltip,
+		box:   box,
+		iconX: iconX,
+		iconY: iconY,
+	}
+	var open strings.Builder
+	if c := targetShape.MotionClip; c != nil {
+		openMotionViewport(&open, c)
+		tip.close = "</svg>" + tip.close
+	}
+	if p := targetShape.MotionOffset; p != nil && (p.X != 0 || p.Y != 0) {
+		open.WriteString(svg.OpenElement("g", motionTranslation(p)))
+		tip.close = "</g>" + tip.close
+	}
+	if targetShape.Opacity != 1 {
+		open.WriteString(svg.OpenElement("g", svg.Attr("opacity", svg.FormatFloat(targetShape.Opacity))))
+		tip.close = "</g>" + tip.close
+	}
+	tip.open = open.String()
+	markdown.focusTips = append(markdown.focusTips, tip)
+	return nil
+}
+
+type focusTip struct {
+	label, box   string
+	open, close  string
+	iconX, iconY int
+}
+
+// Put all the transparent focus targets below all the boxes. A tap on
+// a visible box can never hit an icon underneath it, even if that icon
+// was drawn later. No pairwise hit testing is needed.
+func writeFocusTooltips(w io.Writer, tips []focusTip) {
+	if len(tips) == 0 {
+		return
+	}
+	fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "focus-tooltips")))
+	for _, tip := range tips {
+		fmt.Fprint(w, svg.OpenElement("g",
+			svg.Attr("class", "tooltip-trigger"),
+			svg.Attr("tabindex", "0"),
+			svg.Attr("role", "button"),
+			svg.Attr("aria-label", tip.label),
+		))
+		fmt.Fprint(w, "<title>"+svg.EscapeText(tip.label)+"</title>")
+		fmt.Fprint(w, tip.open, svg.EmptyElement("circle",
+			svg.IntAttr("cx", tip.iconX),
+			svg.IntAttr("cy", tip.iconY),
+			svg.IntAttr("r", appendixIconRadius),
+			svg.Attr("fill", "transparent"),
+		), tip.close, svg.CloseElement("g"))
+	}
+	fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "tooltip-boxes"), svg.Attr("aria-hidden", "true")))
+	for _, tip := range tips {
+		// Hide the box even when a host strips the stylesheet.
+		fmt.Fprint(w, svg.OpenElement("g", svg.Attr("class", "focus-tooltip"), svg.Attr("display", "none")),
+			tip.open, tip.box, tip.close, svg.CloseElement("g"))
+	}
+	fmt.Fprint(w, svg.CloseElement("g"), svg.CloseElement("g"))
+}
+
+// tooltipArea is a rectangle in diagram coordinates.
+type tooltipArea struct {
+	left, top, right, bottom float64
+}
+
+// focusTooltipGap separates a focus tooltip from its icon.
+const focusTooltipGap = 6
+
+// renderFocusTooltip renders the box shown while a tooltip icon has focus. It
+// sits below the icon, or above it if there is no room below, and is kept
+// inside the diagram's viewport. Like the hover <title>, it shows the tooltip
+// as plain text in the system font, one line per line of the tooltip. Each
+// line is fitted to its measured width, so the box fits without embedding
+// another font face.
+func renderFocusTooltip(targetShape *d2target.Shape, iconX, iconY int, markdown *markdownRenderer) (string, error) {
+	if err := markdown.ensureRuler(); err != nil {
+		return "", err
+	}
+	fontSize := d2fonts.FONT_SIZE_M
+	family := d2fonts.SourceSansPro
+	if markdown.fontFamily != nil {
+		family = *markdown.fontFamily
+	}
+	font := family.Font(fontSize, d2fonts.FONT_STYLE_REGULAR)
+	measure := func(s string) int {
+		width, _ := markdown.ruler.Measure(font, s)
+		return width
+	}
+	_, lineHeight := markdown.ruler.Measure(font, "Mg")
+	lineHeight = max(lineHeight, fontSize)
+	const padding = 10
+	maxWidth, maxLines := math.MaxInt, math.MaxInt
+	padY := padding
+	if area := markdown.tooltipArea; area != nil {
+		maxWidth = max(1, int(area.right-area.left)-2*padding)
+		height := int(area.bottom - area.top)
+		padY = min(padding, max(0, (height-lineHeight)/2))
+		maxLines = max(1, (height-2*padY)/lineHeight)
+	}
+	lines := wrapTooltipLines(targetShape.Tooltip, maxWidth, maxLines, measure)
+	textWidth := 0
+	for _, line := range lines {
+		textWidth = max(textWidth, min(maxWidth, measure(line)))
+	}
+	tooltipWidth := float64(textWidth + 2*padding)
+	tooltipHeight := float64(lineHeight*len(lines) + 2*padY)
+	x := float64(iconX) - tooltipWidth/2
+	y := float64(iconY + appendixIconRadius + focusTooltipGap)
+	if area := markdown.tooltipArea; area != nil {
+		if y+tooltipHeight > area.bottom {
+			y = float64(iconY-appendixIconRadius-focusTooltipGap) - tooltipHeight
+		}
+		// Prefer the top-left corner when the box is larger than the area.
+		x = math.Max(area.left, math.Min(x, area.right-tooltipWidth))
+		y = math.Max(area.top, math.Min(y, area.bottom-tooltipHeight))
+	}
+
+	tooltipBox := svgtheme.NewThemableElement("rect", markdown.inlineTheme)
+	tooltipBox.X = x
+	tooltipBox.Y = y
+	tooltipBox.Width = tooltipWidth
+	tooltipBox.Height = tooltipHeight
+	tooltipBox.Rx = 4
+	tooltipBox.Ry = 4
+	tooltipBox.Fill = color.N7
+	tooltipBox.Stroke = color.N5
+	tooltipBox.AddAttributes(svg.IntAttr("stroke-width", 1))
+
+	var out strings.Builder
+	out.WriteString(tooltipBox.Render())
+	for i, line := range lines {
+		text := svgtheme.NewThemableElement("text", markdown.inlineTheme)
+		text.X = x + padding
+		// Tex
... [truncated]
```

### Newly Added Test Function (`TestTooltipFocusBoxStaysInViewport`)
```go
func TestTooltipFocusBoxStaysInViewport(t *testing.T) {
	t.Parallel()

	wide := strings.Repeat("a long tooltip that is wider than the diagram ", 3)
	tall := strings.Repeat("line\\n", 12) + "line"
	for _, tc := range []struct {
		name    string
		tooltip string
		above   bool
	}{
		{"wide", wide, false},
		{"tall", tall, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, doc := renderTooltipSVG(t, "a -> b -> c\nc.tooltip: \""+tc.tooltip+"\"")

			viewBox, _ := doc.Find("svg.d2-svg").First().Attr("viewBox")
			var vb [4]float64
			for i, field := range strings.Fields(viewBox) {
				f, err := strconv.ParseFloat(field, 64)
				assert.Success(t, err)
				vb[i] = f
			}
			rect := doc.Find("g.focus-tooltip rect").First()
			x, y := floatAttr(t, rect, "x"), floatAttr(t, rect, "y")
			w, h := floatAttr(t, rect, "width"), floatAttr(t, rect, "height")
			if x < vb[0] || x+w > vb[0]+vb[2] {
				t.Fatalf("box x %v..%v is outside the viewport %v..%v", x, x+w, vb[0], vb[0]+vb[2])
			}
			if y < vb[1] || y+h > vb[1]+vb[3] {
				t.Fatalf("box y %v..%v is outside the viewport %v..%v", y, y+h, vb[1], vb[1]+vb[3])
			}

			icon := doc.Find("g.tooltip-trigger").First()
			iconTop := floatAttr(t, icon.Find("circle"), "cy") - float64(d2target.AppendixIconRadius)
			iconBottom := iconTop + 2*float64(d2target.AppendixIconRadius)
			if tc.above && y+h > iconTop {
				t.Fatalf("box (bottom %v) should sit above the icon (top %v)", y+h, iconTop)
			}
			if !tc.above && y < iconBottom {
				t.Fatalf("box (top %v) should sit below the icon (bottom %v)", y, iconBottom)
			}
			if tc.name == "wide" && doc.Find("g.focus-tooltip text").Length() < 2 {
				t.Fatal("a tooltip wider than the diagram should wrap")
			}
		})
	}
}
```

## D19 · labstack/echo · `json_test.go` · `TestDefaultJSONCodec_Decode_PooledBufferReuse`
Mechanical signals: flags=['PASS_ON_REVERT', 'REDUNDANT'] | diff_lines_hit=10/35 | revert_verdict=PASS_ON_REVERT | kill_class=REDUNDANT (covered_mutants=8, killed=3, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/json.go b/json.go
index a969ccb..d5fc929 100644
--- a/json.go
+++ b/json.go
@@ -5,5 +5,7 @@ package echo
 
 import (
+	"bytes"
 	"encoding/json"
+	"sync"
 )
 
@@ -11,4 +13,15 @@ import (
 type DefaultJSONSerializer struct{}
 
+// jsonBufPool reuses buffers for reading request bodies during JSON
+// deserialization, avoiding the per-request decoder and its internal read
+// buffer that json.NewDecoder allocates.
+var jsonBufPool = sync.Pool{New: newJSONBuf}
+
+func newJSONBuf() any { return new(bytes.Buffer) }
+
+// maxPooledJSONBuf caps the capacity of buffers returned to jsonBufPool so a
+// single large request body cannot pin an oversized buffer in the pool.
+const maxPooledJSONBuf = 1 << 16 // 64 KiB
+
 // Serialize converts an interface into a json and writes it to the response.
 // You can optionally use the indent parameter to produce pretty JSONs.
@@ -22,6 +35,27 @@ func (d DefaultJSONSerializer) Serialize(c *Context, target any, indent string)
 
 // Deserialize reads a JSON from a request body and converts it into an interface.
+//
+// The body is read into a pooled buffer and decoded with json.Unmarshal rather
+// than streaming through json.NewDecoder. This avoids allocating a decoder and
+// its internal read buffer on every request. json.Unmarshal does not retain a
+// reference to the input slice, so the buffer is safe to reuse afterwards.
+//
+// Note: the full request body is read into memory before decoding. As with any
+// JSON parser, decoding untrusted input can allocate large amounts of memory;
+// guard such endpoints with middleware.BodyLimit (or http.MaxBytesReader),
+// which makes the body read here fail fast once the limit is exceeded.
 func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
-	if err := json.NewDecoder(c.Request().Body).Decode(target); err != nil {
+	buf := jsonBufPool.Get().(*bytes.Buffer)
+	buf.Reset()
+	defer func() {
+		// Do not return oversized buffers to the pool — they would pin memory.
+		if buf.Cap() <= maxPooledJSONBuf {
+			jsonBufPool.Put(buf)
+		}
+	}()
+	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+		return ErrBadRequest.Wrap(err)
+	}
+	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}

```

### Newly Added Test Function (`TestDefaultJSONCodec_Decode_PooledBufferReuse`)
```go
func TestDefaultJSONCodec_Decode_PooledBufferReuse(t *testing.T) {
	e := New()
	for i := 0; i < 50; i++ {
		longName := strings.Repeat("x", 1000+i)
		var long user
		err := deserializeJSON(e, fmt.Sprintf(`{"id":%d,"name":%q}`, i, longName), &long)
		assert.NoError(t, err)
		assert.Equal(t, user{ID: i, Name: longName}, long)

		var short user
		err = deserializeJSON(e, `{"id":7,"name":"a"}`, &short)
		assert.NoError(t, err)
		assert.Equal(t, user{ID: 7, Name: "a"}, short)
	}
}
```

## D20 · labstack/echo · `json_test.go` · `TestDefaultJSONCodec_Decode_BodyReadError`
Mechanical signals: flags=['PASS_ON_REVERT'] | diff_lines_hit=11/35 | revert_verdict=PASS_ON_REVERT | kill_class=SOLE_KILLER (covered_mutants=5, killed=1, sole_killed=1)

### PR Production Code Diff
```diff
diff --git a/json.go b/json.go
index a969ccb..d5fc929 100644
--- a/json.go
+++ b/json.go
@@ -5,5 +5,7 @@ package echo
 
 import (
+	"bytes"
 	"encoding/json"
+	"sync"
 )
 
@@ -11,4 +13,15 @@ import (
 type DefaultJSONSerializer struct{}
 
+// jsonBufPool reuses buffers for reading request bodies during JSON
+// deserialization, avoiding the per-request decoder and its internal read
+// buffer that json.NewDecoder allocates.
+var jsonBufPool = sync.Pool{New: newJSONBuf}
+
+func newJSONBuf() any { return new(bytes.Buffer) }
+
+// maxPooledJSONBuf caps the capacity of buffers returned to jsonBufPool so a
+// single large request body cannot pin an oversized buffer in the pool.
+const maxPooledJSONBuf = 1 << 16 // 64 KiB
+
 // Serialize converts an interface into a json and writes it to the response.
 // You can optionally use the indent parameter to produce pretty JSONs.
@@ -22,6 +35,27 @@ func (d DefaultJSONSerializer) Serialize(c *Context, target any, indent string)
 
 // Deserialize reads a JSON from a request body and converts it into an interface.
+//
+// The body is read into a pooled buffer and decoded with json.Unmarshal rather
+// than streaming through json.NewDecoder. This avoids allocating a decoder and
+// its internal read buffer on every request. json.Unmarshal does not retain a
+// reference to the input slice, so the buffer is safe to reuse afterwards.
+//
+// Note: the full request body is read into memory before decoding. As with any
+// JSON parser, decoding untrusted input can allocate large amounts of memory;
+// guard such endpoints with middleware.BodyLimit (or http.MaxBytesReader),
+// which makes the body read here fail fast once the limit is exceeded.
 func (d DefaultJSONSerializer) Deserialize(c *Context, target any) error {
-	if err := json.NewDecoder(c.Request().Body).Decode(target); err != nil {
+	buf := jsonBufPool.Get().(*bytes.Buffer)
+	buf.Reset()
+	defer func() {
+		// Do not return oversized buffers to the pool — they would pin memory.
+		if buf.Cap() <= maxPooledJSONBuf {
+			jsonBufPool.Put(buf)
+		}
+	}()
+	if _, err := buf.ReadFrom(c.Request().Body); err != nil {
+		return ErrBadRequest.Wrap(err)
+	}
+	if err := json.Unmarshal(buf.Bytes(), target); err != nil {
 		return ErrBadRequest.Wrap(err)
 	}

```

### Newly Added Test Function (`TestDefaultJSONCodec_Decode_BodyReadError`)
```go
func TestDefaultJSONCodec_Decode_BodyReadError(t *testing.T) {
	e := New()
	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Body = errReader{}
	c := e.NewContext(req, httptest.NewRecorder())

	var u user
	err := DefaultJSONSerializer{}.Deserialize(c, &u)
	if assert.Error(t, err) {
		assert.IsType(t, &HTTPError{}, err)
		assert.Equal(t, http.StatusBadRequest, err.(*HTTPError).Code)
	}
}
```

## D21 · XTLS/Xray-core · `transport/internet/system_dialer_darwin_test.go` · `TestAvoidDarwinTunUDPPort`
Mechanical signals: flags=['ZERO_KILL'] | diff_lines_hit=9/24 | revert_verdict=COMPILE_FAIL_ON_REVERT | kill_class=ZERO_KILL (covered_mutants=2, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/transport/internet/system_dialer.go b/transport/internet/system_dialer.go
index 8467f48..eb9aba3 100644
--- a/transport/internet/system_dialer.go
+++ b/transport/internet/system_dialer.go
@@ -13,4 +13,5 @@ import (
 	"github.com/xtls/xray-core/common/errors"
 	"github.com/xtls/xray-core/common/net"
+	"github.com/xtls/xray-core/common/session"
 )
 
@@ -105,4 +106,9 @@ func (d *DefaultSystemDialer) Dial(ctx context.Context, src net.Address, dest ne
 			packetConn, err = lc.ListenPacket(ctx, network, srcAddr.String())
 		}
+		if err == nil && runtime.GOOS == "darwin" {
+			packetConn, err = avoidDarwinTunUDPPort(ctx, packetConn, func() (net.PacketConn, error) {
+				return lc.ListenPacket(ctx, srcAddr.Network(), srcAddr.String())
+			})
+		}
 		if err != nil {
 			return nil, err
@@ -176,4 +182,22 @@ func (d *DefaultSystemDialer) DestIpAddress() net.IP {
 }
 
+// avoidDarwinTunUDPPort rebinds once if a wildcard outbound UDP socket on
+// Darwin landed on the TUN flow's own source port. Keeping the first socket
+// open during the retry forces the kernel to pick a different port so late
+// utun replies cannot loop back into this socket after the local app closes.
+func avoidDarwinTunUDPPort(ctx context.Context, packetConn net.PacketConn, rebind func() (net.PacketConn, error)) (net.PacketConn, error) {
+	inbound := session.InboundFromContext(ctx)
+	if inbound == nil || inbound.Name != "tun" || inbound.Source.Network != net.Network_UDP || inbound.Source.Port == 0 {
+		return packetConn, nil
+	}
+	addr, ok := packetConn.LocalAddr().(*net.UDPAddr)
+	if !ok || !addr.IP.IsUnspecified() || addr.Port != int(inbound.Source.Port) {
+		return packetConn, nil
+	}
+	next, err := rebind()
+	packetConn.Close()
+	return next, err
+}
+
 type SystemDialerAdapter interface {
 	Dial(network string, address string) (net.Conn, error)

```

### Newly Added Test Function (`TestAvoidDarwinTunUDPPort`)
```go
func TestAvoidDarwinTunUDPPort(t *testing.T) {
	var lc net.ListenConfig

	for _, addr := range []string{"0.0.0.0:0", "[::]:0"} {
		first, err := lc.ListenPacket(context.Background(), "udp", addr)
		if err != nil {
			t.Fatalf("ListenPacket(%s): %v", addr, err)
		}
		firstPort := first.LocalAddr().(*net.UDPAddr).Port

		ctx := session.ContextWithInbound(context.Background(), &session.Inbound{
			Name:   "tun",
			Source: net.UDPDestination(net.ParseAddress("169.254.10.1"), net.Port(firstPort)),
		})
		got, err := avoidDarwinTunUDPPort(ctx, first, func() (net.PacketConn, error) {
			return lc.ListenPacket(context.Background(), "udp", addr)
		})
		if err != nil {
			t.Fatalf("avoidDarwinTunUDPPort(%s): %v", addr, err)
		}
		defer got.Close()

		if gotPort := got.LocalAddr().(*net.UDPAddr).Port; gotPort == firstPort {
			t.Fatalf("%s: expected rebound port != %d, got %d", addr, firstPort, gotPort)
		}
		if err := first.Close(); err == nil {
			t.Fatalf("%s: expected colliding socket to be closed", addr)
		}
	}

	// Non-TUN inbound should not rebind.
	conn, err := lc.ListenPacket(context.Background(), "udp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	ctx := session.ContextWithInbound(context.Background(), &session.Inbound{
		Name:   "socks",
		Source: net.UDPDestination(net.ParseAddress("127.0.0.1"), net.Port(port)),
	})
	got, err := avoidDarwinTunUDPPort(ctx, conn, func() (net.PacketConn, error) {
		t.Fatal("unexpected rebind for non-TUN inbound")
		return nil, nil
	})
	if err != nil || got != conn {
		t.Fatalf("got (%v, %v), want original conn", got, err)
	}
}
```

## D22 · XTLS/Xray-core · `transport/internet/xdrive/local_windows_test.go` · `TestLocalSharingViolation`
Mechanical signals: flags=['ZERO_DIFF_HIT'] | diff_lines_hit=0/43 | revert_verdict=NOT_RUN | kill_class=NO_MUTANT_ON_COVERED_LINES (covered_mutants=0, killed=0, sole_killed=0)

### PR Production Code Diff
```diff
diff --git a/transport/internet/xdrive/local.go b/transport/internet/xdrive/local.go
index 28757a1..6527600 100644
--- a/transport/internet/xdrive/local.go
+++ b/transport/internet/xdrive/local.go
@@ -73,5 +73,5 @@ func (s *localStorage) Get(ctx context.Context, name string) ([]byte, error) {
 		return nil, err
 	}
-	data, err := os.ReadFile(full)
+	data, err := readFile(ctx, full)
 	if err != nil {
 		if os.IsNotExist(err) {
diff --git a/transport/internet/xdrive/local_other.go b/transport/internet/xdrive/local_other.go
new file mode 100644
index 0000000..2b0017f
--- /dev/null
+++ b/transport/internet/xdrive/local_other.go
@@ -0,0 +1,12 @@
+//go:build !windows
+
+package xdrive
+
+import (
+	"context"
+	"os"
+)
+
+func readFile(_ context.Context, name string) ([]byte, error) {
+	return os.ReadFile(name)
+}
diff --git a/transport/internet/xdrive/local_windows.go b/transport/internet/xdrive/local_windows.go
new file mode 100644
index 0000000..34fc569
--- /dev/null
+++ b/transport/internet/xdrive/local_windows.go
@@ -0,0 +1,30 @@
+package xdrive
+
+import (
+	"context"
+	"errors"
+	"os"
+	"time"
+
+	"golang.org/x/sys/windows"
+)
+
+// readFile retries os.ReadFile for up to 2 seconds on sharing violations:
+// os.Rename (MoveFileEx) in Put holds the file with DELETE access, which
+// os.ReadFile does not share, until a moment after its new name appears in List
+func readFile(ctx context.Context, name string) ([]byte, error) {
+	deadline := time.Now().Add(2 * time.Second)
+	delay := time.Millisecond
+	for {
+		data, err := os.ReadFile(name)
+		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || time.Now().Add(delay).After(deadline) {
+			return data, err
+		}
+		select {
+		case <-ctx.Done():
+			return nil, err
+		case <-time.After(delay):
+		}
+		delay = min(2*delay, 100*time.Millisecond)
+	}
+}

```

### Newly Added Test Function (`TestLocalSharingViolation`)
```go
func TestLocalSharingViolation(t *testing.T) {
	storage, err := newLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("newLocalStorage: %v", err)
	}
	const name = "streams/session/c2s/000000000.seg"
	if err := storage.Put(context.Background(), name, []byte("segment")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	full, err := storage.resolve(name)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	path, err := windows.UTF16PtrFromString(full)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}

	// os.Rename holds the file like this until a moment after its new name
	// appears
	handle, err := windows.CreateFile(path, windows.DELETE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	var once sync.Once
	release := func() { once.Do(func() { windows.CloseHandle(handle) }) }
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := storage.Get(ctx, name); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("Get returned %v while the file is held, want a sharing violation", err)
	}

	time.AfterFunc(100*time.Millisecond, release)
	data, err := storage.Get(context.Background(), name)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(data) != "segment" {
		t.Fatalf("Get returned %q, want %q", data, "segment")
	}
}
```
