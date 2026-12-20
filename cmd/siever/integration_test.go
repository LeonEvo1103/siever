package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"siever/internal/cli"
	"siever/internal/filter"
	"siever/internal/mutant"
	"siever/internal/runner"
)

const policy = `package policy

func Eligible(age int) bool {
	return age >= 18
}

func Fee(n int) int {
	return n + 2
}
`

const policyTests = `package policy

import "testing"

func TestBoundary(t *testing.T) {
	if Fee(0)<0 { t.Fatal("fee must be non-negative") }
	if !Eligible(18) { t.Fatal("18 must be eligible") }
}
`

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func repository(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("SIEVER_MOCK_FILE", "")
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.name", "Siever Test")
	git(t, dir, "config", "user.email", "siever@example.invalid")
	write(t, dir, "go.mod", "module example.org/policy\n\ngo 1.25.0\n")
	write(t, dir, "pkg/policy.go", policy)
	write(t, dir, "pkg/policy_test.go", policyTests)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "fixture")
	t.Cleanup(func() {
		list := git(t, dir, "worktree", "list", "--porcelain")
		if strings.Count(list, "worktree ") != 1 || strings.Contains(list, "detached") {
			t.Errorf("leaked worktree: %s", list)
		}
	})
	return dir
}

func patch(original, mutated string) mutant.Mutant {
	return mutant.Mutant{File: "pkg/policy.go", Original: original, Mutated: mutated, LineHint: 4,
		Category: "boundary", Severity: "high", Title: "Change policy", Explanation: "Different eligibility or fee."}
}

func fixture(t *testing.T, items []mutant.Mutant, reviews ...filter.Review) {
	t.Helper()
	data := map[string]any{"mutants": items}
	if reviews != nil {
		data["reviews"] = reviews
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	write(t, tmp, "mock.json", string(b))
	t.Setenv("SIEVER_MOCK_FILE", filepath.Join(tmp, "mock.json"))
}

func invoke(t *testing.T, dir, command string, args ...string) (int, string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	flags := []string{command, "--repo", dir, "--provider", "mock"}
	code := cli.Run(t.Context(), append(flags, args...), &out, &stderr)
	return code, out.String(), stderr.String()
}

func challenge(t *testing.T, dir, command string, args ...string) runner.Report {
	t.Helper()
	code, out, stderr := invoke(t, dir, command, append(args, "--format", "json")...)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var report runner.Report
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	return report
}

func checkOutcomes(t *testing.T, r runner.Report, want ...runner.Outcome) {
	t.Helper()
	// Reports prioritize findings. Compare expected outcomes by generation ID.
	slices.SortFunc(r.Results, func(a, b runner.Result) int { return a.ID - b.ID })
	var got []runner.Outcome
	for i, item := range r.Results {
		got = append(got, item.Outcome)
		if item.ID != i+1 || !strings.Contains(item.Diff, "@@") || !strings.Contains(item.Diff, "+++ ") {
			t.Errorf("bad result %d: %+v", i, item)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outcomes %v want %v: %+v", got, want, r.Results)
	}
}

func TestGoChallenge(t *testing.T) {
	dir := repository(t)
	// Dirty tracked, staged and untracked content must survive untouched.
	write(t, dir, "pkg/policy.go", "uncommitted local changes\n")
	write(t, dir, "staged.go", "bad staged syntax")
	git(t, dir, "add", "staged.go")
	write(t, dir, "notes", "local notes")
	before := git(t, dir, "status", "--porcelain")
	fixture(t, []mutant.Mutant{
		patch("age >= 18", "age > 18"),
		patch("n + 2", "n + 3"),
		patch("age >= 18", "age >= unknown"),
		patch("not in file", "nil"),
		patch("age >= 18", "18 <= age"),
	}, filter.Review{ID: 5, Equivalent: true, Reason: "Integer comparison with operands reversed."},
		filter.Review{ID: 2, Reason: "Fee increases by one.", Trigger: "Fee(0)", MissingTest: "Assert Fee(0) == 2."})
	rep := challenge(t, dir, "challenge", "--concurrency", "3", "--target", "./pkg")
	checkOutcomes(t, rep, runner.Killed, runner.Survived, runner.CompileError, runner.ApplyError, runner.Equivalent)
	if rep.TestCmd != "go test ./..." || rep.BuildCmd != "go test -run=^$ ./..." || rep.TimeoutMS < 30000 || rep.Requested != 8 {
		t.Fatalf("defaults: %+v", rep)
	}
	if len(rep.Files) != 1 || rep.Files[0] != "pkg/policy.go" {
		t.Fatal(rep.Files)
	}
	if rep.Summary.Valid != 2 || rep.Summary.Score == nil || *rep.Summary.Score != 50 || rep.Summary.Equivalent != 1 {
		t.Fatal(rep.Summary)
	}
	if rep.Results[1].Review == nil || rep.Results[1].Review.Trigger != "Fee(0)" || rep.Results[0].Review != nil {
		t.Fatalf("wrong review attribution: %+v", rep.Results)
	}
	if !strings.Contains(rep.Results[0].Diff, "+\treturn age > 18") || !strings.Contains(rep.Results[2].Detail, "unknown") ||
		!strings.Contains(rep.Results[3].Diff, "proposed") {
		t.Fatal(rep.Results)
	}
	b, err := os.ReadFile(filepath.Join(dir, "pkg/policy.go"))
	if err != nil || string(b) != "uncommitted local changes\n" || before != git(t, dir, "status", "--porcelain") {
		t.Fatal("target checkout was modified")
	}
}

func TestBaselineGateBeforeGeneration(t *testing.T) {
	dir := repository(t)
	write(t, dir, "pkg/policy_test.go", strings.ReplaceAll(policyTests, "!Eligible", "Eligible"))
	git(t, dir, "commit", "-qam", "failing suite")
	t.Setenv("SIEVER_MOCK_FILE", filepath.Join(dir, "must-not-open"))
	code, out, stderr := invoke(t, dir, "challenge", "--format", "json")
	if code != 1 || out != "" || !strings.Contains(stderr, "baseline failed") || !strings.Contains(stderr, "18 must be eligible") {
		t.Fatalf("got %d %q %q", code, out, stderr)
	}
}

func TestDiffUsesHeadAndRejectsOutOfScope(t *testing.T) {
	dir := repository(t)
	git(t, dir, "switch", "-qc", "feature")
	write(t, dir, "pkg/policy.go", strings.ReplaceAll(policy, ">= 18", ">= 17"))
	git(t, dir, "commit", "-qam", "allow 17")
	head := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "switch", "-q", "main")
	other := patch("!Eligible(18)", "Eligible(18)")
	other.File = "pkg/policy_test.go"
	fixture(t, []mutant.Mutant{
		patch("age >= 17", "age >= 16"),
		patch("n + 2", "n + 4"),
		patch("return age >= 17\n}", "return true\n}"),
		other,
	}, filter.Review{ID: 1, Equivalent: true, Reason: "Must not be reviewed."})
	r := challenge(t, dir, "diff", "--base", "main", "--head", "feature", "--files", "./pkg/policy.go,pkg/policy_test.go", "--no-filter")
	checkOutcomes(t, r, runner.Survived, runner.ApplyError, runner.Survived, runner.ApplyError)
	if r.Head != head || r.Filtered || r.Results[0].Review != nil || !strings.Contains(r.Results[1].Detail, "hunk") || git(t, dir, "branch", "--show-current") != "main" {
		t.Fatalf("bad diff report: %+v", r)
	}
}

func TestTimeoutAndBuildFailure(t *testing.T) {
	dir := repository(t)
	fixture(t, []mutant.Mutant{patch("age >= 18", "age > 18"), patch("n + 2", "n + 5")})
	r := challenge(t, dir, "challenge", "--timeout", "350ms",
		"--test-cmd", `if grep -Fq 'age > 18' pkg/policy.go; then sleep 60; fi`,
		"--build-cmd", `! grep -Fq 'n + 5' pkg/policy.go`)
	checkOutcomes(t, r, runner.Timeout, runner.CompileError)
	if r.Summary.Valid != 1 || r.Summary.Timeout != 1 || *r.Summary.Score != 100 {
		t.Fatal(r.Summary)
	}
	code, out, stderr := invoke(t, dir, "challenge", "--timeout", "100ms", "--test-cmd", "sleep 60")
	if code != 1 || out != "" || !strings.Contains(stderr, "baseline timed out") {
		t.Fatal(code, out, stderr)
	}
}

func TestMockCLIReportsAndIsolation(t *testing.T) {
	dir := repository(t)
	write(t, dir, "more.go", "package policy\nconst other = true\n")
	git(t, dir, "add", "more.go")
	git(t, dir, "commit", "-qm", "extra file")
	for _, format := range []string{"term", "markdown", "json"} {
		t.Run(format, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "report")
			code, out, stderr := invoke(t, dir, "challenge", "--test-cmd", `test "$(git rev-parse --abbrev-ref HEAD)" = HEAD && test ! -e marker && touch marker`,
				"--build-cmd", "true", "--format", format, "--out", file, "--max-files", "1", "--count", "1")
			b, err := os.ReadFile(file)
			if code != 0 || out != "" || err != nil || !bytes.Contains(b, []byte("SURVIVED")) || !bytes.Contains(b, []byte("Mock review")) {
				t.Fatalf("exit %d %s %s %v: %s", code, out, stderr, err, b)
			}
			if format == "json" {
				var r runner.Report
				if err := json.Unmarshal(b, &r); err != nil || len(r.Files) != 1 || r.Summary.Total != 1 {
					t.Fatal(err, r)
				}
			}
			if format == "markdown" && !strings.Contains(string(b), "```diff") {
				t.Fatal(string(b))
			}
			if _, err := os.Stat(filepath.Join(dir, "marker")); !os.IsNotExist(err) {
				t.Fatal("test leaked marker")
			}
		})
	}
}

func TestRejectInvalidPatchPaths(t *testing.T) {
	dir := repository(t)
	var items []mutant.Mutant
	for _, name := range []string{"../outside", filepath.Join(dir, "pkg/policy.go"), ".git/config", "pkg/policy_test.go"} {
		item := patch("age >= 18", "false")
		item.File = name
		items = append(items, item)
	}
	fixture(t, items)
	r := challenge(t, dir, "challenge", "--test-cmd", "true", "--concurrency", "1")
	if r.Summary.ApplyError != 4 || r.Summary.Score != nil {
		t.Fatalf("%+v", r)
	}
}
