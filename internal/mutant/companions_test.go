package mutant

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCompanionsPriorityAndBudget(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	run("init", "-q")
	put := func(file, code string) {
		p := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(code), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("pkg/a_test.go", "unrelated")
	put("pkg/b_test.go", "same dir")
	put("pkg/policy_test.go", "same stem")
	put("integration/c_test.go", strings.Repeat("// other\n", 800)+"func TestIt(){Fee()}\n"+strings.Repeat("界", 2000))
	put("vendor/unused/policy_test.go", "excluded")
	run("add", ".")
	put("pkg/aaa_test.go", "Fee()")
	got, err := Companions(t.Context(), root, []Source{{Path: "pkg/policy.go", Text: "func Fee() {}"}})
	if err != nil || len(got) != 2 || got[0].Code != "same stem" || got[1].First != 801 || !strings.Contains(got[1].Code, "Fee()") || !utf8.ValidString(got[1].Code) || len(got[1].Code) > 4096 {
		t.Fatal(got, err)
	}
	var sources []Source
	for _, name := range []string{"x.js", "y.ts", "z.py", "w.rs", "more.go"} {
		sources = append(sources, Source{Path: name})
	}
	for _, name := range []string{"x.test.js", "y.test.ts", "test_z.py", "tests/w.rs", "more_test.go"} {
		put(name, strings.Repeat("1", 5000))
	}
	run("add", ".")
	got, err = Companions(t.Context(), root, sources)
	if err != nil || len(got) != 4 {
		t.Fatal(len(got), err)
	}
	for i, name := range []string{"x.test.js", "y.test.ts", "test_z.py", "tests/w.rs"} {
		if got[i].File != name || len(got[i].Code) != 4096 {
			t.Fatal(got[i].File, len(got[i].Code))
		}
	}
}
