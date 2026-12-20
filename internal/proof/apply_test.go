package proof

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWhitelist(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	const code = "func TestGuard(t *testing.T){}"
	const file = "original_test.go"
	for _, name := range []string{"prod.go", file} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package p\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, dest := range map[string]string{"inner_test.go": "prod.go", "outer_test.go": filepath.Join(out, "out_test.go"), "alias": out, "local": "."} {
		if err := os.Symlink(dest, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"", "../escape_test.go", "a/../escape_test.go", "./a_test.go", "prod.go", "a.js", ".git/backdoor_test.go", `C:\out_test.go`, filepath.Join(out, "new_test.go"), "inner_test.go", "outer_test.go", "alias/bad_test.go", "local/original_test.go"} {
		for _, op := range []string{"create", "append"} {
			p := Patch{Op: op, File: path, Code: code}
			if op == "create" {
				p.Code = "package p\n" + code
			}
			if _, err := p.Apply(root); err == nil {
				t.Errorf("%s accepted %q", op, path)
			}
		}
	}
	for _, p := range []Patch{
		{"append", "missing_test.go", code}, {"create", file, "package p\n" + code}, {"overwrite", file, code},
		{"append", file, "func init(){}"}, {"append", file, "func TestMain(m *testing.M){}"},
		{"append", file, code + "\nfunc init(){}"}, {"append", file, "//go:build ignore\n" + code},
	} {
		if _, err := p.Apply(root); err == nil {
			t.Error(p)
		}
	}
	for _, name := range []string{"prod.go", file} {
		if b, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(b) != "package p\n" {
			t.Fatal(name, err, string(b))
		}
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}
