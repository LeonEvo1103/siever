package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"siever/internal/mutant"
	"siever/internal/process"
)

type block struct {
	first, last, count int
}

type coverage struct {
	packages map[string]string // import path -> checkout-relative directory
	compiled map[string]bool
	blocks   map[string][]block
}

func loadCoverage(ctx context.Context, dir string, g *goCommand, profile string) (*coverage, error) {
	data, err := process.ShellOutput(ctx, dir, g.list())
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	c := &coverage{make(map[string]string), make(map[string]bool), make(map[string][]block)}
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var pkg struct {
			Dir, ImportPath   string
			GoFiles, CgoFiles []string
		}
		if err := dec.Decode(&pkg); err != nil {
			return nil, err
		}
		pkgDir, err := filepath.EvalSymlinks(pkg.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, pkgDir)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		rel = filepath.ToSlash(rel)
		c.packages[pkg.ImportPath] = rel
		for _, name := range append(pkg.GoFiles, pkg.CgoFiles...) {
			c.compiled[path.Join(rel, name)] = true
		}
	}
	if len(c.packages) == 0 {
		return nil, fmt.Errorf("go list returned no local packages")
	}
	f, err := os.Open(profile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return c, c.parse(f)
}

func (c *coverage) parse(r io.Reader) error {
	scan := bufio.NewScanner(r)
	if !scan.Scan() || !strings.HasPrefix(scan.Text(), "mode: ") {
		return fmt.Errorf("missing coverage mode")
	}
	for scan.Scan() {
		line := scan.Text()
		i := strings.LastIndexByte(line, ':')
		if i < 0 {
			return fmt.Errorf("invalid coverage record %q", line)
		}
		var b block
		var col, endCol, stmts int
		if _, err := fmt.Sscanf(line[i+1:], "%d.%d,%d.%d %d %d", &b.first, &col, &b.last, &endCol, &stmts, &b.count); err != nil {
			return fmt.Errorf("invalid coverage record %q: %w", line, err)
		}
		name := filepath.ToSlash(line[:i])
		if dir, ok := c.packages[path.Dir(name)]; ok {
			name = path.Join(dir, path.Base(name))
		}
		c.blocks[name] = append(c.blocks[name], b)
	}
	return scan.Err()
}

func (c *coverage) classify(file string, span mutant.Span) (Outcome, string) {
	if !c.compiled[file] {
		return Uncompiled, "file omitted by go list for this build"
	}
	// No overlapping block (for example a declaration) is not evidence of zero hits.
	overlap := false
	for _, b := range c.blocks[file] {
		if b.last < span.StartLine || b.first > span.EndLine {
			continue
		}
		if b.count > 0 {
			return "", ""
		}
		overlap = true
	}
	if overlap {
		return Uncovered, "no overlapping Go coverage block ran during baseline"
	}
	return "", ""
}
