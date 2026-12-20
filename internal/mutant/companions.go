package mutant

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"siever/internal/gitutil"
)

const testLimit = 4 << 10

func testStem(file string) (string, string) {
	base, ext := path.Base(file), path.Ext(file)
	name := strings.TrimSuffix(base, ext)
	switch ext {
	case ".go", ".py":
		if stem, ok := strings.CutSuffix(name, "_test"); ok {
			return stem, ext
		}
		if stem, ok := strings.CutPrefix(name, "test_"); ok && ext == ".py" {
			return stem, ext
		}
	case ".js", ".ts", ".jsx", ".tsx":
		for _, suffix := range []string{".test", ".spec"} {
			if stem, ok := strings.CutSuffix(name, suffix); ok {
				return stem, ext
			}
		}
	case ".rs":
		if strings.Contains("/"+file, "/tests/") {
			return name, ext
		}
	}
	return "", ""
}

var symbols = regexp.MustCompile(`\b(?:func(?:\s*\([^)]*\))?|fn|def|function|class|struct|type|const)\s+([A-Za-z_]\w*)`)
var excludedTests = regexp.MustCompile(`(^|/)(vendor|node_modules|third_party|\.venv|target)/`)

func references(s Source) *regexp.Regexp {
	names := []string{regexp.QuoteMeta(strings.TrimSuffix(path.Base(s.Path), path.Ext(s.Path)))}
	for _, m := range symbols.FindAllStringSubmatch(s.Text, -1) {
		names = append(names, m[1])
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `)\b`)
}

func testExcerpt(file, code string, at int) Excerpt {
	start := 0
	if at >= testLimit {
		start = strings.LastIndexByte(code[:at], '\n') + 1
		if at-start >= testLimit {
			start = at
		}
	}
	end := min(len(code), start+testLimit)
	for end < len(code) && !utf8.RuneStart(code[end]) {
		end--
	}
	return Excerpt{File: file, First: 1 + strings.Count(code[:start], "\n"), Code: code[start:end]}
}

// Companions reads the index of the clean checkout even in diff mode, so
// unchanged tests are eligible. Keep just the best two excerpts per source.
func Companions(ctx context.Context, dir string, sources []Source) ([]Excerpt, error) {
	files, err := (gitutil.Repo{}).Files(ctx, dir)
	if err != nil {
		return nil, err
	}
	type choice struct {
		rank    int
		excerpt Excerpt
	}
	top := make([][]choice, len(sources))
	refs := make([]*regexp.Regexp, len(sources))
	for i, s := range sources {
		refs[i] = references(s)
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stem, ext := testStem(f.Path)
		if ext == "" || excludedTests.MatchString(f.Path) {
			continue
		}
		var code string
		for i, s := range sources {
			if path.Ext(s.Path) != ext || s.Path == f.Path {
				continue
			}
			if code == "" {
				name := filepath.Join(dir, f.Path)
				fi, err := os.Lstat(name)
				if err != nil {
					return nil, err
				}
				if !fi.Mode().IsRegular() {
					break
				}
				b, err := os.ReadFile(name)
				if err != nil {
					return nil, err
				}
				if !utf8.Valid(b) || len(b) == 0 {
					break
				}
				code = string(b)
			}
			sameDir := path.Dir(f.Path) == path.Dir(s.Path)
			ref := refs[i].FindStringIndex(code)
			rank := 0
			switch {
			case stem == strings.TrimSuffix(path.Base(s.Path), ext):
				if !sameDir {
					rank = 1
				}
			case ref != nil:
				rank = 2
			case sameDir:
				rank = 3
			default:
				continue
			}
			if len(top[i]) == 2 && top[i][1].rank <= rank {
				continue
			}
			offset := 0
			if ref != nil {
				offset = ref[0]
			}
			top[i] = append(top[i], choice{rank, testExcerpt(f.Path, code, offset)})
			slices.SortStableFunc(top[i], func(a, b choice) int { return a.rank - b.rank })
			if len(top[i]) > 2 {
				top[i] = top[i][:2]
			}
		}
	}
	out := []Excerpt{}
	seen := map[string]bool{}
	budget := 16 << 10
	for n := range 2 {
		for _, choices := range top {
			if n >= len(choices) {
				continue
			}
			e := choices[n].excerpt
			if !seen[e.File] && len(e.Code) <= budget {
				out = append(out, e)
				budget -= len(e.Code)
				seen[e.File] = true
			}
		}
	}
	return out, nil
}
