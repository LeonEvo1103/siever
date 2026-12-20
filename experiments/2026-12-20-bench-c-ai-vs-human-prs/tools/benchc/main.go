// Experiment C harness for Arm 2 (direct_review) and Arm 3 (gremlins --diff + LLM).
// Reuses siever/internal/proof and siever/internal/provider without modifying siever.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"siever/internal/filter"
	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/process"
	"siever/internal/proof"
	"siever/internal/provider"
)

type armResult struct {
	ID            int            `json:"id"`
	File          string         `json:"file"`
	Line          int            `json:"line"`
	Title         string         `json:"title"`
	Severity      string         `json:"severity"`
	SourceID      string         `json:"source_id,omitempty"`
	Diff          string         `json:"diff"`
	Status        string         `json:"status"` // PROVEN, REJECTED, KILLED_BY_EXISTING, APPLY_ERROR, OUTSIDE_DIFF, INCONCLUSIVE
	StatusDetail  string         `json:"status_detail,omitempty"`
	Review        *filter.Review `json:"review,omitempty"`
	Proof         *proof.Proof   `json:"proof,omitempty"`
}

type armReport struct {
	Mode              string          `json:"mode"`
	PRID              string          `json:"pr_id"`
	Repo              string          `json:"repo"`
	Number            int             `json:"number"`
	Group             string          `json:"group"`
	Base              string          `json:"base"`
	Head              string          `json:"head"`
	ProdFiles         []string        `json:"prod_files"`
	TestCmd           string          `json:"test_cmd"`
	Provider          string          `json:"provider"`
	Model             string          `json:"model"`
	Reasoning         string          `json:"reasoning"`
	K                 int             `json:"k"`
	ProveRuns         int             `json:"prove_runs"`
	GremlinsLived     int             `json:"gremlins_lived,omitempty"`
	GremlinsTimedOut  bool            `json:"gremlins_timed_out,omitempty"`
	GremlinsExitCode  int             `json:"gremlins_exit_code,omitempty"`
	GremlinsMS        int64           `json:"gremlins_ms,omitempty"`
	ProposedCount     int             `json:"proposed_count"`
	SurvivedExisting  int             `json:"survived_existing"`
	ProvenCount       int             `json:"proven_count"`
	DiscoveryMS       int64           `json:"discovery_ms"`
	ProveMS           int64           `json:"prove_ms"`
	TotalMS           int64           `json:"total_ms"`
	DiscoveryUsage    *provider.Usage `json:"discovery_usage,omitempty"`
	ProveUsage        *provider.Usage `json:"prove_usage,omitempty"`
	Results           []armResult     `json:"results"`
}

var directSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["gaps"],
  "properties": {
    "gaps": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["file", "line_hint", "original", "mutated", "severity", "title", "reason", "trigger", "missing_test"],
        "properties": {
          "file": {"type": "string"},
          "line_hint": {"type": "integer"},
          "original": {"type": "string"},
          "mutated": {"type": "string"},
          "severity": {"type": "string", "enum": ["high", "medium", "low"]},
          "title": {"type": "string"},
          "reason": {"type": "string"},
          "trigger": {"type": "string"},
          "missing_test": {"type": "string"}
        }
      }
    }
  }
}`)

var selectSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["selected"],
  "properties": {
    "selected": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["index", "severity", "title", "reason", "trigger", "missing_test"],
        "properties": {
          "index": {"type": "integer"},
          "severity": {"type": "string", "enum": ["high", "medium", "low"]},
          "title": {"type": "string"},
          "reason": {"type": "string"},
          "trigger": {"type": "string"},
          "missing_test": {"type": "string"}
        }
      }
    }
  }
}`)

func main() {
	mode := flag.String("mode", "", "direct or gremlins")
	repoDir := flag.String("repo", "", "local git clone dir")
	prID := flag.String("pr-id", "", "e.g. P01_ai")
	repoName := flag.String("repo-name", "", "owner/name")
	prNum := flag.Int("number", 0, "PR number")
	group := flag.String("group", "", "ai or human")
	base := flag.String("base", "", "eval_base sha")
	head := flag.String("head", "", "eval_head sha")
	filesFlag := flag.String("files", "", "comma-separated prod files")
	pkgsFlag := flag.String("pkgs", "", "comma-separated go packages")
	testCmd := flag.String("test-cmd", "", "go test command")
	outPath := flag.String("out", "", "output json path")
	gremlinsOutDir := flag.String("gremlins-dir", "", "dir to save raw gremlins json/log")
	k := flag.Int("k", 4, "max findings")
	proveRuns := flag.Int("prove-runs", 3, "green/red repeat count")
	capSec := flag.Int("cap-sec", 420, "wall-clock cap in seconds")
	model := flag.String("model", "gpt-6.3-astra", "model")
	reasoning := flag.String("reasoning", "high", "reasoning")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*capSec)*time.Second)
	defer cancel()

	tStart := time.Now()
	prodFiles := splitCSV(*filesFlag)
	pkgs := splitCSV(*pkgsFlag)

	repo, err := gitutil.Open(ctx, *repoDir, *base, *head)
	if err != nil {
		fatalf("open repo: %v", err)
	}
	prov, err := provider.New(provider.Config{Name: "codex", Model: *model, Reasoning: *reasoning, Root: repo.Root})
	if err != nil {
		fatalf("provider: %v", err)
	}

	var sources []mutant.Source
	var companions []mutant.Excerpt
	var pkgMap map[string]string
	var prDiffText string
	err = repo.WithTree(ctx, func(dir string) error {
		var err error
		sources, err = mutant.Select(ctx, repo, dir, mutant.Selection{Files: prodFiles, MaxFiles: len(prodFiles)})
		if err != nil {
			return err
		}
		companions, err = mutant.Companions(ctx, dir, sources)
		if err != nil {
			return err
		}
		pkgMap, err = loadPackages(ctx, dir)
		if err != nil {
			return err
		}
		args := append([]string{"diff", "--no-color", "--unified=3", *base + "..." + *head, "--"}, prodFiles...)
		b, err := process.Command(ctx, dir, "git", args...).Output()
		if err == nil {
			prDiffText = string(b)
		}
		return nil
	})
	if err != nil {
		fatalf("prepare context: %v", err)
	}

	rep := armReport{
		Mode: *mode, PRID: *prID, Repo: *repoName, Number: *prNum, Group: *group,
		Base: *base, Head: *head, ProdFiles: prodFiles, TestCmd: *testCmd,
		Provider: "codex", Model: *model, Reasoning: *reasoning, K: *k, ProveRuns: *proveRuns,
	}

	switch *mode {
	case "direct":
		err = runDirect(ctx, repo, prov, sources, companions, pkgMap, prDiffText, *testCmd, *k, *proveRuns, &rep)
	case "gremlins":
		err = runGremlins(ctx, repo, prov, sources, companions, pkgMap, pkgs, *base, *testCmd, *gremlinsOutDir, *prID, *k, *proveRuns, &rep)
	default:
		fatalf("unknown mode %q", *mode)
	}
	rep.TotalMS = time.Since(tStart).Milliseconds()
	if err != nil && ctx.Err() == nil {
		fatalf("%s failed: %v", *mode, err)
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0755); err != nil {
		fatalf("mkdir: %v", err)
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(*outPath, append(b, '\n'), 0644); err != nil {
		fatalf("write out: %v", err)
	}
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
	fmt.Fprintf(os.Stderr, "benchc: "+format+"\n", args...)
	os.Exit(1)
}
