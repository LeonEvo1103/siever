// Package report renders one set of ordered results in all output formats.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"siever/internal/runner"
)

func Write(w io.Writer, format string, r runner.Report, color bool) error {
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
	s := rep.Summary
	score := "N/A"
	if s.Score != nil {
		score = fmt.Sprintf("%.1f%%", *s.Score)
	}
	line("%ssiever · Mutation report%s", title, gap)
	line("Semantic mutation score %s  (%d/%d caught)%s", paint(score, "1", color), s.Killed+s.Timeout, s.Valid, gap)
	line("KILLED %d · TIMEOUT %d · SURVIVED %d · EQUIVALENT %d · COMPILE_ERROR %d · APPLY_ERROR %d%s",
		s.Killed, s.Timeout, s.Survived, s.Equivalent, s.CompileError, s.ApplyError, gap)
	skeptic := "off"
	if rep.Filtered {
		skeptic = "on"
	}
	line("Baseline passed in %d ms · Timeout %d ms · %s · %d/%d generated · Skeptic %s%s",
		rep.BaselineMS, rep.TimeoutMS, text(rep.Provider), s.Total, rep.Requested, skeptic, gap)
	revision := rep.Head
	if rep.Base != "" {
		revision = rep.Base + "..." + rep.Head
	}
	line("Revision %s · %s", text(revision), text(strings.Join(rep.Files, ", ")))
	if s.Survived > 0 {
		line("\n%s", paint(fmt.Sprintf("ALERT · Surviving mutations to review — %d", s.Survived), "1;31", color))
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
		line("\n%s%d. %s · %s%s", heading, r.ID, paint(string(r.Outcome), code, color), text(r.Title), gap)
		line("%s:%d · %s · %s · %d ms%s", text(r.File), row, text(r.Severity), text(r.Category), r.DurationMS, gap)
		line("%s", text(r.Explanation))
		if r.Review != nil {
			line("%sSkeptic — %s", gap, text(r.Review.Reason))
			if !r.Review.Equivalent {
				line("%sTrigger — %s", gap, text(r.Review.Trigger))
				line("%sMissing test — %s", gap, text(r.Review.MissingTest))
			}
		}
		if r.Outcome == runner.ApplyError {
			line("%sProposed snippet only (not applied)", gap)
		}
		if r.Diff != "" {
			block("diff", r.Diff)
		}
		if r.Detail != "" {
			block("text", r.Detail)
		}
	}
}
