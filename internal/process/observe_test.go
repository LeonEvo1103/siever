//go:build unix

package process

import (
	"strings"
	"testing"
)

func TestObserveCompleteStreamsAndTail(t *testing.T) {
	var lines []string
	output, err := Observe(t.Context(), t.TempDir(), `printf "early\n" >&2; printf "%080000d\n" 1; printf "last"`, func(line string) { lines = append(lines, line) })
	if err != nil || len(lines) != 3 || lines[0] != "early" || len(lines[1]) != 80000 || lines[2] != "last" || len(output) != 4096 || !strings.HasSuffix(output, "1\nlast") {
		t.Fatal(err, len(lines), len(output))
	}
}
