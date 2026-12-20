package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"siever/internal/mutant"
	"siever/internal/proof"
	"siever/internal/runner"
)

func TestZeroTestsStopBeforeProvider(t *testing.T) {
	for _, cmd := range []string{"go test -run=NoMatch ./pkg", "go test ./...", "pytest -q", "npx jest", "cargo test"} {
		t.Run(cmd, func(t *testing.T) {
			dir := repository(t)
			write(t, dir, "pkg/policy_test.go", strings.Replace(policyTests, "if Fee", `t.Skip("not today"); if Fee`, 1))
			git(t, dir, "commit", "-qam", "skipped")
			fakeTools(t, map[string]string{
				"pytest": "echo 'no tests ran in 0.01s'; exit 5",
				"npx":    "echo 'No tests found' >&2; exit 1",
				"cargo":  "echo 'test result: ok. 0 passed; 0 failed; 1 ignored'",
			})
			t.Setenv("SIEVER_MOCK_FILE", filepath.Join(dir, "must-not-open"))
			code, out, stderr := invoke(t, dir, "challenge", "--test-cmd", cmd, "--prove")
			if code != 1 || out != "" || !strings.Contains(stderr, "BASELINE_ZERO_TESTS") || strings.Contains(stderr, "must-not-open") {
				t.Fatal(code, out, stderr)
			}
		})
	}
}

func fakeTools(t *testing.T, tools map[string]string) {
	dir := t.TempDir()
	for name, script := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestExcludedBeforeReviewAndProof(t *testing.T) {
	dir := repository(t)
	write(t, dir, "pkg/policy.go", policy+"\nfunc Cold() int {\n\treturn 42\n}\n")
	write(t, dir, "pkg/tagged.go", "//go:build premium\n\npackage policy\n\nfunc Extra() int { return 55 }\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "extra paths")
	tagged := patch("55", "56")
	tagged.File = "pkg/tagged.go"
	cold := patch("return n + 2\n}\n\nfunc Cold() int {\n\treturn 42\n}", "return n + 2\n}\n\nfunc Cold() int {\n\treturn 43\n}")
	cold.LineHint = 4
	fixture(t, []mutant.Mutant{cold, tagged, patch("age >= 18", "age >= 18 && age != 20")})
	r := challenge(t, dir, "challenge", "--build-cmd", "exit 1", "--prove")
	checkOutcomes(t, r, runner.Uncovered, runner.Uncompiled, runner.Rejected)
	if r.Results[0].Line != 12 || r.Results[0].EndLine != 12 || r.Summary.Valid != 0 || r.Summary.Score != nil || r.Summary.Uncompiled != 1 || r.Summary.Uncovered != 1 || r.Summary.Rejected != 1 {
		t.Fatal(r)
	}
	for _, item := range r.Results {
		if item.Review != nil || item.Proof != nil || item.Detail == "" {
			t.Fatal(item)
		}
	}
	fixture(t, []mutant.Mutant{tagged})
	r = challenge(t, dir, "challenge", "--test-cmd", "go test -tags premium ./pkg")
	checkOutcomes(t, r, runner.Uncovered)
}

func TestRustFeatureGateAndUnsupportedProof(t *testing.T) {
	dir := repository(t)
	write(t, dir, "src/lib.rs", `#[cfg(feature = "simd")]
pub fn plus(x:i32) -> i32 {
    x + 1
}
`)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "feature")
	fakeTools(t, map[string]string{"cargo": "echo 'test result: ok. 2 passed; 0 failed'"})
	item := patch("x + 1", "x - 1")
	item.File = "src/lib.rs"
	fixture(t, []mutant.Mutant{item})
	for _, enabled := range []bool{false, true} {
		build := "cargo build"
		if enabled {
			build += " --features=simd"
		}
		r := challenge(t, dir, "challenge", "--test-cmd", "cargo test", "--build-cmd", build, "--prove")
		if r.BaselineTestsRun == nil || *r.BaselineTestsRun != 2 {
			t.Fatal(r)
		}
		if enabled {
			checkOutcomes(t, r, runner.Survived)
			if p := r.Results[0].Proof; p == nil || p.Status != proof.Inconclusive || !strings.Contains(p.Detail, "unsupported language") {
				t.Fatal(p)
			}
		} else {
			checkOutcomes(t, r, runner.Uncompiled)
			if r.Results[0].Proof != nil || r.Results[0].Review != nil {
				t.Fatal(r)
			}
		}
	}
}

func TestLinkDeps(t *testing.T) {
	dir := repository(t)
	for _, name := range []string{"node_modules", ".venv"} {
		write(t, dir, name+"/ready", "ready")
	}
	fixture(t, []mutant.Mutant{patch("n + 2", "n + 3")})
	for _, mode := range []string{"none", "link"} {
		check := "test ! -e node_modules && test ! -e .venv"
		if mode == "link" {
			check = "test -L node_modules && test -L .venv && test -f .venv/ready && test -f node_modules/ready"
		}
		r := challenge(t, dir, "challenge", "--test-cmd", check, "--build-cmd", check, "--deps", mode)
		checkOutcomes(t, r, runner.Survived)
		if r.BaselineTestsRun != nil || len(r.Warnings) != 1 {
			t.Fatal(r)
		}
	}
	for _, name := range []string{"node_modules", ".venv"} {
		if data, err := os.ReadFile(filepath.Join(dir, name, "ready")); err != nil || string(data) != "ready" {
			t.Fatal(name, err)
		}
	}
}
