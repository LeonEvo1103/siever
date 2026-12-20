// Package runner orchestrates baseline, generation, isolated executions and review.
package runner

import (
	"siever/internal/filter"
	"siever/internal/mutant"
	"siever/internal/proof"
	"siever/internal/provider"
)

type Usage = provider.Usage

type Outcome string

const (
	Uncovered    Outcome = "UNCOVERED"
	Uncompiled   Outcome = "UNCOMPILED"
	Rejected     Outcome = "REJECTED"
	Killed       Outcome = "KILLED"
	Survived     Outcome = "SURVIVED"
	CompileError Outcome = "COMPILE_ERROR"
	ApplyError   Outcome = "APPLY_ERROR"
	Timeout      Outcome = "TIMEOUT"
	Equivalent   Outcome = "EQUIVALENT"
)

type Result struct {
	ID int `json:"id"`
	mutant.Mutant
	Proof      *Proof         `json:"proof,omitempty"`
	Line       int            `json:"line,omitempty"`
	EndLine    int            `json:"end_line,omitempty"`
	Outcome    Outcome        `json:"outcome"`
	DurationMS int64          `json:"duration_ms"`
	Diff       string         `json:"diff"`
	Detail     string         `json:"detail,omitempty"`
	Review     *filter.Review `json:"review,omitempty"`
}

type Summary struct {
	Total        int      `json:"total"`
	Killed       int      `json:"killed"`
	Timeout      int      `json:"timeout"`
	Survived     int      `json:"survived"`
	CompileError int      `json:"compile_error"`
	ApplyError   int      `json:"apply_error"`
	Equivalent   int      `json:"equivalent"`
	Uncovered    int      `json:"uncovered"`
	Uncompiled   int      `json:"uncompiled"`
	Rejected     int      `json:"rejected"`
	Proven       int      `json:"proven"`
	Valid        int      `json:"valid"`
	Score        *float64 `json:"score"` // percent, null for no scorable mutations
}

type Report struct {
	Head             string   `json:"head"`
	Base             string   `json:"base,omitempty"`
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	Reasoning        string   `json:"reasoning"`
	Lang             string   `json:"lang"`
	BaselineTestsRun *int     `json:"baseline_tests_run"`
	DurationMS       int64    `json:"duration_ms"`
	Usage            *Usage   `json:"usage"`
	Warnings         []string `json:"warnings,omitempty"`
	Filtered         bool     `json:"filtered"`
	Files            []string `json:"files"`
	TestCmd          string   `json:"test_cmd"`
	BuildCmd         string   `json:"build_cmd,omitempty"`
	BaselineMS       int64    `json:"baseline_ms"`
	TimeoutMS        int64    `json:"timeout_ms"`
	Requested        int      `json:"requested"`
	Summary          Summary  `json:"summary"`
	Results          []Result `json:"results"`
}

func Summarize(results []Result) Summary {
	s := Summary{Total: len(results)}
	for _, r := range results {
		switch r.Outcome {
		case Killed:
			s.Killed++
		case Timeout:
			s.Timeout++
		case Survived:
			s.Survived++
			if r.Proof != nil && r.Proof.Status == proof.Proven {
				s.Proven++
			}
		case Uncovered:
			s.Uncovered++
		case Uncompiled:
			s.Uncompiled++
		case Rejected:
			s.Rejected++
		case CompileError:
			s.CompileError++
		case ApplyError:
			s.ApplyError++
		case Equivalent:
			s.Equivalent++
		}
	}
	s.Valid = s.Killed + s.Timeout + s.Survived
	if s.Valid > 0 {
		score := 100 * float64(s.Killed+s.Timeout) / float64(s.Valid)
		s.Score = &score
	}
	return s
}
