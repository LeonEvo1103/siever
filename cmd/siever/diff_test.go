package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"siever/internal/mutant"
	"siever/internal/runner"
)

func TestDiffRenameAndDeletion(t *testing.T) {
	dir := repository(t)
	git(t, dir, "switch", "-qc", "feature")
	const renamed = "pkg/new policy.go"
	git(t, dir, "mv", "pkg/policy.go", renamed)
	git(t, dir, "commit", "-qm", "only rename")
	checkEmpty := func() {
		t.Helper()
		code, out, stderr := invoke(t, dir, "diff", "--test-cmd", "true")
		if code != 1 || out != "" || !strings.Contains(stderr, "no eligible") {
			t.Fatal(code, out, stderr)
		}
	}
	checkEmpty()
	// The deleted line has no head-side range even when the file is renamed.
	write(t, dir, renamed, strings.Replace(policy, "\treturn n + 2\n", "", 1))
	git(t, dir, "commit", "-qam", "remove a line")
	checkEmpty()
	write(t, dir, renamed, strings.Replace(policy, "n + 2", "n + 3", 1))
	git(t, dir, "commit", "-qam", "edit the moved file")
	items := []mutant.Mutant{patch("n + 3", "n + 4"), patch("age >= 18", "age > 18")}
	for i := range items {
		items[i].File = renamed
	}
	fixture(t, items)
	rep := challenge(t, dir, "diff", "--test-cmd", "true", "--build-cmd", "true", "--no-filter")
	checkOutcomes(t, rep, runner.Survived, runner.ApplyError)
}

func TestExplicitSymlinkRejected(t *testing.T) {
	dir := repository(t)
	if err := os.Symlink("policy.go", filepath.Join(dir, "pkg/link.go")); err != nil {
		t.Skip(err)
	}
	git(t, dir, "add", "pkg/link.go")
	git(t, dir, "commit", "-qm", "alias")
	code, out, stderr := invoke(t, dir, "challenge", "--files", "pkg/link.go", "--test-cmd", "true")
	if code != 1 || out != "" || !strings.Contains(stderr, "no eligible") {
		t.Fatal(code, out, stderr)
	}
}
