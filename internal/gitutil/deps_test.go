package gitutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkDepsRejectOutsideAndKeepTracked(t *testing.T) {
	root, tree := t.TempDir(), t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "node_modules")); err != nil {
		t.Skip(err)
	}
	if _, err := linkDeps(root, tree); err == nil {
		t.Fatal("accepted outside link")
	}
	tracked := filepath.Join(tree, "node_modules")
	if err := os.Mkdir(tracked, 0700); err != nil {
		t.Fatal(err)
	}
	if links, err := linkDeps(root, tree); err != nil || len(links) > 0 {
		t.Fatal(links, err)
	}
	if fi, err := os.Lstat(tracked); err != nil || !fi.IsDir() {
		t.Fatal(fi, err)
	}
}
