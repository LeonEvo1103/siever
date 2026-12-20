# siever · Mutation report

ALERT · 3 survivors · 3 proven


## 1. PROVEN · Accept zero-capacity caches

simplelru/lru.go:25 · medium · boundary\_validation · 4432 ms

Construction succeeds with a zero capacity. Every subsequent insertion immediately evicts its own entry, silently disabling caching for callers that expect an initialization error.

Trigger — Call simplelru.NewLRU\[int, int\](0, nil).

Missing test — Assert that NewLRU\[int, int\](0, nil) returns a nil cache and a non-nil error with message "must provide a positive size".

Skeptic — Changing the constructor guard from size &lt;= 0 to size &lt; 0 permits zero-capacity caches. The original rejects zero with an error, while the patch constructs a cache successfully.

Mutation diff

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

Verified test patch · git apply

```diff
diff --git a/simplelru/lru_test.go b/simplelru/lru_test.go
index 34176c3..874348a 100644
--- a/simplelru/lru_test.go
+++ b/simplelru/lru_test.go
@@ -257,2 +257,15 @@ func TestCache_EvictionSameKey(t *testing.T) {
 	}
 }
+
+func TestNewLRURejectsZeroCapacity(t *testing.T) {
+	cache, err := NewLRU[int, int](0, nil)
+	if cache != nil {
+		t.Errorf("expected a nil cache for zero capacity")
+	}
+	if err == nil {
+		t.Fatal("expected an error for zero capacity")
+	}
+	if got, want := err.Error(), "must provide a positive size"; got != want {
+		t.Errorf("error message = %q, want %q", got, want)
+	}
+}
```

## 4. PROVEN · Return the proposed value on a PeekOrAdd hit

lru.go:153 · high · return\_value · 4463 ms

When the key already exists, callers receive the proposed insertion value even though the cache retains the previous value. Callers relying on the returned value can consequently operate on data inconsistent with the cache.

Trigger — Create a capacity-2 cache, call Add(1, 10), then call PeekOrAdd(1, 20).

Missing test — Assert that PeekOrAdd(1, 20) returns (10, true, false) and that Peek(1) subsequently returns (10, true).

Skeptic — On a cache hit, PeekOrAdd returns the supplied value instead of the previously stored value. The difference is observable whenever those values differ, even though the stored entry remains unchanged.

Mutation diff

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

Verified test patch · git apply

```diff
diff --git a/lru_test.go b/lru_test.go
index 513062d..9d7f7b9 100644
--- a/lru_test.go
+++ b/lru_test.go
@@ -445,2 +445,18 @@ func TestCache_EvictionSameKey(t *testing.T) {
 	})
 }
+
+func TestLRUPeekOrAddReturnsStoredValueOnHit(t *testing.T) {
+	c, err := New[int, int](2)
+	if err != nil {
+		t.Fatal(err)
+	}
+	c.Add(1, 10)
+
+	previous, ok, evicted := c.PeekOrAdd(1, 20)
+	if previous != 10 || !ok || evicted {
+		t.Errorf("PeekOrAdd(1, 20) = (%d, %t, %t), want (10, true, false)", previous, ok, evicted)
+	}
+	if value, ok := c.Peek(1); !ok || value != 10 {
+		t.Errorf("Peek(1) = (%d, %t), want (10, true)", value, ok)
+	}
+}
```

## 6. PROVEN · Skip the final eviction notification during purge

lru.go:71 · high · iteration\_boundary · 4546 ms

Every nonempty purge clears all entries but omits one eviction callback. Purging a single-entry cache produces no notification, and repeated purges can accumulate unreleased resources or inaccurate external accounting.

Trigger — Create a capacity-2 cache with a recording eviction callback, call Add(1, 10), then call Purge().

Missing test — Assert that Purge invokes the callback exactly once with (1, 10) and leaves the cache empty.

Skeptic — The modified loop skips the final buffered eviction callback on every nonempty purge. A single-entry purge invokes no callback at all. The supplied purge test checks cache contents without verifying the callback count after Purge.

Mutation diff

```diff
diff --git a/lru.go b/lru.go
index 8d2ca6f..43aa2ac 100644
--- a/lru.go
+++ b/lru.go
@@ -69,5 +69,5 @@ func (c *Cache[K, V]) Purge() {
 	// invoke callback outside of critical section
 	if c.onEvictedCB != nil {
-		for i := 0; i < len(ks); i++ {
+		for i := 0; i < len(ks)-1; i++ {
 			c.onEvictedCB(ks[i], vs[i])
 		}
```

Verified test patch · git apply

```diff
diff --git a/lru_test.go b/lru_test.go
index 513062d..caca210 100644
--- a/lru_test.go
+++ b/lru_test.go
@@ -445,2 +445,22 @@ func TestCache_EvictionSameKey(t *testing.T) {
 	})
 }
+
+func TestLRUPurgeSingleEntryEvictionCallback(t *testing.T) {
+	var evicted [][2]int
+	cache, err := NewWithEvict(2, func(k, v int) {
+		evicted = append(evicted, [2]int{k, v})
+	})
+	if err != nil {
+		t.Fatal(err)
+	}
+
+	cache.Add(1, 10)
+	cache.Purge()
+
+	if want := [][2]int{{1, 10}}; !reflect.DeepEqual(evicted, want) {
+		t.Errorf("Purge eviction callbacks = %v, want %v", evicted, want)
+	}
+	if got := cache.Len(); got != 0 {
+		t.Errorf("cache length after Purge = %d, want 0", got)
+	}
+}
```

## 2. KILLED · Preserve stale recency when overwriting an entry

simplelru/lru.go:53 · high · recency\_tracking · 5114 ms

Updating an existing key replaces its value without refreshing its position in the eviction list. A recently updated entry can consequently be evicted before entries that have remained untouched.

Mutation diff

```diff
diff --git a/simplelru/lru.go b/simplelru/lru.go
index 4ff454e..aeaa903 100644
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -51,5 +51,4 @@ func (c *LRU[K, V]) Add(key K, value V) (evicted bool) {
 	// Check for existing item
 	if ent, ok := c.items[key]; ok {
-		c.evictList.MoveToFront(ent)
 		ent.Value = value
 		return false
```

```text
exit status 1
--- FAIL: TestCache_EvictionSameKey (0.00s)
    --- FAIL: TestCache_EvictionSameKey/Add (0.00s)
        lru_test.go:332: wrong keys got: [1 2], want: [2 1] 
        lru_test.go:337: wrong keys got: [2 3], want: [1 3] 
        lru_test.go:341: evictedKeys got: [1] want: [2]
FAIL
FAIL	github.com/hashicorp/golang-lru/v2	1.568s
ok  	github.com/hashicorp/golang-lru/v2/expirable	1.815s
?   	github.com/hashicorp/golang-lru/v2/internal	[no test files]
--- FAIL: TestCache_EvictionSameKey (0.00s)
    lru_test.go:247: wrong keys got: [1 2], want: [2 1] 
    lru_test.go:252: wrong keys got: [2 3], want: [1 3] 
    lru_test.go:256: evictedKeys got: [1] want: [2]
FAIL
FAIL	github.com/hashicorp/golang-lru/v2/simplelru	1.835s
FAIL
```

## 3. KILLED · Calculate resize evictions from capacity instead of occupancy

simplelru/lru.go:157 · high · capacity\_accounting · 3904 ms

Shrinking a partially populated cache evicts more entries than necessary. A cache with capacity ten and four entries loses all four when resized to six, even though every entry would fit.

Mutation diff

```diff
diff --git a/simplelru/lru.go b/simplelru/lru.go
index 4ff454e..00b5909 100644
--- a/simplelru/lru.go
+++ b/simplelru/lru.go
@@ -155,5 +155,5 @@ func (c *LRU[K, V]) Cap() int {
 // Resize changes the cache size.
 func (c *LRU[K, V]) Resize(size int) (evicted int) {
-	diff := c.Len() - size
+	diff := c.size - size
 	if diff < 0 {
 		diff = 0
```

```text
exit status 1
--- FAIL: Test2Q_Resize (0.00s)
    2q_test.go:238: bad: 0
FAIL
FAIL	github.com/hashicorp/golang-lru/v2	1.980s
ok  	github.com/hashicorp/golang-lru/v2/expirable	1.903s
?   	github.com/hashicorp/golang-lru/v2/internal	[no test files]
ok  	github.com/hashicorp/golang-lru/v2/simplelru	1.608s
FAIL
```

## 5. KILLED · Report the inserted entry as evicted in ContainsOrAdd

lru.go:133 · high · eviction\_notification · 4776 ms

When insertion displaces an existing entry, the eviction callback receives the newly inserted key and value. Consumers performing resource cleanup may release resources belonging to a live entry while retaining those belonging to the actual victim.

Mutation diff

```diff
diff --git a/lru.go b/lru.go
index 8d2ca6f..a690222 100644
--- a/lru.go
+++ b/lru.go
@@ -131,5 +131,5 @@ func (c *Cache[K, V]) ContainsOrAdd(key K, value V) (ok, evicted bool) {
 	evicted = c.lru.Add(key, value)
 	if c.onEvictedCB != nil && evicted {
-		k, v = c.evictedKeys[0], c.evictedVals[0]
+		k, v = key, value
 		c.evictedKeys, c.evictedVals = c.evictedKeys[:0], c.evictedVals[:0]
 	}
```

```text
exit status 1
--- FAIL: TestCache_EvictionSameKey (0.00s)
    --- FAIL: TestCache_EvictionSameKey/ContainsOrAdd (0.00s)
        lru_test.go:392: evictedKeys got: [3] want: [1]
FAIL
FAIL	github.com/hashicorp/golang-lru/v2	1.356s
ok  	github.com/hashicorp/golang-lru/v2/expirable	2.603s
?   	github.com/hashicorp/golang-lru/v2/internal	[no test files]
ok  	github.com/hashicorp/golang-lru/v2/simplelru	1.628s
FAIL
```

## Summary

PROVEN 3 · SURVIVED 3 · KILLED 3 · TIMEOUT 0 · EQUIVALENT 0

UNCOVERED 0 · UNCOMPILED 0 · REJECTED 0 · COMPILE_ERROR 0 · APPLY_ERROR 0

Baseline 48 passed in 1746 ms · Timeout 30000 ms · Total 148523 ms

codex gpt-6.3-astra high · 6/6 generated · Skeptic on

Tokens · 126085 input · 3654 output

Revision 2bb29091a6c341aba625d23fea354c4fbaef5d6f · lru.go, simplelru/lru.go

Semantic mutation score 50.0%  (3/6 caught)
