# Blind Mutation Evaluation Pool (Anonymized Unified Diffs Only)

## M01 | repo: `cobra` | `command.go:1144`
```diff
--- a/command.go
+++ b/command.go
@@ -1142,5 +1142,5 @@
 	// We have to pass global context to children command
 	// if context is present on the parent command.
-	if cmd.ctx == nil {
+	if c.ctx != nil {
 		cmd.ctx = c.ctx
 	}
```

## M02 | repo: `golang-lru` | `expirable/expirable_lru.go:69`
```diff
--- a/expirable/expirable_lru.go
+++ b/expirable/expirable_lru.go
@@ -67,5 +67,5 @@
 // Delete expired entries every 1/100th of ttl value. Goroutine which deletes expired entries runs indefinitely.
 func NewLRU[K comparable, V any](size int, onEvict EvictCallback[K, V], ttl time.Duration) *LRU[K, V] {
-	if size < 0 {
+	if size <= 0 {
 		size = 0
 	}
```

## M03 | repo: `cobra` | `command.go:574`
```diff
--- a/command.go
+++ b/command.go
@@ -572,5 +572,5 @@
 // CommandPathPadding return padding for the command path.
 func (c *Command) CommandPathPadding() int {
-	if c.parent == nil || minCommandPathPadding > c.parent.commandsMaxCommandPathLen {
+	if c.parent != nil || minCommandPathPadding > c.parent.commandsMaxCommandPathLen {
 		return minCommandPathPadding
 	}
```

## M04 | repo: `cobra` | `command.go:1015`
```diff
--- a/command.go
+++ b/command.go
@@ -1014,5 +1014,5 @@
 	if c.RunE != nil {
 		if err := c.RunE(c, argWoFlags); err != nil {
-			return err
+			return nil
 		}
 	} else {
```

## M05 | repo: `cobra` | `command.go:1424`
```diff
--- a/command.go
+++ b/command.go
@@ -1422,5 +1422,5 @@
 		}
 		commandPathLen := len(command.CommandPath())
-		if commandPathLen > c.commandsMaxCommandPathLen {
+		if commandPathLen <= c.commandsMaxCommandPathLen {
 			c.commandsMaxCommandPathLen = commandPathLen
 		}
```

## M06 | repo: `golang-lru` | `expirable/expirable_lru.go:52`
```diff
--- a/expirable/expirable_lru.go
+++ b/expirable/expirable_lru.go
@@ -50,5 +50,5 @@
 
 // noEvictionTTL - very long ttl to prevent eviction
-const noEvictionTTL = time.Hour * 24 * 365 * 10
+const noEvictionTTL = time.Hour / 24 * 365 * 10
 
 // because of uint8 usage for nextCleanupBucket, should not exceed 256.
```

## M07 | repo: `golang-lru` | `simplelru/lru.go:25`
```diff
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -23,5 +23,5 @@
 // NewLRU constructs an LRU of the given size
 func NewLRU[K comparable, V any](size int, onEvict EvictCallback[K, V]) (*LRU[K, V], error) {
-	if size <= 0 {
+	if size < 0 {
 		return nil, errors.New("must provide a positive size")
 	}
```

## M08 | repo: `golang-lru` | `lru.go:153`
```diff
--- a/lru.go
+++ b/lru.go
@@ -151,5 +151,5 @@
 	if ok {
 		c.lock.Unlock()
-		return previous, true, false
+		return value, true, false
 	}
 	evicted = c.lru.Add(key, value)
```

## M09 | repo: `uuid` | `version7.go:96`
```diff
--- a/version7.go
+++ b/version7.go
@@ -94,5 +94,5 @@
 	// Sequence number is between 0 and 3906 (nanoPerMilli>>8)
 	seq = (nano - milli*nanoPerMilli) >> 8
-	now := milli<<12 + seq
+	now := milli<<12 - seq
 	if now <= lastV7time {
 		now = lastV7time + 1
```

## M10 | repo: `cobra` | `command.go:1197`
```diff
--- a/command.go
+++ b/command.go
@@ -1195,5 +1195,5 @@
 	})
 
-	if len(missingFlagNames) > 0 {
+	if len(missingFlagNames) > 1 {
 		return fmt.Errorf(`required flag(s) "%s" not set`, strings.Join(missingFlagNames, `", "`))
 	}
```

## M11 | repo: `cobra` | `doc/util.go:42`
```diff
--- a/doc/util.go
+++ b/doc/util.go
@@ -40,5 +40,5 @@
 // that do not contain \n.
 func forceMultiLine(s string) string {
-	if len(s) > 60 && !strings.Contains(s, "\n") {
+	if len(s) <= 60 && !strings.Contains(s, "\n") {
 		s += "\n"
 	}
```

## M12 | repo: `cobra` | `doc/rest_docs.go:163`
```diff
--- a/doc/rest_docs.go
+++ b/doc/rest_docs.go
@@ -161,5 +161,5 @@
 	defer f.Close()
 
-	if _, err := io.WriteString(f, filePrepender(filename)); err != nil {
+	if _, err := io.WriteString(f, filePrepender(filename)); err == nil {
 		return err
 	}
```

## M13 | repo: `golang-lru` | `lru.go:190`
```diff
--- a/lru.go
+++ b/lru.go
@@ -188,5 +188,5 @@
 	c.lock.Lock()
 	evicted = c.lru.Resize(size)
-	if c.onEvictedCB != nil && evicted > 0 {
+	if c.onEvictedCB != nil || evicted > 0 {
 		ks, vs = c.evictedKeys, c.evictedVals
 		c.initEvictBuffers()
```

## M14 | repo: `golang-lru` | `simplelru/lru.go:53`
```diff
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -52,5 +52,4 @@
 	if ent, ok := c.items[key]; ok {
 		c.evictList.MoveToFront(ent)
-		ent.Value = value
 		return false
 	}
```

## M15 | repo: `cobra` | `doc/rest_docs.go:166`
```diff
--- a/doc/rest_docs.go
+++ b/doc/rest_docs.go
@@ -164,5 +164,5 @@
 		return err
 	}
-	if err := GenReSTCustom(cmd, f, linkHandler); err != nil {
+	if err := GenReSTCustom(cmd, f, linkHandler); err == nil {
 		return err
 	}
```

## M16 | repo: `cobra` | `command.go:1165`
```diff
--- a/command.go
+++ b/command.go
@@ -1163,5 +1163,5 @@
 		// If root command has SilenceUsage flagged,
 		// all subcommands should respect it
-		if !cmd.SilenceUsage && !c.SilenceUsage {
+		if !cmd.SilenceUsage || !c.SilenceUsage {
 			c.Println(cmd.UsageString())
 		}
```

## M17 | repo: `uuid` | `uuid.go:237`
```diff
--- a/uuid.go
+++ b/uuid.go
@@ -235,5 +235,5 @@
 	// UUID enclosed in braces
 	case 36 + 2:
-		if s[0] != '{' || s[len(s)-1] != '}' {
+		if s[0] != '{' && s[len(s)-1] != '}' {
 			return ErrInvalidBracketedFormat
 		}
```

## M18 | repo: `golang-lru` | `lru.go:64`
```diff
--- a/lru.go
+++ b/lru.go
@@ -62,5 +62,5 @@
 	c.lock.Lock()
 	c.lru.Purge()
-	if c.onEvictedCB != nil && len(c.evictedKeys) > 0 {
+	if c.onEvictedCB != nil && len(c.evictedKeys) <= 0 {
 		ks, vs = c.evictedKeys, c.evictedVals
 		c.initEvictBuffers()
```

## M19 | repo: `cobra` | `command.go:1721`
```diff
--- a/command.go
+++ b/command.go
@@ -1719,5 +1719,5 @@
 	if c.lflags == nil {
 		c.lflags = flag.NewFlagSet(c.DisplayName(), flag.ContinueOnError)
-		if c.flagErrorBuf == nil {
+		if c.flagErrorBuf != nil {
 			c.flagErrorBuf = new(bytes.Buffer)
 		}
```

## M20 | repo: `cobra` | `command.go:1354`
```diff
--- a/command.go
+++ b/command.go
@@ -1352,5 +1352,5 @@
 		}
 		commandPathLen := len(x.CommandPath())
-		if commandPathLen > c.commandsMaxCommandPathLen {
+		if commandPathLen >= c.commandsMaxCommandPathLen {
 			c.commandsMaxCommandPathLen = commandPathLen
 		}
```

## M21 | repo: `golang-lru` | `lru.go:178`
```diff
--- a/lru.go
+++ b/lru.go
@@ -176,5 +176,5 @@
 	}
 	c.lock.Unlock()
-	if c.onEvictedCB != nil && present {
+	if c.onEvictedCB != nil || present {
 		c.onEvictedCB(k, v)
 	}
```

## M22 | repo: `golang-lru` | `lru.go:64`
```diff
--- a/lru.go
+++ b/lru.go
@@ -62,5 +62,5 @@
 	c.lock.Lock()
 	c.lru.Purge()
-	if c.onEvictedCB != nil && len(c.evictedKeys) > 0 {
+	if c.onEvictedCB != nil || len(c.evictedKeys) > 0 {
 		ks, vs = c.evictedKeys, c.evictedVals
 		c.initEvictBuffers()
```

## M23 | repo: `cobra` | `args.go:119`
```diff
--- a/args.go
+++ b/args.go
@@ -117,5 +117,5 @@
 func RangeArgs(min int, max int) PositionalArgs {
 	return func(cmd *Command, args []string) error {
-		if len(args) < min || len(args) > max {
+		if len(args) < min || len(args) >= max {
 			return fmt.Errorf("accepts between %d and %d arg(s), received %d", min, max, len(args))
 		}
```

## M24 | repo: `uuid` | `uuid.go:237`
```diff
--- a/uuid.go
+++ b/uuid.go
@@ -235,5 +235,5 @@
 	// UUID enclosed in braces
 	case 36 + 2:
-		if s[0] != '{' || s[len(s)-1] != '}' {
+		if s[0] != '{' && s[len(s)-1] != '}' {
 			return ErrInvalidBracketedFormat
 		}
```
