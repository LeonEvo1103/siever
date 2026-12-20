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

func (s Source) Replace(m Mutant) (string, int, error) {
	if s.Path != m.File {
		return "", 0, errors.New("file outside selected sources")
	}
	if m.Original == m.Mutated || strings.ContainsRune(m.Mutated, 0) {
		return "", 0, errors.New("unchanged or binary replacement")
	}
	i, line, err := locate(s.Text, m.Original, m.LineHint)
	if err != nil {
		return "", 0, err
	}
	if s.Changed != nil {
		last := line + strings.Count(strings.TrimSuffix(m.Original, "\n"), "\n")
		inside := false
		for _, h := range s.Changed {
			if line >= h.First && last <= h.Last {
				// Removing the final newline can join the next unchanged
				// line to the edited line, even with an in-range original.
				end := i + len(m.Original)
				if last == h.Last && end < len(s.Text) && s.Text[end-1] == '\n' {
					atBoundary := strings.HasSuffix(m.Mutated, "\n") ||
						(m.Mutated == "" && (i == 0 || s.Text[i-1] == '\n'))
					if !atBoundary {
						return "", 0, errors.New("replacement joins a line outside changed hunk")
					}
				}
				inside = true
				break
			}
		}
		if !inside {
			return "", 0, errors.New("original extends outside changed hunk")
		}
	}
	return s.Text[:i] + m.Mutated + s.Text[i+len(m.Original):], line, nil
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
