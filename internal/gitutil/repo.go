// Package gitutil pins revisions and manages disposable, detached checkouts.
package gitutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"siever/internal/process"
)

type Repo struct {
	LinkDeps bool
	Root     string
	Head     string // resolved commit, never a moving ref
	Base     string // resolved base commit for three-dot diffs, if requested
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	// A checkout hook could write outside the sandbox or mutate the clean baseline.
	args = append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "color.ui=false"}, args...)
	return process.Output(ctx, dir, "", "git", args...)
}

func Open(ctx context.Context, dir, base, head string) (Repo, error) {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Repo{}, fmt.Errorf("find repository: %w", err)
	}
	r := Repo{Root: strings.TrimSuffix(string(top), "\n")}
	resolve := func(ref string) (string, error) {
		b, err := git(ctx, r.Root, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		if err != nil {
			return "", fmt.Errorf("resolve commit %q: %w", ref, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	if r.Head, err = resolve(head); err == nil && base != "" {
		r.Base, err = resolve(base)
	}
	return r, err
}

// WithTree owns the entire lifecycle. Never pass the run's canceled context to
// removal, and wait for worktree registration to finish even during SIGINT.
func (r Repo) WithTree(ctx context.Context, fn func(string) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	parent, err := process.TempDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(parent, "tree")
	added := false
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		makeWritable(dir)
		_, removeErr := git(cleanup, r.Root, "worktree", "remove", "--force", dir)
		if added && removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove worktree %s: %w", dir, removeErr))
		}
		makeWritable(parent)
		err = errors.Join(err, os.RemoveAll(parent))
	}()
	addCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
	defer cancel()
	if _, err := git(addCtx, r.Root, "worktree", "add", "--quiet", "--detach", dir, r.Head); err != nil {
		return fmt.Errorf("create worktree: %w", err)
	}
	added = true
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.LinkDeps {
		links, linkErr := linkDeps(r.Root, dir)
		defer func() {
			for _, link := range links {
				if fi, e := os.Lstat(link); e == nil && fi.Mode()&os.ModeSymlink != 0 {
					err = errors.Join(err, os.Remove(link))
				}
			}
		}()
		if linkErr != nil {
			return linkErr
		}
	}
	return fn(dir)
}

// File keeps both sides of a rename so an unchanged move cannot become a
// whole-file addition when restricting git diff to a single path.
type File struct {
	Path, Previous string
}

func (r Repo) Files(ctx context.Context, dir string) ([]File, error) {
	args := []string{"ls-files", "-z"}
	if r.Base != "" {
		args = []string{"diff", "--no-ext-diff", "--no-textconv", "--name-status", "--find-renames",
			"--diff-filter=AMTR", "-z", r.Base + "..." + r.Head, "--"}
	}
	data, err := git(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	var files []File
	fields := strings.Split(string(data), "\x00")
	for len(fields) > 1 {
		var f File
		if r.Base != "" {
			status := fields[0]
			fields = fields[1:]
			if strings.HasPrefix(status, "R") {
				f.Previous, fields = fields[0], fields[1:]
			}
		}
		if len(fields) < 2 {
			return nil, errors.New("incomplete Git path record")
		}
		f.Path, fields = fields[0], fields[1:]
		files = append(files, f)
	}
	return files, nil
}

func Diff(ctx context.Context, dir, path string) (string, error) {
	b, err := git(ctx, dir, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--unified=2",
		"--src-prefix=a/", "--dst-prefix=b/", "--", ":(literal)"+path)
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return "", errors.New("patch produced no git diff")
	}
	return string(b), nil
}

func IntentToAdd(ctx context.Context, dir, path string) error {
	_, err := git(ctx, dir, "add", "-N", "--", ":(literal)"+path)
	return err
}

// makeWritable restores owner rwx on directories created with 0000/0555 modes
// by test suites (e.g., permission-denied fixtures) so worktree cleanup succeeds.
// Never follows symlinks.
func makeWritable(root string) {
	var walk func(string)
	walk = func(p string) {
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return
		}
		if fi.IsDir() {
			if fi.Mode().Perm()&0700 != 0700 {
				_ = os.Chmod(p, fi.Mode().Perm()|0700)
			}
			entries, err := os.ReadDir(p)
			if err != nil {
				return
			}
			for _, e := range entries {
				if e.Type()&fs.ModeSymlink != 0 {
					continue
				}
				walk(filepath.Join(p, e.Name()))
			}
			return
		}
		if fi.Mode().Perm()&0200 == 0 {
			_ = os.Chmod(p, fi.Mode().Perm()|0200)
		}
	}
	walk(root)
}
