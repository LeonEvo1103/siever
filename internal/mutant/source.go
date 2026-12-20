// Package mutant selects source snapshots and validates exact replacement patches.
package mutant

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"siever/internal/gitutil"
)

type Source struct {
	Path    string
	Text    string
	Changed []gitutil.Range // nil in challenge mode
}

type Selection struct {
	Files    []string
	Target   string
	MaxFiles int
}

// Select reads only tracked regular files from the fresh checkout. Paths are
// relative to the repository root, even if --repo points to a subdirectory.
func Select(ctx context.Context, r gitutil.Repo, dir string, sel Selection) ([]Source, error) {
	local := func(p string) (string, error) {
		p = filepath.Clean(p)
		if filepath.IsAbs(p) {
			var err error
			if p, err = filepath.Rel(r.Root, p); err != nil {
				return "", err
			}
		}
		if !filepath.IsLocal(p) {
			return "", fmt.Errorf("path outside repo: %q", p)
		}
		return filepath.ToSlash(p), nil
	}
	target, err := local(sel.Target)
	if err != nil {
		return nil, err
	}
	want := make(map[string]int)
	for i, p := range sel.Files {
		path, err := local(p)
		if err != nil {
			return nil, err
		}
		want[path] = i
	}
	paths, err := r.Files(ctx, dir)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		gitutil.File
		size int64
	}
	var candidates []candidate
	for _, file := range paths {
		p := file.Path
		if p == "" || (target != "." && p != target && !strings.HasPrefix(p, target+"/")) {
			continue
		}
		if _, ok := want[p]; len(want) > 0 && !ok {
			continue
		}
		if _, ext := testStem(p); ext != "" || len(want) == 0 && !isSource(p) {
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, p))
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() && info.Size() > 0 {
			candidates = append(candidates, candidate{file, info.Size()})
		}
	}
	// Preserve explicit order. Otherwise prioritize substantial source files.
	sort.SliceStable(candidates, func(i, j int) bool {
		if len(want) > 0 {
			return want[candidates[i].Path] < want[candidates[j].Path]
		}
		return candidates[i].size > candidates[j].size
	})
	var sources []Source
	for _, c := range candidates {
		if len(sources) >= sel.MaxFiles {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(dir, c.Path))
		if err != nil {
			return nil, err
		}
		s := Source{Path: c.Path, Text: string(data)}
		if !utf8.Valid(data) || strings.ContainsRune(s.Text, 0) || strings.TrimSpace(s.Text) == "" {
			continue
		}
		if len(want) == 0 && strings.Contains(s.Text, "Code generated") && strings.Contains(s.Text, "DO NOT EDIT") {
			continue
		}
		if r.Base != "" {
			s.Changed, err = r.Changes(ctx, dir, c.File)
			if err != nil {
				return nil, err
			}
			if len(s.Changed) == 0 {
				continue
			}
		}
		sources = append(sources, s)
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("no eligible tracked source lines in selected files or diff")
	}
	return sources, nil
}

func isSource(path string) bool {
	rawStem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if strings.HasSuffix(rawStem, "Test") || strings.HasSuffix(rawStem, "Tests") || strings.HasSuffix(rawStem, "Spec") {
		return false
	}
	path = strings.ToLower(path)
	parts := strings.Split(path, "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return false
		}
		switch part {
		case "vendor", "node_modules", "third_party", "dist", "build", "target", "coverage", "test", "tests", "__tests__", "spec", "fixtures", "testdata":
			return false
		}
	}
	base := parts[len(parts)-1]
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for _, suffix := range []string{"_test", ".test", "_tests", ".tests", "_spec", ".spec", ".min", ".generated", ".gen", ".pb"} {
		if strings.HasSuffix(stem, suffix) {
			return false
		}
	}
	if strings.HasPrefix(stem, "test_") || strings.HasSuffix(base, ".d.ts") {
		return false
	}
	switch ext {
	case ".go", ".py", ".rs", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".vue", ".svelte", ".java", ".kt", ".kts", ".scala", ".cs", ".fs", ".c", ".cc", ".cpp", ".cxx", ".h", ".hpp", ".m", ".mm", ".swift", ".rb", ".php", ".lua", ".pl", ".sh", ".bash", ".dart", ".ex", ".exs", ".erl", ".hs", ".clj", ".jl", ".r", ".sol", ".zig", ".sql":
		return true
	}
	return false
}
