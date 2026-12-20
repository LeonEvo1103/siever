package gitutil

import (
	"context"
	"regexp"
	"strconv"
)

// Range is a 1-based inclusive range on the head side of a diff.
type Range struct{ First, Last int }

var hunkHeader = regexp.MustCompile(`(?m)^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,([0-9]+))? @@`)

func ranges(patch []byte) []Range {
	var out []Range
	for _, m := range hunkHeader.FindAllSubmatch(patch, -1) {
		first, _ := strconv.Atoi(string(m[1]))
		n := 1
		if len(m[2]) > 0 {
			n, _ = strconv.Atoi(string(m[2]))
		}
		if n > 0 {
			out = append(out, Range{First: first, Last: first + n - 1})
		}
	}
	return out
}

func (r Repo) Changes(ctx context.Context, dir string, file File) ([]Range, error) {
	args := []string{"diff", "--no-ext-diff", "--no-color", "--no-textconv", "--find-renames",
		"--unified=0", "--inter-hunk-context=0", r.Base + "..." + r.Head, "--", ":(literal)" + file.Path}
	if file.Previous != "" {
		args = append(args, ":(literal)"+file.Previous)
	}
	b, err := git(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	return ranges(b), nil
}
