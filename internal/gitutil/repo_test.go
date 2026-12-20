package gitutil

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanupOnCallbackError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=Tests", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-qm", "start"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	ctx := t.Context()
	repo, err := Open(ctx, dir, "", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	expected := errors.New("injected failure")
	var parent string
	err = repo.WithTree(ctx, func(tree string) error {
		parent = filepath.Dir(tree)
		if err := os.WriteFile(filepath.Join(tree, "scratch"), []byte("temp"), 0600); err != nil {
			return err
		}
		return expected
	})
	if !errors.Is(err, expected) {
		t.Fatal(err)
	}
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Fatal("left staging files", err)
	}
	list, err := git(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil || strings.Count(string(list), "worktree ") != 1 {
		t.Fatal(string(list), err)
	}
}
