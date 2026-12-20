package runner

import (
	"strings"
	"testing"

	"siever/internal/mutant"
)

func TestTestCounts(t *testing.T) {
	for _, tc := range []struct {
		cmd, log string
		kind     suite
		want     int
	}{
		{"go test ./...", `{"Action":"pass","Package":"example"}
{"Action":"pass","Test":"TestOne"}
{"Action":"pass","Test":"TestOne/sub"}
{"Action":"skip","Test":"TestSkip"}`, goSuite, 2},
		{"cargo test --locked", "test result: ok. 2 passed; 1 ignored\ntest result: ok. 0 passed\ntest result: ok. 12 passed", rustSuite, 14},
		{"npm test", "\x1b[32mTests:\x1b[0m 1 skipped, 44 passed, 45 total", jestSuite, 44},
		{"npx jest", "Tests: 8 skipped, 8 total", jestSuite, 0},
		{"jest", "No tests found, exiting with code 0", jestSuite, 0},
		{"pytest -q", "2 passed in 0.2s", pytestSuite, 2},
		{"python3 -m pytest", "==== 2 skipped, 4 passed in 0.1s ====", pytestSuite, 4},
		{".venv/bin/pytest", "0 passed", pytestSuite, 0},
		{"py.test", "no tests ran", pytestSuite, 0},
		{"npm test", "All good", "", 0},
		{"make check", "checking 4 passed files", "", 0},
	} {
		c := counter{kind: detectSuite(tc.cmd)}
		for _, line := range strings.Split(tc.log, "\n") {
			c.observe(line)
		}
		if c.kind != tc.kind || c.n != tc.want {
			t.Errorf("%s: %+v", tc.cmd, c)
		}
	}
}

func TestGoTargetsAndFlags(t *testing.T) {
	g := parseGo("CGO_ENABLED=0 go test -count 7 -tags='a b' -json -run '^TestFoo$' ./sub/... ./other")
	if g == nil || g.test("") != "CGO_ENABLED=0 go test -json -count=1 -tags='a b' -run '^TestFoo$' ./sub/... ./other" || g.build() != "CGO_ENABLED=0 go test -run=^$ -tags='a b' ./sub/... ./other" || !strings.Contains(g.list(), "-tags='a b'") || !strings.Contains(g.test("cover.out"), "-coverpkg=./... -coverprofile=") {
		t.Fatal(g)
	}
	for _, script := range []string{"go test ./... && echo yes", "go test ./... | cat", "go test ./...; true", "echo go test"} {
		if parseGo(script) != nil {
			t.Fatal(script)
		}
	}
}

func TestCoverageBlocks(t *testing.T) {
	c := coverage{packages: map[string]string{"example.com/a/v2/sub": "sub"}, compiled: map[string]bool{"sub/a.go": true}, blocks: make(map[string][]block)}
	if err := c.parse(strings.NewReader("mode: atomic\nexample.com/a/v2/sub/a.go:2.3,5.1 4 0\nexample.com/a/v2/sub/a.go:5.2,8.9 2 1\n")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		a, b int
		want Outcome
	}{{3, 3, Uncovered}, {2, 4, Uncovered}, {3, 5, ""}, {10, 10, ""}, {7, 7, ""}} {
		if got, _ := c.classify("sub/a.go", mutant.Span{StartLine: tc.a, EndLine: tc.b}); got != tc.want {
			t.Errorf("%v: %s", tc, got)
		}
	}
	if got, _ := c.classify("sub/b.go", mutant.Span{}); got != Uncompiled {
		t.Fatal(got)
	}
	for _, bad := range []string{"", "mode: set\nno filename", "mode: set\np/f.go:bad"} {
		if c.parse(strings.NewReader(bad)) == nil {
			t.Fatal(bad)
		}
	}
}

func TestProofRequiresExactTestAndPackage(t *testing.T) {
	for _, tc := range []struct {
		events     string
		green, red bool
	}{
		{`{"Action":"pass","Test":"TestAdded","Package":"a"}`, true, false},
		{`{"Action":"fail","Test":"TestAdded","Package":"a"}`, false, true},
		{`{"Action":"fail","Test":"TestOther","Package":"a"}`, false, false},
		{`{"Action":"fail","Test":"TestAdded","Package":"other"}`, false, false},
		{`{"Action":"fail","Test":"TestAdded","Package":"a"}
{"Action":"build-fail"}`, false, false},
		{`{"Action":"skip","Test":"TestAdded","Package":"a"}`, false, false},
	} {
		e := proofEvents{name: "TestAdded", dir: "sub", packages: map[string]string{"a": "sub", "other": "b"}}
		e.observe(`{"Action":"run","Test":"TestAdded","Package":"a"}`)
		for _, line := range strings.Split(tc.events, "\n") {
			e.observe(line)
		}
		if e.valid("Green", false) != tc.green || e.valid("Red", true) != tc.red || e.valid("Red", false) || e.valid("Green", true) {
			t.Fatal(tc, e)
		}
	}
}
