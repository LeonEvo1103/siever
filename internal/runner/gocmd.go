package runner

import (
	"regexp"
	"runtime"
	"strings"
)

// Keep shell quoting intact. A compound shell script is a custom runner, not
// a single go command whose flags we can safely rewrite.
var word = regexp.MustCompile(`^(?:[^ \t\n'"\\;&|<>()]+|'[^']*'|"(?:[^"\\]|\\.)*"|\\.)+`)
var assignment = regexp.MustCompile(`^[a-zA-Z_]\w*=`)

func words(script string) []string {
	var args []string
	for s := strings.TrimSpace(script); s != ""; {
		part := word.FindString(s)
		if part == "" {
			return nil
		}
		args = append(args, part)
		s = strings.TrimLeft(s[len(part):], " \t")
	}
	return args
}

type goCommand struct {
	prefix         string
	args, listArgs []string
}

func parseGo(script string) *goCommand {
	args := words(script)
	i := 0
	for i < len(args) && assignment.MatchString(args[i]) {
		i++
	}
	if len(args) < i+2 || args[i] != "go" || args[i+1] != "test" {
		return nil
	}
	g := &goCommand{prefix: strings.Join(args[:i+1], " ")}
	for args = args[i+2:]; len(args) > 0; {
		arg := args[0]
		args = args[1:]
		if arg == "-args" || arg == "--args" || arg == "--" {
			g.args = append(g.args, arg)
			g.args = append(g.args, args...)
			break
		}
		flag, _, hasValue := strings.Cut(arg, "=")
		if strings.HasPrefix(flag, "--") {
			flag = flag[1:]
		}
		switch flag {
		case "-count", "-test.count", "-coverprofile", "-coverpkg":
			if !hasValue && len(args) > 0 {
				args = args[1:]
			}
			continue
		case "-json", "-cover":
			continue
		case "-tags", "-mod", "-modfile", "-overlay", "-compiler", "-buildmode":
			if !hasValue && len(args) > 0 {
				arg += " " + args[0]
				args = args[1:]
			}
			g.listArgs = append(g.listArgs, arg)
		case "-race", "-asan", "-msan":
			g.listArgs = append(g.listArgs, arg)
		}
		g.args = append(g.args, arg)
	}
	return g
}

func (g *goCommand) list() string {
	return g.prefix + " list -e -json " + strings.Join(g.listArgs, " ") + " ./..."
}

func (g *goCommand) test(profile string) string {
	cmd := g.prefix + " test -json -count=1"
	if profile != "" {
		path := "'" + strings.ReplaceAll(profile, "'", "'\\''") + "'"
		if runtime.GOOS == "windows" {
			path = `"` + profile + `"`
		}
		cmd += " -coverpkg=./... -coverprofile=" + path
	}
	return strings.TrimSpace(cmd + " " + strings.Join(g.args, " "))
}

func (g *goCommand) build() string {
	out := []string{g.prefix, "test", "-run=^$"}
	for args := g.args; len(args) > 0; {
		arg := args[0]
		args = args[1:]
		name, _, value := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "--") && name != "--" {
			name = name[1:]
		}
		switch name {
		case "-run", "-test.run", "-bench", "-test.bench", "-fuzz":
			if !value && len(args) > 0 {
				args = args[1:]
			}
		case "-args", "--":
			return strings.Join(out, " ")
		default:
			out = append(out, arg)
		}
	}
	return strings.Join(out, " ")
}
