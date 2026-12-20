package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	items := []Result{{Outcome: CompileError}, {Outcome: ApplyError}, {Outcome: Equivalent}}
	excluded := Summarize(items)
	if excluded.Valid != 0 || excluded.Score != nil || excluded.Total != 3 {
		t.Fatal(excluded)
	}
	items = append(items, Result{Outcome: Survived}, Result{Outcome: Timeout}, Result{Outcome: Killed}, Result{Outcome: Killed})
	s := Summarize(items)
	if s.Valid != 4 || s.Total != 7 || s.Score == nil || *s.Score != 75 || s.Killed != 2 || s.Timeout != 1 || s.Survived != 1 {
		t.Fatal(s)
	}
}

func TestCommands(t *testing.T) {
	for file, want := range map[string]string{
		"go.mod": "go test ./...", "pytest.ini": "pytest", "pyproject.toml": "pytest", "test_app.py": "pytest",
		"Cargo.toml": "cargo test", "package.json": "npm test", "unknown": "",
	} {
		t.Run(file, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, file), nil, 0600); err != nil {
				t.Fatal(err)
			}
			test, build, err := commands(dir, "", "")
			if test != want || (err != nil) != (want == "") || (build != "") != (file == "go.mod") {
				t.Fatal(test, build, err)
			}
			if test, build, err := commands(dir, "unit", "compile"); err != nil || test != "unit" || build != "compile" {
				t.Fatal(test, build, err)
			}
			if file == "go.mod" {
				if _, build, _ := commands(dir, "go test ./pkg/...", ""); build != "go test -run=^$ ./pkg/..." {
					t.Fatal(build)
				}
			}
		})
	}
}

func TestBadLimits(t *testing.T) {
	for _, c := range []Config{{Count: 0, Concurrency: 1}, {Count: 1, Concurrency: -1}, {Count: 1, Concurrency: 1, Timeout: -time.Second}} {
		c.Selection.MaxFiles = 1
		if _, err := Run(t.Context(), c); err == nil {
			t.Fatal("accepted invalid limits")
		}
	}
}
