package proof

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhitelist(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	const code = "func TestGuard(t *testing.T){}"
	const file = "original_test.go"
	const origTest = "package p\n\nimport \"testing\"\n\nfunc TestExisting(t *testing.T) {\n\tif 1 == 2 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(root, "prod.go"), []byte("package p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, file), []byte(origTest), 0600); err != nil {
		t.Fatal(err)
	}
	for name, dest := range map[string]string{"inner_test.go": "prod.go", "outer_test.go": filepath.Join(out, "out_test.go"), "alias": out, "local": "."} {
		if err := os.Symlink(dest, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"", "../escape_test.go", "a/../escape_test.go", "./a_test.go", "prod.go", "a.js", ".git/backdoor_test.go", `C:\out_test.go`, filepath.Join(out, "new_test.go"), "inner_test.go", "outer_test.go", "alias/bad_test.go", "local/original_test.go"} {
		for _, op := range []string{"create", "append", "edit"} {
			p := Patch{Op: op, File: path, Code: code}
			if op == "create" {
				p.Code = "package p\n" + code
			}
			if op == "edit" {
				p.Old = "1 == 2"
				p.Code = "1 != 1"
				p.TestName = "TestExisting"
			}
			if _, err := p.Apply(root); err == nil {
				t.Errorf("%s accepted %q", op, path)
			}
		}
	}
	for _, p := range []Patch{
		{Op: "append", File: "missing_test.go", Code: code},
		{Op: "create", File: file, Code: "package p\n" + code},
		{Op: "overwrite", File: file, Code: code},
		{Op: "append", File: file, Code: "func init(){}"},
		{Op: "append", File: file, Code: "func TestMain(m *testing.M){}"},
		{Op: "append", File: file, Code: code + "\nfunc init(){}"},
		{Op: "append", File: file, Code: "//go:build ignore\n" + code},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "", Code: "x"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "missing snippet", Code: "x"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "1 == 2", Code: "1 == 2"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "if 1 == 2 {", Code: "t.Skip()\n\tif 1 == 2 {"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "package p", Code: "//go:build ignore\npackage p"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "func TestExisting(t *testing.T)", Code: "func helper(t *testing.T)"},
		{Op: "edit", File: file, TestName: "TestWrong", Old: "1 == 2", Code: "1 != 1"},
		{Op: "edit", File: file, TestName: "TestExisting", Old: "t.Fatal(\"bad\")\n\t}\n}", Code: "t.Fatal(\"bad\")\n\t}\n}\nfunc init(){}"},
	} {
		if _, err := p.Apply(root); err == nil {
			t.Errorf("accepted invalid patch %+v", p)
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "prod.go")); err != nil || string(b) != "package p\n" {
		t.Fatal("prod.go", err, string(b))
	}
	if b, err := os.ReadFile(filepath.Join(root, file)); err != nil || string(b) != origTest {
		t.Fatal(file, err, string(b))
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	// Valid edit inside existing TestExisting succeeds and returns enclosing TestExisting.
	name, err := (Patch{
		Op:       "edit",
		File:     file,
		TestName: "TestExisting",
		Old:      "if 1 == 2 {",
		Code:     "if 1 != 1 {",
	}).Apply(root)
	if err != nil || name != "TestExisting" {
		t.Fatalf("valid edit failed: name=%q err=%v", name, err)
	}
	got, err := os.ReadFile(filepath.Join(root, file))
	if err != nil || !strings.Contains(string(got), "if 1 != 1 {") {
		t.Fatalf("edited content unexpected: %q %v", string(got), err)
	}
}
