package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"siever/internal/filter"
	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/process"
	"siever/internal/proof"
	"siever/internal/provider"
)

type goEvent struct {
	Action      string `json:"Action"`
	Package     string `json:"Package"`
	Test        string `json:"Test"`
	FailedBuild string `json:"FailedBuild"`
}

func loadPackages(ctx context.Context, dir string) (map[string]string, error) {
	b, err := process.Command(ctx, dir, "go", "list", "-e", "-json", "./...").Output()
	if err != nil {
		return nil, err
	}
	out := string(b)
	absDir, _ := filepath.Abs(dir)
	if real, err := filepath.EvalSymlinks(absDir); err == nil {
		absDir = real
	}
	pkgs := map[string]string{}
	dec := json.NewDecoder(strings.NewReader(out))
	for {
		var p struct {
			ImportPath string
			Dir        string
		}
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if p.ImportPath == "" || p.Dir == "" {
			continue
		}
		pd := p.Dir
		if real, err := filepath.EvalSymlinks(pd); err == nil {
			pd = real
		}
		rel, err := filepath.Rel(absDir, pd)
		if err == nil {
			pkgs[p.ImportPath] = filepath.ToSlash(rel)
		}
	}
	return pkgs, nil
}

func applyLineMutation(text string, line int, orig, mutated string) (string, error) {
	lines := strings.Split(text, "\n")
	if line < 1 || line > len(lines) {
		return "", fmt.Errorf("line %d out of range", line)
	}
	idx := line - 1
	if lines[idx] == orig {
		lines[idx] = mutated
		return strings.Join(lines, "\n"), nil
	}
	if strings.TrimRight(lines[idx], "\r") == strings.TrimRight(orig, "\r") {
		lines[idx] = mutated
		return strings.Join(lines, "\n"), nil
	}
	return "", fmt.Errorf("line %d mismatch: got %q want %q", line, lines[idx], orig)
}

func proveCandidate(
	ctx context.Context,
	repo gitutil.Repo,
	p provider.Provider,
	src mutant.Source,
	fallbackTests []mutant.Excerpt,
	pkgMap map[string]string,
	testCmd string,
	id int,
	cand candidate,
	rev *filter.Review,
	runs int,
) (string, *proof.Proof, error) {
	replacement, err := applyLineMutation(src.Text, cand.Line, cand.Original, cand.Mutated)
	if err != nil {
		return "", &proof.Proof{Status: proof.Rejected, Detail: err.Error()}, nil
	}
	var mutDiff string
	var targetedTests []mutant.Excerpt
	var killedStandalone *proof.Proof
	standaloneCmd := strings.Replace(testCmd, "go test", "go test -count=1", 1)
	err = repo.WithTree(ctx, func(dir string) error {
		targetedTests = targetedCompanions(dir, src, cand.Line)
		if err := src.Write(dir, replacement); err != nil {
			return err
		}
		var err error
		mutDiff, err = gitutil.Diff(ctx, dir, src.Path)
		if err != nil {
			return err
		}
		// Mandatory standalone survivor verification: the mutant MUST pass the
		// existing test suite cleanly on HEAD before entering --prove.
		sctx, scancel := context.WithTimeout(ctx, 60*time.Second)
		slog, serr := process.Observe(sctx, dir, standaloneCmd, nil)
		scancel()
		if serr != nil {
			status := proof.Rejected
			prefix := "killed by existing tests on standalone verification:\n"
			if errors.Is(sctx.Err(), context.DeadlineExceeded) || errors.Is(serr, context.DeadlineExceeded) {
				status = proof.Inconclusive
				prefix = "standalone survivor verification timed out:\n"
			}
			killedStandalone = &proof.Proof{
				Status: status,
				Detail: prefix + slog,
			}
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	if killedStandalone != nil {
		return mutDiff, killedStandalone, nil
	}
	if len(targetedTests) == 0 {
		targetedTests = fallbackTests
	}
	in := mutant.Input{
		Sources: mutant.Excerpts([]mutant.Source{src}),
		Tests:   targetedTests,
		Lang:    "en",
	}
	patch, err := proof.Propose(ctx, p, in, id, mutDiff, rev)
	if err != nil {
		return mutDiff, &proof.Proof{Status: proof.Inconclusive, Detail: err.Error()}, ctx.Err()
	}

	jsonCmd := strings.Replace(testCmd, "go test", "go test -json -count=1", 1)
	buildCmd := strings.Replace(testCmd, "go test", "go test -run=^$", 1)

	var testDiff string
	for _, phase := range []string{"Green", "Red"} {
		var failedProof *proof.Proof
		err := repo.WithTree(ctx, func(dir string) error {
			if phase == "Red" {
				if err := src.Write(dir, replacement); err != nil {
					return err
				}
			}
			name, err := patch.Apply(dir)
			if err != nil {
				failedProof = &proof.Proof{Status: proof.Rejected, Detail: err.Error()}
				return nil
			}
			if phase == "Green" {
				if patch.Op == "create" {
					if err := gitutil.IntentToAdd(ctx, dir, patch.File); err != nil {
						failedProof = &proof.Proof{Status: proof.Rejected, Detail: err.Error()}
						return nil
					}
				}
				testDiff, err = gitutil.Diff(ctx, dir, patch.File)
				if err != nil {
					return err
				}
			}
			bctx, bcancel := context.WithTimeout(ctx, 60*time.Second)
			blog, berr := process.Observe(bctx, dir, buildCmd, nil)
			bcancel()
			if berr != nil {
				failedProof = &proof.Proof{Status: proof.Rejected, Detail: phase + " compile check: " + blog}
				return nil
			}
			testDir := path.Dir(patch.File)
			for attempt := 1; attempt <= runs; attempt++ {
				ran, passed, failed, buildFailed := false, false, false, false
				tctx, tcancel := context.WithTimeout(ctx, 60*time.Second)
				log, err := process.Observe(tctx, dir, jsonCmd, func(line string) {
					var ev goEvent
					if json.Unmarshal([]byte(line), &ev) != nil {
						return
					}
					if ev.FailedBuild != "" || ev.Action == "build-fail" {
						buildFailed = true
					}
					if d, ok := pkgMap[ev.Package]; ok && d == testDir && ev.Test == name {
						switch ev.Action {
						case "run":
							ran = true
						case "pass":
							passed = true
						case "fail":
							failed = true
						}
					}
				})
				tcancel()
				if errors.Is(err, context.DeadlineExceeded) {
					failedProof = &proof.Proof{Status: proof.Inconclusive, Detail: fmt.Sprintf("%s (run %d/%d): timeout", phase, attempt, runs)}
					return nil
				}
				var exitErr *exec.ExitError
				if err != nil && !errors.As(err, &exitErr) {
					return err
				}
				ok := false
				if ran && !buildFailed {
					if phase == "Green" {
						ok = err == nil && passed && !failed
					} else {
						ok = err != nil && failed && !passed
					}
				}
				if !ok {
					failedProof = &proof.Proof{Status: proof.Rejected, Detail: fmt.Sprintf("%s (run %d/%d): expected %s to %s\n%s", phase, attempt, runs, name, phase, log)}
					return nil
				}
			}
			return nil
		})
		if err != nil {
			return mutDiff, nil, err
		}
		if failedProof != nil {
			return mutDiff, failedProof, nil
		}
	}
	return mutDiff, &proof.Proof{
		Status:    proof.Proven,
		Diff:      testDiff,
		GreenRuns: runs,
		RedRuns:   runs,
		Detail:    fmt.Sprintf("test passed %d/%d on HEAD and failed %d/%d on mutant", runs, runs, runs, runs),
	}, nil
}

func targetedCompanions(dir string, src mutant.Source, line int) []mutant.Excerpt {
	pkgDir := path.Dir(src.Path)
	diskDir := filepath.Join(dir, filepath.FromSlash(pkgDir))
	entries, err := os.ReadDir(diskDir)
	if err != nil {
		return nil
	}
	sym := ""
	fset := token.NewFileSet()
	if f, err := parser.ParseFile(fset, src.Path, src.Text, 0); err == nil {
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name != nil {
				if line >= fset.Position(fn.Pos()).Line && line <= fset.Position(fn.End()).Line {
					sym = fn.Name.Name
					break
				}
			}
		}
	}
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
		b, err := os.ReadFile(filepath.Join(diskDir, e.Name()))
		if err != nil || !utf8.Valid(b) || len(b) == 0 {
			continue
		}
		text := string(b)
		at := -1
		if sym != "" {
			at = strings.Index(text, sym)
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
		cands = append(cands, cand{rank, rel, text, at})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].rel < cands[j].rel
	})
	budget := 24 << 10
	var out []mutant.Excerpt
	for _, c := range cands {
		if budget <= 0 || len(out) >= 2 {
			break
		}
		limit := min(16<<10, budget)
		text := c.text
		start := 0
		if len(text) > limit && c.at > limit/3 {
			start = c.at - limit/3
			if nl := strings.LastIndexByte(text[:start], '\n'); nl >= 0 {
				start = nl + 1
			}
		}
		end := min(len(text), start+limit)
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		out = append(out, mutant.Excerpt{File: c.rel, First: 1 + strings.Count(text[:start], "\n"), Code: text[start:end]})
		budget -= end - start
	}
	return out
}
