package mutant

import (
	"reflect"
	"siever/internal/gitutil"
	"strings"
	"testing"
)

func TestContextAndExactRanges(t *testing.T) {
	code := `package p
var before = 1
//line generated.go:900
func (v V) Handle() int {
    a := 2
    b := 3
    return a+b
}
func next() {}
`
	s := Source{Path: "a.go", Text: code, Changed: []gitutil.Range{{First: 5, Last: 5}, {First: 7, Last: 7}}}
	ex := Excerpts([]Source{s})
	if len(ex) != 1 || ex[0].First != 4 || !strings.HasPrefix(ex[0].Code, "func (v V)") || !strings.HasSuffix(ex[0].Code, "}\n") || strings.Contains(ex[0].Code, "next") || !reflect.DeepEqual(ex[0].Changed, [][2]int{{5, 5}, {7, 7}}) {
		t.Fatal(ex)
	}
	for _, tt := range []struct {
		old, new string
		line     int
	}{
		{"a := 2", "a := 1", 5}, {"return a+b", "return a-b", 7}, {"b := 3", "b := 9", 0},
		{"a := 2\n    b := 3\n    return a+b", "a := 1\n    b := 3\n    return a-b", 0},
	} {
		_, span, err := s.Replace(Mutant{File: s.Path, Original: ex[0].Code, Mutated: strings.Replace(ex[0].Code, tt.old, tt.new, 1), LineHint: 999})
		if (err != nil) != (tt.line == 0) || span.StartLine != tt.line || span.EndLine != tt.line {
			t.Fatal(tt, span, err)
		}
	}
	s.Changed = nil
	if e := Excerpts([]Source{s}); len(e) != 1 || e[0].Changed != nil || e[0].Code != code || e[0].First != 1 {
		t.Fatal(e)
	}
}

func TestFallbackWindows(t *testing.T) {
	for _, name := range []string{"script.py", "broken.go", "good.go"} {
		code := "package p\n" + strings.Repeat("// context\n", 150)
		if name == "broken.go" {
			code += "func (\n"
		}
		s := Source{Path: name, Text: code, Changed: []gitutil.Range{{First: 31, Last: 32}, {First: 51, Last: 51}, {First: 111, Last: 111}}}
		ex := Excerpts([]Source{s})
		if len(ex) != 2 || ex[0].First != 11 || strings.Count(ex[0].Code, "\n") != 61 || len(ex[0].Changed) != 2 || ex[1].First != 91 || strings.Count(ex[1].Code, "\n") != 41 {
			t.Fatal(ex)
		}
	}
}
