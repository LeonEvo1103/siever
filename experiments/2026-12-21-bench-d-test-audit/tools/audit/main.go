// Experiment D deterministic test-suite auditor for newly added Go tests.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"siever/internal/gitutil"
	"siever/internal/process"
)

type newTestInfo struct {
	Name                string   `json:"name"`
	File                string   `json:"file"`
	Pkg                 string   `json:"pkg"`
	Lines               int      `json:"lines"`
	Subtests            int      `json:"subtests"`
	Code                string   `json:"code"`
	DiffLinesHit        int      `json:"diff_lines_hit"`
	DiffLinesTotal      int      `json:"diff_lines_total"`
	ZeroDiffHit         bool     `json:"zero_diff_hit"`
	CoveredMutants      int      `json:"covered_mutants"`
	RevertVerdict       string   `json:"revert_verdict"` // COMPILE_FAIL_ON_REVERT, FAIL_ON_REVERT, PASS_ON_REVERT, NOT_RUN
	KilledMutants       []string `json:"killed_mutants"`
	SoleKilledMutants   []string `json:"sole_killed_mutants"`
	KillClassification  string   `json:"kill_classification"` // SOLE_KILLER, REDUNDANT, ZERO_KILL, NO_MUTANT_ON_COVERED_LINES
	Flags               []string `json:"flags"`
}

type mutRecord struct {
	ID               string   `json:"id"`
	Source           string   `json:"source"`
	File             string   `json:"file"`
	Line             int      `json:"line"`
	Status           string   `json:"status"` // KILLED, SURVIVED, COMPILE_ERROR, APPLY_ERROR
	KilledByExisting []string `json:"killed_by_existing"`
	KilledByNew      []string `json:"killed_by_new"`
}

type prAuditReport struct {
	PRID              string        `json:"pr_id"`
	Repo              string        `json:"repo"`
	Number            int           `json:"number"`
	Group             string        `json:"group"`
	ProdLines         int           `json:"prod_lines"`
	TestLines         int           `json:"test_lines"`
	TestToProdRatio   float64       `json:"test_to_prod_ratio"`
	NewTestCount      int           `json:"new_test_count"`
	ModifiedTestCount int           `json:"modified_test_count"`
	DiffProdLineCount int           `json:"diff_prod_line_count"`
	MutantsTested     int           `json:"mutants_tested"`
	RevertCompileFail bool          `json:"revert_compile_fail"`
	DurationMS        int64         `json:"duration_ms"`
	NewTests          []newTestInfo `json:"new_tests"`
	Mutants           []mutRecord   `json:"mutants"`
}

func main() {
	repoDir := flag.String("repo", "", "local git clone")
	prID := flag.String("pr-id", "", "P01_ai")
	repoName := flag.String("repo-name", "", "owner/repo")
	prNum := flag.Int("number", 0, "PR number")
	group := flag.String("group", "", "ai or human")
	base := flag.String("base", "", "eval_base")
	head := flag.String("head", "", "eval_head")
	prodFilesFlag := flag.String("prod-files", "", "csv")
	testFilesFlag := flag.String("test-files", "", "csv")
	pkgsFlag := flag.String("pkgs", "", "csv")
	prodLines := flag.Int("prod-lines", 0, "prod lines")
	testLines := flag.Int("test-lines", 0, "test lines")
	expCDir := flag.String("exp-c", "", "Experiment C dir for archived mutants")
	outPath := flag.String("out", "", "output json path")
	flag.Parse()

	t0 := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	prodFiles := splitCSV(*prodFilesFlag)
	testFiles := splitCSV(*testFilesFlag)
	pkgs := splitCSV(*pkgsFlag)

	repo, err := gitutil.Open(ctx, *repoDir, *base, *head)
	if err != nil {
		fatalf("open repo: %v", err)
	}

	// Collect all test packages (union of prod pkgs and test file dirs)
	pkgSet := map[string]bool{}
	for _, p := range pkgs {
		pkgSet[p] = true
	}
	for _, tf := range testFiles {
		d := path.Dir(tf)
		if d == "." {
			pkgSet["."] = true
		} else {
			pkgSet["./"+d] = true
		}
	}
	var testPkgs []string
	for p := range pkgSet {
		testPkgs = append(testPkgs, p)
	}
	sort.Strings(testPkgs)

	rep := prAuditReport{
		PRID: *prID, Repo: *repoName, Number: *prNum, Group: *group,
		ProdLines: *prodLines, TestLines: *testLines,
	}
	if *prodLines > 0 {
		rep.TestToProdRatio = float64(*testLines) / float64(*prodLines)
	}

	var diffLines map[string]map[int]bool
	var newTests []newTestInfo
	var testCovLines map[string]map[string]map[int]bool // testName -> file -> lines
	var allChangedNonTest []string

	err = repo.WithTree(ctx, func(dir string) error {
		var err error
		diffLines, err = changedProdLines(ctx, dir, *base, *head, prodFiles)
		if err != nil {
			return err
		}
		for _, ls := range diffLines {
			rep.DiffProdLineCount += len(ls)
		}
		// Find all non-test .go files modified in base...head so revert restores full prod changes cleanly
		out, err := process.Command(ctx, dir, "git", "diff", "--name-only", *base+"..."+*head).Output()
		if err == nil {
			for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") {
					allChangedNonTest = append(allChangedNonTest, f)
				}
			}
		}

		// Extract newly added and modified top-level TestXxx functions via go/parser
		newTests, rep.ModifiedTestCount = extractNewTests(ctx, dir, *base, testFiles, rep.DiffProdLineCount)
		rep.NewTestCount = len(newTests)

		// Check 1: Per-test diff coverage
		testCovLines = map[string]map[string]map[int]bool{}
		coverPkg := strings.Join(pkgs, ",")
		for i := range newTests {
			nt := &newTests[i]
			covMap, covErr := runSingleTestCoverage(ctx, dir, nt.Pkg, nt.Name, coverPkg, prodFiles)
			testCovLines[nt.Name] = covMap
			if covErr != nil {
				nt.DiffLinesHit = -1
				nt.ZeroDiffHit = false
				continue
			}
			hits := 0
			for f, ls := range diffLines {
				for ln := range ls {
					if covMap[f][ln] {
						hits++
					}
				}
			}
			nt.DiffLinesHit = hits
			nt.ZeroDiffHit = rep.DiffProdLineCount > 0 && hits == 0
		}

		// Check 2: Production-change revert check
		if len(newTests) > 0 && len(allChangedNonTest) > 0 {
			verdicts, compileFail := runProdRevertCheck(ctx, dir, *base, allChangedNonTest, testPkgs)
			rep.RevertCompileFail = compileFail
			for i := range newTests {
				if compileFail {
					newTests[i].RevertVerdict = "COMPILE_FAIL_ON_REVERT"
				} else if v, ok := verdicts[newTests[i].Name]; ok {
					newTests[i].RevertVerdict = v
				} else {
					newTests[i].RevertVerdict = "NOT_RUN"
				}
			}
		}
		return nil
	})
	if err != nil {
		fatalf("check1/2: %v", err)
	}

	// Check 3: Per-test kill matrix using already-archived Experiment C mutants (Arm 1 + Arm 3 gremlins_diff)
	pool := loadMutantPool(*expCDir, *prID, prodFiles)
	newTestSet := map[string]bool{}
	for _, nt := range newTests {
		newTestSet[nt.Name] = true
	}
	if len(newTests) > 0 && len(pool) > 0 {
		rep.Mutants = runKillMatrix(ctx, repo, pool, testPkgs, newTestSet)
		rep.MutantsTested = len(rep.Mutants)
		classifyKillPower(newTests, rep.Mutants, testCovLines)
	}

	for i := range newTests {
		nt := &newTests[i]
		if nt.ZeroDiffHit {
			nt.Flags = append(nt.Flags, "ZERO_DIFF_HIT")
		}
		if nt.RevertVerdict == "PASS_ON_REVERT" {
			nt.Flags = append(nt.Flags, "PASS_ON_REVERT")
		}
		if nt.KillClassification == "ZERO_KILL" {
			nt.Flags = append(nt.Flags, "ZERO_KILL")
		}
		if nt.KillClassification == "REDUNDANT" {
			nt.Flags = append(nt.Flags, "REDUNDANT")
		}
	}

	rep.NewTests = newTests
	rep.DurationMS = time.Since(t0).Milliseconds()
	if err := os.MkdirAll(filepath.Dir(*outPath), 0755); err != nil {
		fatalf("mkdir: %v", err)
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(*outPath, append(b, '\n'), 0644); err != nil {
		fatalf("write: %v", err)
	}
}

func isTopTest(fn *ast.FuncDecl) bool {
	if fn == nil || fn.Recv != nil || fn.Body == nil || fn.Type.Params.NumFields() != 1 || fn.Type.Results != nil {
		return false
	}
	suffix, ok := strings.CutPrefix(fn.Name.Name, "Test")
	r, _ := utf8.DecodeRuneInString(suffix)
	return ok && suffix != "" && fn.Name.Name != "TestMain" && !unicode.IsLower(r)
}

func parseTestFuncs(file, src string) map[string]struct {
	code     string
	lines    int
	subtests int
} {
	out := map[string]struct {
		code     string
		lines    int
		subtests int
	}{}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return out
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isTopTest(fn) {
			continue
		}
		s := fset.Position(fn.Pos()).Offset
		e := fset.Position(fn.End()).Offset
		if s < 0 || e > len(src) || s >= e {
			continue
		}
		code := src[s:e]
		sub := strings.Count(code, ".Run(")
		out[fn.Name.Name] = struct {
			code     string
			lines    int
			subtests int
		}{code: code, lines: 1 + strings.Count(code, "\n"), subtests: sub}
	}
	return out
}

func extractNewTests(ctx context.Context, dir, base string, testFiles []string, diffTotal int) ([]newTestInfo, int) {
	var out []newTestInfo
	modified := 0
	for _, tf := range testFiles {
		headBytes, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(tf)))
		if err != nil {
			continue
		}
		headFuncs := parseTestFuncs(tf, string(headBytes))
		baseBytes, err := process.Command(ctx, dir, "git", "show", base+":"+tf).Output()
		baseFuncs := map[string]struct {
			code     string
			lines    int
			subtests int
		}{}
		if err == nil {
			baseFuncs = parseTestFuncs(tf, string(baseBytes))
		}
		pkg := "."
		if d := path.Dir(tf); d != "." {
			pkg = "./" + d
		}
		var names []string
		for name := range headFuncs {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			hf := headFuncs[name]
			bf, existed := baseFuncs[name]
			if !existed {
				out = append(out, newTestInfo{
					Name: name, File: tf, Pkg: pkg, Lines: hf.lines, Subtests: hf.subtests,
					Code: hf.code, DiffLinesTotal: diffTotal,
					KillClassification: "NO_MUTANT_ON_COVERED_LINES",
				})
			} else if bf.code != hf.code {
				modified++
			}
		}
	}
	return out, modified
}

var hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func changedProdLines(ctx context.Context, dir, base, head string, prodFiles []string) (map[string]map[int]bool, error) {
	out := map[string]map[int]bool{}
	for _, pf := range prodFiles {
		b, err := process.Command(ctx, dir, "git", "diff", "--no-color", "-U0", base+"..."+head, "--", pf).Output()
		if err != nil {
			continue
		}
		lines := map[int]bool{}
		for _, l := range strings.Split(string(b), "\n") {
			m := hunkRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			start, _ := strconv.Atoi(m[1])
			cnt := 1
			if m[2] != "" {
				cnt, _ = strconv.Atoi(m[2])
			}
			for ln := start; ln < start+cnt; ln++ {
				lines[ln] = true
			}
		}
		out[pf] = lines
	}
	return out, nil
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "audit: "+format+"\n", args...)
	os.Exit(1)
}
