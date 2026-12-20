package mutant

import (
	"strings"
	"testing"

	"siever/internal/gitutil"
)

func TestReplace(t *testing.T) {
	repeated := "value" + strings.Repeat("\n", 24) + "value"
	for _, tt := range []struct {
		name, text, old, new string
		hint, line           int
		want                 string
	}{
		{"exact", "边界 == 1", "==", "!=", 0, 1, "边界 != 1"},
		{"delete", "abc", "b", "", 1, 1, "ac"},
		{"missing", "abc", "d", "x", 2, 0, ""},
		{"overlap", "aaa", "aa", "X", 1, 0, ""},
		{"ambiguous", "a a", "a", "x", 1, 0, ""},
		{"hint boundary", repeated, "value", "x", 15, 25, "value" + strings.Repeat("\n", 24) + "x"},
		{"too far", repeated, "value", "x", 14, 0, ""},
		{"no hint", repeated, "value", "x", 0, 0, ""},
		{"empty original", "abc", "", "x", 1, 0, ""},
		{"noop", "abc", "a", "a", 1, 0, ""},
		{"binary", "abc", "a", "\x00", 1, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, span, err := (Source{Path: "a", Text: tt.text}).Replace(Mutant{File: "a", Original: tt.old, Mutated: tt.new, LineHint: tt.hint})
			if (err == nil) != (tt.line != 0) || span.StartLine != tt.line || got != tt.want {
				t.Fatalf("got %q line %d error %v", got, span.StartLine, err)
			}
		})
	}
}

func TestChangedHunksOnly(t *testing.T) {
	s := Source{Path: "a", Text: "outside\nA\nB\nother\nD", Changed: []gitutil.Range{{First: 2, Last: 3}, {First: 5, Last: 5}}}
	for old, ok := range map[string]bool{"A\nB": true, "A\nB\n": false, "D": true, "outside": false, "B\nother": false, "A\nB\nother\nD": false} {
		_, _, err := s.Replace(Mutant{File: "a", Original: old, Mutated: "x"})
		if ok != (err == nil) {
			t.Errorf("match %q: %v", old, err)
		}
	}
	for _, replacement := range []string{"", "x\n"} {
		if _, _, err := s.Replace(Mutant{File: "a", Original: "B\n", Mutated: replacement}); err != nil {
			t.Fatal(err)
		}
	}
	prompt := (Input{Sources: Excerpts([]Source{s}), Count: 2}).Prompt()
	if !strings.Contains(prompt, "outside") || !strings.Contains(prompt, "other\\n") || !strings.Contains(prompt, `"changed_lines":[[2,3],[5,5]]`) {
		t.Fatal(prompt)
	}
}

func TestNonTestSources(t *testing.T) {
	for f, want := range map[string]bool{
		"pkg/foo.go": true, "pkg/foo_test.go": false, "test_foo.py": false, "foo.spec.ts": false, "foo.test.js": false,
		"vendor/module/x.go": false, "node_modules/x.js": false, "tests/example.rs": false, "foo.pb.go": false,
		"foo.rs": true, "dir/name with spaces.py": true, ".env": false, "README.md": false,
	} {
		if got := isSource(f); got != want {
			t.Errorf("%s: %t", f, got)
		}
	}
}

func TestLocateUpperBoundary(t *testing.T) {
	pos, line, err := locate("X"+strings.Repeat("\n", 21)+"X", "X", 11)
	if err != nil || pos != 0 || line != 1 {
		t.Fatal(pos, line, err)
	}
}

func TestDeletionBetweenIdenticalLines(t *testing.T) {
	s := Source{Path: "a", Text: "first\nsame\nsame\nlast\n", Changed: []gitutil.Range{{First: 2, Last: 2}}}
	_, span, err := s.Replace(Mutant{File: s.Path, Original: "first\nsame\n", Mutated: "first\n"})
	if err != nil || span != (Span{2, 2}) {
		t.Fatal(span, err)
	}
}
