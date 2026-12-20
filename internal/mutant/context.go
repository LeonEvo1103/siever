package mutant

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"siever/internal/gitutil"
)

func functions(s Source) []gitutil.Range {
	if !strings.HasSuffix(s.Path, ".go") {
		return nil
	}
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, s.Path, s.Text, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var ranges []gitutil.Range
	ast.Inspect(f, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			ranges = append(ranges, gitutil.Range{First: set.PositionFor(fn.Pos(), false).Line, Last: set.PositionFor(fn.End(), false).Line})
			return false
		}
		return true
	})
	return ranges
}

func Excerpts(sources []Source) []Excerpt {
	var out []Excerpt
	for _, s := range sources {
		if s.Changed == nil {
			out = append(out, Excerpt{File: s.Path, First: 1, Code: s.Text})
			continue
		}
		lines := strings.SplitAfter(s.Text, "\n")
		funcs := functions(s)
		var windows []gitutil.Range
		for _, h := range s.Changed {
			w := gitutil.Range{First: max(1, h.First-20), Last: min(len(lines), h.Last+20)}
			for _, fn := range funcs {
				if fn.First <= h.First && fn.Last >= h.Last {
					w = fn
					break
				}
			}
			windows = append(windows, w)
		}
		// A later fallback window can begin before a previous function.
		slices.SortFunc(windows, func(a, b gitutil.Range) int { return a.First - b.First })
		for len(windows) > 0 {
			w := windows[0]
			windows = windows[1:]
			for len(windows) > 0 && windows[0].First <= w.Last {
				w.Last = max(w.Last, windows[0].Last)
				windows = windows[1:]
			}
			e := Excerpt{File: s.Path, First: w.First, Code: strings.Join(lines[w.First-1:w.Last], "")}
			for _, h := range s.Changed {
				if h.First >= w.First && h.Last <= w.Last {
					e.Changed = append(e.Changed, [2]int{h.First, h.Last})
				}
			}
			out = append(out, e)
		}
	}
	return out
}
