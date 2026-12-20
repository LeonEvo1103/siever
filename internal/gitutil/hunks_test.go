package gitutil

import (
	"reflect"
	"testing"
)

func TestChangedLines(t *testing.T) {
	diff := `@@ -1 +2 @@ func f()
-x
+y
+@@ -3 +9 @@
@@ -4,3 +5,0 @@
-a
-b
-c
@@ -8,0 +10,3 @@
+a
+b
+c
`
	want := []Range{{2, 2}, {10, 12}}
	if got := ranges([]byte(diff)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
