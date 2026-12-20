package runner

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type suite string

const (
	goSuite     suite = "go"
	rustSuite   suite = "rust"
	pytestSuite suite = "pytest"
	jestSuite   suite = "jest"
)

func detectSuite(cmd string) suite {
	if parseGo(cmd) != nil {
		return goSuite
	}
	args := words(cmd)
	for len(args) > 0 && assignment.MatchString(args[0]) {
		args = args[1:]
	}
	if len(args) == 0 {
		return ""
	}
	exe := filepath.Base(args[0])
	switch exe {
	case "pytest", "py.test":
		return pytestSuite
	case "python", "python3":
		if len(args) >= 3 && args[1] == "-m" && args[2] == "pytest" {
			return pytestSuite
		}
	case "cargo":
		if len(args) > 1 && args[1] == "test" {
			return rustSuite
		}
	case "jest", "jest.js":
		return jestSuite
	case "yarn", "npm", "npx", "pnpm", "node":
		for _, a := range args[1:] {
			if b := filepath.Base(a); b == "jest" || b == "jest.js" {
				return jestSuite
			}
		}
	}
	return ""
}

var (
	ansi          = regexp.MustCompile("\x1b\\[[0-9;]*[a-zA-Z]")
	rustPass      = regexp.MustCompile(`^test result: ok\.\s+(\d+) passed\b`)
	passed        = regexp.MustCompile(`\b(\d+) passed\b`)
	pytestSummary = regexp.MustCompile(`^(?:=+\s*)?\d+ (?:passed|skipped|failed|xfailed|xpassed|deselected|errors?|warnings?)\b`)
)

type goEvent struct {
	Action, Package, Test, FailedBuild string
}

type counter struct {
	kind  suite
	n     int
	empty bool
}

func (c *counter) observe(line string) {
	if c.kind == goSuite {
		var e goEvent
		if json.Unmarshal([]byte(line), &e) == nil && e.Test != "" && e.Action == "pass" {
			c.n++
		}
		return
	}
	line = strings.TrimSpace(ansi.ReplaceAllString(line, ""))
	// npm test can dispatch to Jest or to an unrelated test runner.
	if strings.HasPrefix(line, "Tests:") || strings.HasPrefix(line, "No tests found") {
		if c.kind == "" {
			c.kind = jestSuite
		}
	}
	c.empty = c.empty || strings.HasPrefix(line, "No tests found") || strings.Contains(line, "no tests ran")
	var m []string
	switch c.kind {
	case rustSuite:
		m = rustPass.FindStringSubmatch(line)
	case jestSuite:
		if strings.HasPrefix(line, "Tests:") {
			m = passed.FindStringSubmatch(line)
		}
	case pytestSuite:
		if pytestSummary.MatchString(line) {
			m = passed.FindStringSubmatch(line)
		}
	}
	if len(m) > 1 {
		n, _ := strconv.Atoi(m[1])
		c.n += n
	}
}
