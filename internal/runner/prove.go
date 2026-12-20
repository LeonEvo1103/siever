package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/process"
	"siever/internal/proof"
)

type Proof = proof.Proof

const defaultProveRuns = 3

func (c Config) proveRuns() int {
	if c.ProveRuns <= 0 {
		return defaultProveRuns
	}
	return c.ProveRuns
}

func (c Config) prove(ctx context.Context, in mutant.Input, r *Result, src mutant.Source) error {
	if !strings.HasSuffix(r.File, ".go") {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: "unsupported language for auto-prove"}
		return nil
	}
	if c.base.goCmd == nil {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: "auto-prove requires a go test command"}
		return nil
	}
	proofIn := in
	if err := c.Repo.WithTree(ctx, func(dir string) error {
		if targeted := proofCompanions(dir, src, r.Mutant.LineHint); len(targeted) > 0 {
			proofIn.Tests = targeted
		}
		return nil
	}); err != nil {
		return err
	}
	patch, err := proof.Propose(ctx, c.Provider, proofIn, r.ID, r.Diff, r.Review)
	if err != nil {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: err.Error()}
		return ctx.Err()
	}
	replacement, _, err := src.Replace(r.Mutant)
	if err != nil {
		return err
	}
	runs := c.proveRuns()
	var testDiff string
	for _, phase := range []string{"Green", "Red"} {
		err := c.Repo.WithTree(ctx, func(dir string) error {
			if phase == "Red" {
				if err := src.Write(dir, replacement); err != nil {
					return err
				}
			}
			name, err := patch.Apply(dir)
			if err != nil {
				r.Proof = &Proof{Status: proof.Rejected, Detail: err.Error()}
				return nil
			}
			if phase == "Green" {
				// Export only the test before either command can modify the tree.
				if patch.Op == "create" {
					if err := gitutil.IntentToAdd(ctx, dir, patch.File); err != nil {
						r.Proof = &Proof{Status: proof.Rejected, Detail: err.Error()}
						return nil
					}
				}
				testDiff, err = gitutil.Diff(ctx, dir, patch.File)
				if err != nil {
					return err
				}
			}
			r.Proof, err = c.checkTest(ctx, dir, phase, name, path.Dir(patch.File), runs)
			return err
		})
		if err != nil || r.Proof != nil {
			return err
		}
	}
	r.Proof = &Proof{
		Status:    proof.Proven,
		Diff:      testDiff,
		GreenRuns: runs,
		RedRuns:   runs,
		Detail:    fmt.Sprintf("test passed %d/%d on HEAD and failed %d/%d on mutant", runs, runs, runs, runs),
	}
	return nil
}

// proofCompanions gathers targeted *_test.go excerpts from the mutated Go file's
// package, centered around the mutated function so op:"edit" sees existing tests.
func proofCompanions(dir string, src mutant.Source, line int) []mutant.Excerpt {
	pkgDir := path.Dir(src.Path)
	diskDir := filepath.Join(dir, filepath.FromSlash(pkgDir))
	entries, err := os.ReadDir(diskDir)
	if err != nil {
		return nil
	}
	symbol := enclosingGoFunc(src.Path, src.Text, line)
	stem := strings.TrimSuffix(path.Base(src.Path), ".go")
	type cand struct {
		rank int
		rel  string
		text string
		at   int
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(diskDir, e.Name())
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(full)
		if err != nil || !utf8.Valid(b) || len(b) == 0 {
			continue
		}
		text := string(b)
		at := -1
		if symbol != "" {
			at = strings.Index(text, symbol)
		}
		rank := 2
		if strings.TrimSuffix(e.Name(), "_test.go") == stem {
			rank = 0
		} else if at >= 0 {
			rank = 1
		}
		rel := e.Name()
		if pkgDir != "." {
			rel = pkgDir + "/" + rel
		}
		cands = append(cands, cand{rank: rank, rel: rel, text: text, at: at})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].rel < cands[j].rel
	})
	const maxFile = 16 << 10
	const totalBudget = 24 << 10
	budget := totalBudget
	var out []mutant.Excerpt
	for _, c := range cands {
		if budget <= 0 || len(out) >= 2 {
			break
		}
		limit := min(maxFile, budget)
		ex := centeredExcerpt(c.rel, c.text, c.at, limit)
		out = append(out, ex)
		budget -= len(ex.Code)
	}
	return out
}

func enclosingGoFunc(file, text string, line int) string {
	if line <= 0 {
		return ""
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, text, 0)
	if err != nil {
		return ""
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		start := fset.Position(fn.Pos()).Line
		end := fset.Position(fn.End()).Line
		if line >= start && line <= end {
			return fn.Name.Name
		}
	}
	return ""
}

func centeredExcerpt(file, text string, at, limit int) mutant.Excerpt {
	if len(text) <= limit {
		return mutant.Excerpt{File: file, First: 1, Code: text}
	}
	start := 0
	if at > limit/3 {
		start = at - limit/3
		if nl := strings.LastIndexByte(text[:start], '\n'); nl >= 0 {
			start = nl + 1
		}
	}
	end := min(len(text), start+limit)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	return mutant.Excerpt{File: file, First: 1 + strings.Count(text[:start], "\n"), Code: text[start:end]}
}

// A failed check completes the proof with an explanation. Infrastructure
// errors and cancellation stop the run. Only a successful check returns nil,nil.
func (c Config) checkTest(ctx context.Context, dir, phase, name, testDir string, runs int) (*Proof, error) {
	failed, timeout, detail, err := runStep(ctx, dir, c.BuildCmd, c.Timeout)
	if err != nil {
		return nil, err
	}
	if failed {
		status := proof.Rejected
		if timeout {
			status = proof.Inconclusive
		}
		return &Proof{Status: status, Detail: phase + " compile check: " + detail}, nil
	}
	cmd := c.base.goCmd.test("")
	for attempt := 1; attempt <= runs; attempt++ {
		events := proofEvents{name: name, dir: testDir, packages: c.base.coverage.packages}
		check, cancel := context.WithTimeout(ctx, c.Timeout)
		log, err := process.Observe(check, dir, cmd, events.observe)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return &Proof{Status: proof.Inconclusive, Detail: fmt.Sprintf("%s (run %d/%d): %v", phase, attempt, runs, err)}, nil
		}
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return nil, err
		}
		if !events.valid(phase, err != nil) {
			want := "pass"
			if phase == "Red" {
				want = "fail"
			}
			detail := fmt.Sprintf("%s (run %d/%d): expected %s to run and %s\n%s", phase, attempt, runs, events.name, want, log)
			return &Proof{Status: proof.Rejected, Detail: detail}, nil
		}
	}
	return nil, nil
}

type proofEvents struct {
	name, dir                        string
	packages                         map[string]string
	ran, passed, failed, buildFailed bool
}

func (e *proofEvents) observe(line string) {
	var ev goEvent
	if json.Unmarshal([]byte(line), &ev) != nil {
		return
	}
	if ev.FailedBuild != "" || ev.Action == "build-fail" {
		e.buildFailed = true
	}
	dir, ok := e.packages[ev.Package]
	if !ok || dir != e.dir || ev.Test != e.name {
		return
	}
	switch ev.Action {
	case "run":
		e.ran = true
	case "pass":
		e.passed = true
	case "fail":
		e.failed = true
	}
}

func (e proofEvents) valid(phase string, failed bool) bool {
	if !e.ran || e.buildFailed {
		return false
	}
	if phase == "Green" {
		return !failed && e.passed && !e.failed
	}
	return failed && e.failed && !e.passed
}
