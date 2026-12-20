package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"siever/internal/filter"
	"siever/internal/mutant"
	"siever/internal/runner"
)

func TestFormats(t *testing.T) {
	rep := runner.Report{Provider: "mock", Requested: 1, Results: []runner.Result{{
		ID: 1, Outcome: runner.Survived, Line: 12,
		Mutant: mutant.Mutant{Title: "Fee \x1b[31mchange", File: "fee.go", Category: "boundary", Severity: "high"},
		Diff:   "@@ -12 +12 @@\n-return 1\n+return 0\n", Review: &filter.Review{ID: 1, Trigger: "Fee(0)", MissingTest: "Assert 1"},
	}}}
	rep.Summary = runner.Summarize(rep.Results)
	for _, format := range []string{"term", "markdown", "json"} {
		t.Run(format, func(t *testing.T) {
			var b bytes.Buffer
			if err := Write(&b, format, rep, true); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			if !strings.Contains(s, "SURVIVED") || !strings.Contains(s, "Fee(0)") || !strings.Contains(s, "Assert 1") || !strings.Contains(s, "@@ -12") {
				t.Fatal(s)
			}
			if strings.Contains(s, "\x1b[31m") || strings.Contains(s, "\x1b[") != (format == "term") {
				t.Fatal("wrong escape handling", s)
			}
			switch format {
			case "json":
				var r runner.Report
				if err := json.Unmarshal(b.Bytes(), &r); err != nil || r.Results[0].Diff != rep.Results[0].Diff || *r.Summary.Score != 0 {
					t.Fatal(err, s)
				}
			case "markdown":
				if !strings.Contains(s, "```diff\n") || !strings.Contains(s, "## 1. SURVIVED") {
					t.Fatal(s)
				}
			case "term":
				if !strings.Contains(s, "ALERT") || !strings.Contains(s, "0.0%") {
					t.Fatal(s)
				}
			}
		})
	}
	var b bytes.Buffer
	if err := Write(&b, "term", runner.Report{}, false); err != nil || !strings.Contains(b.String(), "N/A") || strings.Contains(b.String(), "ALERT") {
		t.Fatal(err, b.String())
	}
	if err := Write(&b, "xml", rep, false); err == nil {
		t.Fatal("accepted unknown format")
	}
}
