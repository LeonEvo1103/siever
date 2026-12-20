package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"siever/internal/runner"
)

func TestPriorityAndLanguage(t *testing.T) {
	rep := runner.Report{Results: []runner.Result{
		{ID: 1, Outcome: runner.Killed},
		{ID: 2, Outcome: runner.Survived, Proof: &runner.Proof{Status: "REJECTED", Detail: "still passed"}},
		{ID: 3, Outcome: runner.Survived, Proof: &runner.Proof{Status: "PROVEN", Diff: "test-patch\n"}},
	}}
	rep.Summary = runner.Summarize(rep.Results)
	for _, lang := range []string{"en", "zh"} {
		rep.Lang = lang
		for _, format := range []string{"markdown", "term", "json"} {
			var out bytes.Buffer
			if err := Write(&out, format, rep, false); err != nil {
				t.Fatal(err)
			}
			s := out.String()
			if format == "json" {
				var decoded runner.Report
				if err := json.Unmarshal(out.Bytes(), &decoded); err != nil || decoded.Results[0].ID != 3 || decoded.Results[1].ID != 2 || decoded.Results[2].ID != 1 || rep.Results[0].ID != 1 {
					t.Fatal(s, err)
				}
				for _, key := range []string{"model", "reasoning", "lang", "duration_ms", "baseline_tests_run", "usage"} {
					if !strings.Contains(s, `"`+key+`":`) {
						t.Fatal(key, s)
					}
				}
				continue
			}
			last := -1
			header, score := "Mutation report", "Semantic mutation score"
			if lang == "zh" {
				header, score = "变异测试报告", "语义变异得分"
			}
			for _, part := range []string{header, "3. PROVEN", "test-patch", "2. SURVIVED", "still passed", "1. KILLED", score, "33.3%"} {
				pos := strings.Index(s, part)
				if pos <= last {
					t.Fatal(part, s)
				}
				last = pos
			}
		}
	}
}
