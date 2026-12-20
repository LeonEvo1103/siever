package mutant

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Mutant struct {
	File        string `json:"file"`
	LineHint    int    `json:"line_hint"`
	Original    string `json:"original"`
	Mutated     string `json:"mutated"`
	Category    string `json:"category"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
}

// locate considers overlapping matches. The hint can disambiguate repeated
// snippets only if exactly one occurrence starts within the allowed window.
func locate(text, snippet string, hint int) (int, int, error) {
	if snippet == "" {
		return 0, 0, errors.New("empty original")
	}
	var pos, line, nearbyPos, nearbyLine, total, nearby int
	for start, row := 0, 1; start < len(text); {
		i := strings.Index(text[start:], snippet)
		if i < 0 {
			break
		}
		pos = start + i
		line = row + strings.Count(text[start:pos], "\n")
		total++
		if hint > 0 && hint >= line-10 && hint <= line+10 {
			nearby++
			nearbyPos, nearbyLine = pos, line
		}
		start, row = pos+1, line
		if text[pos] == '\n' {
			row++
		}
	}
	switch {
	case total == 0:
		return 0, 0, errors.New("original not found")
	case total == 1:
		return pos, line, nil
	case nearby == 1:
		return nearbyPos, nearbyLine, nil
	default:
		return 0, 0, fmt.Errorf("ambiguous original (%d matches, %d near hint)", total, nearby)
	}
}

// Span is the inclusive location in the original snapshot, independent of
// line_hint and of any unchanged context used to disambiguate the edit.
type Span struct {
	StartLine, EndLine int
}

func (s Source) Replace(m Mutant) (string, Span, error) {
	if s.Path != m.File {
		return "", Span{}, errors.New("file outside selected sources")
	}
	if m.Original == m.Mutated || strings.ContainsRune(m.Mutated, 0) {
		return "", Span{}, errors.New("unchanged or binary replacement")
	}
	i, line, err := locate(s.Text, m.Original, m.LineHint)
	if err != nil {
		return "", Span{}, err
	}
	end := i + len(m.Original)
	// Include partial lines on either side. Removing a newline also changes
	// the next line if it joins the replacement.
	left := s.Text[strings.LastIndexByte(s.Text[:i], '\n')+1 : i]
	tail := s.Text[end:]
	var right string
	if !strings.HasSuffix(m.Original, "\n") || ((left != "" || m.Mutated != "") && !strings.HasSuffix(m.Mutated, "\n")) {
		if n := strings.IndexByte(tail, '\n'); n >= 0 {
			right = tail[:n+1]
		} else {
			right = tail
		}
	}
	lines := func(snippet string) []string {
		rows := strings.SplitAfter(left+snippet+right, "\n")
		if rows[len(rows)-1] == "" {
			rows = rows[:len(rows)-1]
		}
		return rows
	}
	old, newLines := lines(m.Original), lines(m.Mutated)
	for len(old) > 0 && len(newLines) > 0 && old[0] == newLines[0] {
		old, newLines = old[1:], newLines[1:]
		line++
	}
	for len(old) > 0 && len(newLines) > 0 && old[len(old)-1] == newLines[len(newLines)-1] {
		old, newLines = old[:len(old)-1], newLines[:len(newLines)-1]
	}
	span := Span{line, line + max(1, len(old)) - 1}
	if s.Changed != nil {
		inside := false
		for _, h := range s.Changed {
			if span.StartLine >= h.First && span.EndLine <= h.Last {
				inside = true
				break
			}
		}
		if !inside {
			return "", Span{}, errors.New("mutation extends outside changed hunk")
		}
	}
	return s.Text[:i] + m.Mutated + tail, span, nil
}

// Write uses the trusted tracked path and verifies that the isolated checkout
// matches the exact snapshot supplied to the generator.
func (s Source) Write(dir, replacement string) error {
	path := filepath.Join(dir, s.Path)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(data) != s.Text {
		return errors.New("worktree does not match source snapshot")
	}
	return os.WriteFile(path, []byte(replacement), info.Mode())
}

// ProposedDiff displays rejected edits as snippet-only diffs. No repository
// path or actual line number is implied when a patch failed to apply.
func (m Mutant) ProposedDiff() string {
	var b strings.Builder
	span := func(s string) string {
		if s == "" {
			return "0,0"
		}
		return fmt.Sprintf("1,%d", 1+strings.Count(strings.TrimSuffix(s, "\n"), "\n"))
	}
	fmt.Fprintf(&b, "--- original (proposed)\n+++ mutated (proposed)\n@@ -%s +%s @@\n", span(m.Original), span(m.Mutated))
	for _, part := range []struct{ sign, text string }{{"-", m.Original}, {"+", m.Mutated}} {
		if part.text == "" {
			continue
		}
		for _, line := range strings.Split(strings.TrimSuffix(part.text, "\n"), "\n") {
			fmt.Fprintln(&b, part.sign+line)
		}
	}
	return b.String()
}
