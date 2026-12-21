package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"siever/internal/cli"
	"siever/internal/mutant"
	"siever/internal/proof"
	"siever/internal/runner"
)

const regression = `func TestFeeExact(t *testing.T) {
    if got:=Fee(0); got!=2 { t.Fatalf("got %d",got) }
}`

func proofFixture(t *testing.T, p proof.Patch) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"mutants": []mutant.Mutant{patch("n + 2", "n + 3")}, "proof": p})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir, "fixture.json", string(data))
	t.Setenv("SIEVER_MOCK_FILE", filepath.Join(dir, "fixture.json"))
}

func TestProveGreenRed(t *testing.T) {
	for _, tc := range []struct {
		patch    proof.Patch
		contains string
	}{
		{
			patch:    proof.Patch{Op: "append", File: "pkg/policy_test.go", TestName: "TestFeeExact", Code: regression},
			contains: "+func TestFeeExact",
		},
		{
			patch:    proof.Patch{Op: "create", File: "pkg/fee_test.go", TestName: "TestFeeExact", Code: "package policy\nimport \"testing\"\n" + regression},
			contains: "+func TestFeeExact",
		},
		{
			patch: proof.Patch{
				Op:       "edit",
				File:     "pkg/policy_test.go",
				TestName: "TestBoundary",
				Old:      `if Fee(0)<0 { t.Fatal("fee must be non-negative") }`,
				Code:     `if Fee(0)!=2 { t.Fatal("fee must be 2") }`,
			},
			contains: `+	if Fee(0)!=2`,
		},
	} {
		t.Run(tc.patch.Op, func(t *testing.T) {
			dir := repository(t)
			proofFixture(t, tc.patch)
			r := challenge(t, dir, "challenge", "--prove", "--prove-runs", "3", "--test-cmd", "go test -count=2 ./pkg", "--model", "demo", "--reasoning", "high")
			checkOutcomes(t, r, runner.Survived)
			result := r.Results[0]
			if result.Review == nil || result.Proof == nil || result.Proof.Status != proof.Proven || r.Summary.Proven != 1 || r.Summary.Survived != 1 || r.Summary.Valid != 1 || *r.Summary.Score != 0 {
				t.Fatalf("%+v %+v", result, result.Proof)
			}
			if result.Proof.GreenRuns != 3 || result.Proof.RedRuns != 3 {
				t.Fatalf("expected 3/3 runs, got %+v", result.Proof)
			}
			if r.Model != "demo" || r.Reasoning != "high" || r.Lang != "en" || r.DurationMS < r.BaselineMS || r.DurationMS <= 0 || r.BaselineTestsRun == nil || *r.BaselineTestsRun != 1 || r.Usage != nil {
				t.Fatal(r)
			}
			diff := result.Proof.Diff
			if !strings.Contains(diff, tc.contains) || strings.Contains(diff, "pkg/policy.go") || strings.Count(diff, "diff --git") != 1 {
				t.Fatal(diff)
			}
			if got := git(t, dir, "status", "--porcelain"); got != "" {
				t.Fatal(got)
			}
			name := filepath.Join(t.TempDir(), "test.patch")
			write(t, filepath.Dir(name), filepath.Base(name), diff)
			git(t, dir, "apply", "--check", name)
		})
	}
}

func TestFlakyProofRejectedByRepeatRuns(t *testing.T) {
	for _, tc := range []struct {
		name      string
		failOnRun int
		wantPhase string
	}{
		// Run 1 passes on Green, run 2 fails on Green -> must reject as flaky!
		{"flaky_green", 2, "Green (run 2/3)"},
		// Runs 1-3 pass on Green, run 4 (Red #1) fails, run 5 (Red #2) passes -> must reject!
		{"flaky_red", 5, "Red (run 2/3)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := repository(t)
			counter := filepath.Join(t.TempDir(), "count.txt")
			var testCode string
			if tc.name == "flaky_green" {
				testCode = fmt.Sprintf(`package policy
import ("os"; "strconv"; "strings"; "testing")
func TestFlaky(t *testing.T) {
	b, _ := os.ReadFile(%q)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	n++
	_ = os.WriteFile(%q, []byte(strconv.Itoa(n)), 0600)
	if n == %d { t.Fatal("flaky green failure") }
	if Fee(0) != 2 { t.Fatal("wrong fee") }
}`, counter, counter, tc.failOnRun)
			} else {
				testCode = fmt.Sprintf(`package policy
import ("os"; "strconv"; "strings"; "testing")
func TestFlaky(t *testing.T) {
	b, _ := os.ReadFile(%q)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	n++
	_ = os.WriteFile(%q, []byte(strconv.Itoa(n)), 0600)
	if n == %d { return }
	if Fee(0) != 2 { t.Fatal("wrong fee") }
}`, counter, counter, tc.failOnRun)
			}
			proofFixture(t, proof.Patch{Op: "create", File: "pkg/flaky_test.go", TestName: "TestFlaky", Code: testCode})
			r := challenge(t, dir, "challenge", "--prove", "--prove-runs", "3")
			checkOutcomes(t, r, runner.Survived)
			p := r.Results[0].Proof
			if p == nil || p.Status != proof.Rejected || !strings.Contains(p.Detail, tc.wantPhase) || p.Diff != "" || r.Summary.Proven != 0 {
				t.Fatalf("expected flaky rejection %q, got %+v", tc.wantPhase, p)
			}
		})
	}
}

func TestFailedProofIsNeverProven(t *testing.T) {
	for _, tc := range []struct{ name, code, cmd, detail string }{
		{"still green", strings.Replace(regression, "got!=2", "got<0", 1), "", "Red"},
		{"already red", strings.Replace(regression, "got!=2", "got==2", 1), "", "Green"},
		{"filtered out", regression, "go test -run '^TestBoundary$' ./pkg", "Green"},
		{"compile error", strings.Replace(regression, "Fee(0)", "Missing(0)", 1), "", "compile check"},
		{"skipped", "func TestFeeExact(t *testing.T){ t.Skip() }", "", "Green"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := repository(t)
			proofFixture(t, proof.Patch{Op: "append", File: "pkg/policy_test.go", Code: tc.code})
			r := challenge(t, dir, "challenge", "--prove", "--prove-runs", "2", "--test-cmd", tc.cmd)
			checkOutcomes(t, r, runner.Survived)
			p := r.Results[0].Proof
			if p == nil || p.Status != proof.Rejected || !strings.Contains(p.Detail, tc.detail) || p.Diff != "" || r.Summary.Proven != 0 {
				t.Fatal(p)
			}
			if _, err := os.Stat(filepath.Join(dir, "pkg/fee_test.go")); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}

func TestRedBuildFailureNeverProves(t *testing.T) {
	dir := repository(t)
	proofFixture(t, proof.Patch{Op: "append", File: "pkg/policy_test.go", Code: regression})
	build := `if grep -q TestFeeExact pkg/policy_test.go && grep -Fq 'n + 3' pkg/policy.go; then exit 1; fi`
	r := challenge(t, dir, "challenge", "--prove", "--prove-runs", "2", "--build-cmd", build)
	checkOutcomes(t, r, runner.Survived)
	if p := r.Results[0].Proof; p == nil || p.Status != proof.Rejected || !strings.Contains(p.Detail, "Red compile check") || p.Diff != "" {
		t.Fatal(p)
	}
}

func TestProgressFlushedIncrementallyOnCancel(t *testing.T) {
	dir := repository(t)
	proofFixture(t, proof.Patch{Op: "append", File: "pkg/policy_test.go", TestName: "TestFeeExact", Code: regression})
	outPath := filepath.Join(t.TempDir(), "progress.json")
	var out, errOut bytes.Buffer
	code := cli.Run(context.Background(), []string{
		"challenge", "--repo", dir, "--provider", "mock", "--count", "1",
		"--format", "json", "--out", outPath,
	}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, errOut.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved runner.Report
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Results) != 1 || saved.Summary.Survived != 1 {
		t.Fatalf("expected incremental output saved, got %+v", saved)
	}
}
