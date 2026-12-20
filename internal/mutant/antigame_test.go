package mutant

import (
	"strings"
	"testing"
)

func TestCheckGuards(t *testing.T) {
	for _, tc := range []struct {
		old, new string
		reject   bool
	}{
		{"if ok {}", "if ok && n==0 {}", true},
		{"if n > 1 {}", "if ok && n==0 {}", true},
		{"if n > 1 {}", "if n > 1 && ready { return 1 }", false},
		{"if ok {}", "if ok && req.Method != http.MethodPost {}", true},
		{"if ok {}", "if x == 'x' || ok {}", true},
		{"return x", "if !ok { return 0 }; return x", true},
		{"if ok {}", "if ok {} else {}", true},
		{"return x<=y", "return x<y", false},
		{"return a||b", "return a&&b", false},
		{"if ok { return x }; return y", "return y", false},
		{"return x", "return y", false},
		{"return n>0", "return n>1", false},
		{"return err", "return nil", false},
		{"return x && n>0", "return x && n>1", false},
		{"return ok", "return ok && ready", false},
		{"return x", `return "x && n==0"`, false},
	} {
		wrap := func(code string) string { return "package p\nfunc check() any { " + code + " }" }
		s := Source{Path: "app.go", Text: wrap(tc.old)}
		if err := s.CheckGuards(wrap(tc.new)); (err != nil) != tc.reject {
			t.Error(tc, err)
		}
	}
	for _, tc := range []struct {
		old, new string
		reject   bool
	}{
		{"if !rest.is_empty() {", "if !rest.is_empty() && !rest.starts_with(',') {", true},
		{"if ok", "if ok && x != MethodPost", true},
		{"if ok", "if ok || is_fixture(id)", true},
		{"x || y", "x && y", false},
		{"x != 1", "x != 0", false},
		{"ok", `"ok || x != 0"`, false},
	} {
		s := Source{Path: "parse.rs", Text: tc.old}
		if err := s.CheckGuards(tc.new); (err != nil) != tc.reject {
			t.Error(tc, err)
		}
	}
}

func TestRustFeature(t *testing.T) {
	s := Source{Path: "lib.rs", Text: `// #[cfg(feature="ignored")]
#[cfg ( feature = "fast" )]
pub fn f() {
    let s = "}";
    if ok { a(); }
    // }
    b();
}
fn always() {}
`}
	for _, cmd := range []string{"cargo test", "cargo test --features faster", "cargo build -F other"} {
		if f := s.InactiveFeature(Span{7, 7}, cmd); f != "fast" {
			t.Fatal(cmd, f)
		}
	}
	for _, cmd := range []string{"cargo test --features=fast,other", "cargo test --features 'one fast'", "cargo test --all-features", "cargo build -Ffast", "cargo test --features crate/fast"} {
		if f := s.InactiveFeature(Span{5, 5}, cmd); f != "" {
			t.Fatal(cmd, f)
		}
	}
	if f := s.InactiveFeature(Span{9, 9}, "cargo test"); f != "" {
		t.Fatal(f)
	}
	s.Text = strings.Replace(s.Text, `feature = "fast"`, `not(feature = "fast")`, 1)
	if f := s.InactiveFeature(Span{7, 7}, "cargo test"); f != "" {
		t.Fatal(f)
	}
}
