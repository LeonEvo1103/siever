package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"siever/internal/gitutil"
	"siever/internal/process"
)

var covLineRe = regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)

func runSingleTestCoverage(ctx context.Context, dir, pkg, testName, coverPkg string, prodFiles []string) (map[string]map[int]bool, error) {
	out := map[string]map[int]bool{}
	tmp, err := os.CreateTemp("", "siever-audit-cov-*.out")
	if err != nil {
		return out, err
	}
	profPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(profPath)

	tctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	args := []string{"test", "-count=1", "-run", "^" + regexp.QuoteMeta(testName) + "$", "-coverpkg=" + coverPkg, "-coverprofile=" + profPath, pkg}
	if err := process.Command(tctx, dir, "go", args...).Run(); err != nil {
		return out, err
	}

	raw, err := os.ReadFile(profPath)
	if err != nil {
		return out, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		m := covLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		count, _ := strconv.Atoi(m[4])
		if count <= 0 {
			continue
		}
		pathPart := m[1]
		matched := ""
		for _, pf := range prodFiles {
			if pathPart == pf || strings.HasSuffix(pathPart, "/"+pf) {
				matched = pf
				break
			}
		}
		if matched == "" {
			continue
		}
		s, _ := strconv.Atoi(m[2])
		e, _ := strconv.Atoi(m[3])
		if out[matched] == nil {
			out[matched] = map[int]bool{}
		}
		for ln := s; ln <= e; ln++ {
			out[matched][ln] = true
		}
	}
	return out, nil
}

func runProdRevertCheck(ctx context.Context, dir, base string, prodFiles, testPkgs []string) (map[string]string, bool) {
	verdicts := map[string]string{}
	// Revert ONLY modified non-test .go files back to base; delete newly-added non-test .go files not in base.
	for _, pf := range prodFiles {
		if err := process.Command(ctx, dir, "git", "cat-file", "-e", base+":"+pf).Run(); err == nil {
			_ = process.Command(ctx, dir, "git", "checkout", base, "--", pf).Run()
		} else {
			_ = os.Remove(filepath.Join(dir, filepath.FromSlash(pf)))
		}
	}
	// First check compilation
	bctx, bcancel := context.WithTimeout(ctx, 45*time.Second)
	bargs := append([]string{"test", "-run=^$"}, testPkgs...)
	berr := process.Command(bctx, dir, "go", bargs...).Run()
	bcancel()
	if berr != nil {
		return verdicts, true
	}
	// Run full tests on reverted prod code with -json
	tctx, tcancel := context.WithTimeout(ctx, 60*time.Second)
	defer tcancel()
	cmd := "go test -json -count=1 " + strings.Join(testPkgs, " ")
	_, _ = process.Observe(tctx, dir, cmd, func(line string) {
		var ev struct {
			Action, Test string
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Test == "" || strings.Contains(ev.Test, "/") {
			return
		}
		switch ev.Action {
		case "pass":
			if verdicts[ev.Test] != "FAIL_ON_REVERT" {
				verdicts[ev.Test] = "PASS_ON_REVERT"
			}
		case "fail":
			verdicts[ev.Test] = "FAIL_ON_REVERT"
		}
	})
	return verdicts, false
}

type poolMutant struct {
	ID       string
	Source   string
	File     string
	Line     int
	Original string
	Mutated  string
}

func loadMutantPool(expCDir, prID string, prodFiles []string) []poolMutant {
	prodSet := map[string]bool{}
	for _, pf := range prodFiles {
		prodSet[pf] = true
	}
	resolve := func(fn, id string) (string, bool) {
		if prodSet[fn] {
			return fn, true
		}
		if prefix, _, ok := strings.Cut(id, ":"); ok && prodSet[prefix] {
			return prefix, true
		}
		for full := range prodSet {
			if strings.HasSuffix(full, "/"+fn) {
				return full, true
			}
		}
		return "", false
	}

	var out []poolMutant
	seen := map[string]bool{}
	add := func(m poolMutant) {
		key := fmt.Sprintf("%s:%d:%s", m.File, m.Line, strings.TrimSpace(m.Mutated))
		if seen[key] || m.Original == "" || m.Mutated == "" || m.Original == m.Mutated {
			return
		}
		seen[key] = true
		out = append(out, m)
	}

	// 1. Load Arm 1 siever mutants (semantic)
	if b, err := os.ReadFile(filepath.Join(expCDir, "raw", "arm1_siever", prID+".json")); err == nil {
		var d struct {
			Results []struct {
				ID       int    `json:"id"`
				File     string `json:"file"`
				LineHint int    `json:"line_hint"`
				Original string `json:"original"`
				Mutated  string `json:"mutated"`
				Outcome  string `json:"outcome"`
			} `json:"results"`
		}
		if json.Unmarshal(b, &d) == nil {
			for _, r := range d.Results {
				if r.Outcome != "KILLED" && r.Outcome != "SURVIVED" {
					continue
				}
				if !prodSet[r.File] {
					continue
				}
				add(poolMutant{
					ID: fmt.Sprintf("siever#%d", r.ID), Source: "siever",
					File: r.File, Line: r.LineHint, Original: r.Original, Mutated: r.Mutated,
				})
			}
		}
	}

	// 2. Load Arm 3 gremlins_diff mutants (syntactic, KILLED + LIVED)
	if b, err := os.ReadFile(filepath.Join(expCDir, "raw", "gremlins_diff", prID+".json")); err == nil {
		var d struct {
			Files []struct {
				FileName  string `json:"file_name"`
				Mutations []struct {
					ID       string `json:"id"`
					Status   string `json:"status"`
					Original string `json:"original"`
					Mutated  string `json:"mutated"`
					Line     int    `json:"line"`
				} `json:"mutations"`
			} `json:"files"`
		}
		if json.Unmarshal(b, &d) == nil {
			for _, f := range d.Files {
				for _, m := range f.Mutations {
					if m.Status != "KILLED" && m.Status != "LIVED" {
						continue
					}
					rf, ok := resolve(f.FileName, m.ID)
					if !ok {
						continue
					}
					add(poolMutant{
						ID: m.ID, Source: "gremlins",
						File: rf, Line: m.Line, Original: m.Original, Mutated: m.Mutated,
					})
				}
			}
		}
	}

	if len(out) > 16 {
		out = out[:16]
	}
	return out
}

func runKillMatrix(ctx context.Context, repo gitutil.Repo, pool []poolMutant, testPkgs []string, newTestSet map[string]bool) []mutRecord {
	var records []mutRecord
	cmd := "go test -json -count=1 " + strings.Join(testPkgs, " ")
	buildArgs := append([]string{"test", "-run=^$"}, testPkgs...)

	for _, m := range pool {
		if ctx.Err() != nil {
			break
		}
		rec := mutRecord{ID: m.ID, Source: m.Source, File: m.File, Line: m.Line}
		_ = repo.WithTree(ctx, func(dir string) error {
			p := filepath.Join(dir, filepath.FromSlash(m.File))
			raw, err := os.ReadFile(p)
			if err != nil {
				rec.Status = "APPLY_ERROR"
				return nil
			}
			updated, ok := replaceSnippet(string(raw), m.Line, m.Original, m.Mutated)
			if !ok {
				rec.Status = "APPLY_ERROR"
				return nil
			}
			if err := os.WriteFile(p, []byte(updated), 0644); err != nil {
				rec.Status = "APPLY_ERROR"
				return nil
			}
			bctx, bcancel := context.WithTimeout(ctx, 30*time.Second)
			berr := process.Command(bctx, dir, "go", buildArgs...).Run()
			bcancel()
			if berr != nil {
				rec.Status = "COMPILE_ERROR"
				return nil
			}
			tctx, tcancel := context.WithTimeout(ctx, 45*time.Second)
			defer tcancel()
			exSet, newSet := map[string]bool{}, map[string]bool{}
			_, runErr := process.Observe(tctx, dir, cmd, func(line string) {
				var ev struct {
					Action, Test string
				}
				if json.Unmarshal([]byte(line), &ev) != nil || ev.Action != "fail" || ev.Test == "" {
					return
				}
				top := ev.Test
				if idx := strings.IndexByte(top, '/'); idx >= 0 {
					top = top[:idx]
				}
				if newTestSet[top] {
					newSet[top] = true
				} else {
					exSet[top] = true
				}
			})
			for k := range exSet {
				rec.KilledByExisting = append(rec.KilledByExisting, k)
			}
			for k := range newSet {
				rec.KilledByNew = append(rec.KilledByNew, k)
			}
			sort.Strings(rec.KilledByExisting)
			sort.Strings(rec.KilledByNew)
			if runErr != nil || len(rec.KilledByExisting)+len(rec.KilledByNew) > 0 {
				rec.Status = "KILLED"
			} else {
				rec.Status = "SURVIVED"
			}
			return nil
		})
		records = append(records, rec)
	}
	return records
}

func replaceSnippet(text string, line int, orig, mut string) (string, bool) {
	if !strings.Contains(orig, "\n") && line >= 1 {
		lines := strings.Split(text, "\n")
		if line <= len(lines) && strings.TrimRight(lines[line-1], "\r") == strings.TrimRight(orig, "\r") {
			lines[line-1] = mut
			return strings.Join(lines, "\n"), true
		}
	}
	if strings.Count(text, orig) == 1 {
		return strings.Replace(text, orig, mut, 1), true
	}
	return "", false
}

func classifyKillPower(newTests []newTestInfo, mutants []mutRecord, cov map[string]map[string]map[int]bool) {
	for i := range newTests {
		nt := &newTests[i]
		covered := 0
		for _, m := range mutants {
			if m.Status != "KILLED" && m.Status != "SURVIVED" {
				continue
			}
			if cov[nt.Name][m.File][m.Line] {
				covered++
			}
			killedByMe := false
			for _, t := range m.KilledByNew {
				if t == nt.Name {
					killedByMe = true
					break
				}
			}
			if killedByMe {
				nt.KilledMutants = append(nt.KilledMutants, m.ID)
				if len(m.KilledByExisting) == 0 {
					nt.SoleKilledMutants = append(nt.SoleKilledMutants, m.ID)
				}
			}
		}
		nt.CoveredMutants = covered
		switch {
		case len(nt.SoleKilledMutants) > 0:
			nt.KillClassification = "SOLE_KILLER"
		case len(nt.KilledMutants) > 0:
			nt.KillClassification = "REDUNDANT"
		case covered > 0:
			nt.KillClassification = "ZERO_KILL"
		default:
			nt.KillClassification = "NO_MUTANT_ON_COVERED_LINES"
		}
	}
}
