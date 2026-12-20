// Package report renders one set of ordered results in all output formats.
package report

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"siever/internal/proof"
	"siever/internal/runner"
)

func priority(r runner.Result) int {
	if r.Proof != nil && r.Proof.Status == proof.Proven {
		return 0
	}
	if r.Outcome == runner.Survived {
		return 1
	}
	return 2
}

func Write(w io.Writer, format string, r runner.Report, color bool) error {
	r.Results = slices.Clone(r.Results)
	slices.SortStableFunc(r.Results, func(a, b runner.Result) int { return cmp.Compare(priority(a), priority(b)) })
	var buf bytes.Buffer
	switch format {
	case "json":
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(r); err != nil {
			return err
		}
	case "markdown", "term":
		render(&buf, r, format == "markdown", color && format == "term")
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
	_, err := buf.WriteTo(w)
	return err
}

func paint(s, code string, color bool) string {
	if !color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Neither a model nor the test log should be able to issue terminal commands.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

func render(b *bytes.Buffer, rep runner.Report, md, color bool) {
	line := func(pattern string, args ...any) {
		fmt.Fprintf(b, pattern+"\n", args...)
	}
	title, heading, gap := "", "", ""
	if md {
		title, heading, gap = "# ", "## ", "\n"
	}
	text := func(s string) string {
		s = strings.Join(strings.Fields(clean(s)), " ")
		if md {
			s = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`").Replace(s)
		}
		return s
	}
	block := func(kind, s string) {
		s = strings.TrimSuffix(clean(s), "\n")
		if !md {
			line("%s", s)
			return
		}
		fence := "```"
		for strings.Contains(s, fence) {
			fence += "`"
		}
		line("\n%s%s\n%s\n%s", fence, kind, s, fence)
	}

	tr := func(en, zh string) string {
		if rep.Lang == "zh" {
			return zh
		}
		return en
	}
	s := rep.Summary
	line("%ssiever · %s%s", title, tr("Mutation report", "变异测试报告"), gap)
	if s.Survived > 0 {
		line("%s%s", paint(fmt.Sprintf(tr("ALERT · %d survivors · %d proven", "提醒 · %d 个存活变异 · %d 个已验证"), s.Survived, s.Proven), "1;31", color), gap)
	}
	for _, warning := range rep.Warnings {
		line("%s · %s%s", tr("Warning", "警告"), text(warning), gap)
	}
	for _, r := range rep.Results {
		code := "33"
		switch r.Outcome {
		case runner.Survived:
			code = "1;31"
		case runner.Killed:
			code = "32"
		case runner.Equivalent:
			code = "36"
		}
		row := r.Line
		if row == 0 {
			row = r.LineHint
		}
		status := string(r.Outcome)
		if priority(r) == 0 {
			status = proof.Proven
		}
		line("\n%s%d. %s · %s%s", heading, r.ID, paint(status, code, color), text(r.Title), gap)
		line("%s:%d · %s · %s · %d ms%s", text(r.File), row, text(r.Severity), text(r.Category), r.DurationMS, gap)
		line("%s", text(r.Explanation))
		if r.Review != nil {
			if !r.Review.Equivalent {
				line("%s%s — %s", gap, paint(tr("Trigger", "触发条件"), "1", color), text(r.Review.Trigger))
				line("%s%s — %s", gap, tr("Missing test", "缺失测试"), text(r.Review.MissingTest))
			}
			line("%s%s — %s", gap, tr("Skeptic", "复审意见"), text(r.Review.Reason))
		}
		if r.Diff != "" {
			label := tr("Mutation diff", "变异补丁")
			if r.Outcome == runner.ApplyError || r.Outcome == runner.Rejected {
				label = tr("Proposed snippet only (not applied)", "候选片段（未应用）")
			}
			line("%s%s", gap, label)
			block("diff", r.Diff)
		}
		if p := r.Proof; p != nil {
			if p.Status == proof.Proven {
				line("%s%s", gap, tr("Verified test patch · git apply", "已验证的测试补丁 · git apply"))
				block("diff", p.Diff)
			} else {
				line("%s%s · %s", gap, tr("Test proof", "测试验证"), text(p.Status))
				block("text", p.Detail)
			}
		}
		if r.Detail != "" {
			block("text", r.Detail)
		}
	}
	line("\n%s%s%s", heading, tr("Summary", "汇总"), gap)
	line("PROVEN %d · SURVIVED %d · KILLED %d · TIMEOUT %d · EQUIVALENT %d%s",
		s.Proven, s.Survived, s.Killed, s.Timeout, s.Equivalent, gap)
	line("UNCOVERED %d · UNCOMPILED %d · REJECTED %d · COMPILE_ERROR %d · APPLY_ERROR %d%s",
		s.Uncovered, s.Uncompiled, s.Rejected, s.CompileError, s.ApplyError, gap)
	tests := "?"
	if rep.BaselineTestsRun != nil {
		tests = fmt.Sprint(*rep.BaselineTestsRun)
	}
	skeptic := tr("off", "关")
	if rep.Filtered {
		skeptic = tr("on", "开")
	}
	line(tr("Baseline %s passed in %d ms · Timeout %d ms · Total %d ms%s", "基线通过 %s 项，用时 %d ms · 超时限制 %d ms · 总耗时 %d ms%s"),
		tests, rep.BaselineMS, rep.TimeoutMS, rep.DurationMS, gap)
	line(tr("%s · %d/%d generated · Skeptic %s%s", "%s · 已生成 %d/%d · 复审 %s%s"),
		text(rep.Provider+" "+rep.Model+" "+rep.Reasoning), s.Total, rep.Requested, skeptic, gap)
	if u := rep.Usage; u != nil {
		line(tr("Tokens · %d input · %d output%s", "词元 · 输入 %d · 输出 %d%s"), u.InputTokens, u.OutputTokens, gap)
	}
	revision := rep.Head
	if rep.Base != "" {
		revision = rep.Base + "..." + rep.Head
	}
	line("%s %s · %s%s", tr("Revision", "版本"), text(revision), text(strings.Join(rep.Files, ", ")), gap)
	score := "N/A"
	if s.Score != nil {
		score = fmt.Sprintf("%.1f%%", *s.Score)
	}
	line(tr("Semantic mutation score %s  (%d/%d caught)", "语义变异得分 %s（捕获 %d/%d）"), paint(score, "1", color), s.Killed+s.Timeout, s.Valid)
}
