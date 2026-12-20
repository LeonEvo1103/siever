package mutant

import (
	"regexp"
	"strings"
)

var featureOption = regexp.MustCompile(`(?:^|\s)(?:--features(?:=|\s+)|-F(?:=|\s*))(?:'([^']*)'|"([^"]*)"|(\S+))`)

func enabled(cmd, name string) bool {
	for _, word := range strings.Fields(cmd) {
		if word == "--all-features" {
			return true
		}
	}
	for _, m := range featureOption.FindAllStringSubmatch(cmd, -1) {
		for _, f := range strings.Fields(strings.ReplaceAll(m[1]+m[2]+m[3], ",", " ")) {
			if f == name || strings.HasSuffix(f, "/"+name) {
				return true
			}
		}
	}
	return false
}

// InactiveFeature recognizes direct, positive feature attributes. Avoid
// guessing the meaning of compound cfg expressions or unrelated attributes.
func (s Source) InactiveFeature(span Span, cmd string) string {
	if !strings.HasSuffix(s.Path, ".rs") {
		return ""
	}
	type tok struct {
		value string
		line  int
	}
	var ts []tok
	last, line := 0, 1
	for _, pos := range tokens.FindAllStringIndex(s.Text, -1) {
		line += strings.Count(s.Text[last:pos[0]], "\n")
		last = pos[0]
		value := s.Text[pos[0]:pos[1]]
		if !strings.HasPrefix(value, "//") && !strings.HasPrefix(value, "/*") {
			ts = append(ts, tok{value, line})
		}
	}
	for i, t := range ts {
		if t.line > span.StartLine {
			break
		}
		if t.value != "#" || len(ts)-i < 9 {
			continue
		}
		a := ts[i:]
		if a[1].value != "[" || a[2].value != "cfg" || a[3].value != "(" || a[4].value != "feature" || a[5].value != "=" || !strings.HasPrefix(a[6].value, `"`) || a[7].value != ")" || a[8].value != "]" {
			continue
		}
		name := strings.Trim(a[6].value, `"`)
		if enabled(cmd, name) {
			continue
		}
		depth := 0
		for _, body := range a[9:] {
			if body.value == "{" {
				depth++
			}
			if body.value == "}" {
				depth--
			}
			if depth == 0 && (body.value == "}" || body.value == ";") {
				if span.StartLine >= a[8].line && span.EndLine <= body.line {
					return name
				}
				break
			}
		}
	}
	return ""
}
