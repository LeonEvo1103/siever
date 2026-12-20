package gitutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Ignore absent dependencies, never replace tracked entries, and only link
// directories whose canonical location is strictly below the checkout root.
func linkDeps(root, tree string) (links []string, err error) {
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"node_modules", ".venv"} {
		dst := filepath.Join(tree, name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return links, err
		}
		src := filepath.Join(root, name)
		if _, err := os.Lstat(src); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return links, err
		}
		real, err := filepath.EvalSymlinks(src)
		if err != nil {
			return links, err
		}
		rel, err := filepath.Rel(root, real)
		if err != nil || rel == "." || !filepath.IsLocal(rel) || strings.EqualFold(strings.Split(filepath.ToSlash(rel), "/")[0], ".git") {
			return links, fmt.Errorf("unsafe dependency link %s", name)
		}
		info, err := os.Stat(real)
		if err != nil || !info.IsDir() {
			return links, fmt.Errorf("invalid dependency directory %s", name)
		}
		if err := os.Symlink(real, dst); err != nil {
			return links, err
		}
		links = append(links, dst)
	}
	return links, nil
}
