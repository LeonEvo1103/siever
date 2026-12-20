package mutant

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

// Compare complete files so even a tiny replacement (such as "ok" ->
// "ok && n == 0") is evaluated in its real syntactic context.
func (s Source) CheckGuards(replacement string) error {
	var before, after guards
	if strings.HasSuffix(s.Path, ".go") {
		before = goGuards(s.Text, false)
		after = goGuards(replacement, true)
		if after.branches > before.branches {
			return errors.New("new if/else guard branch")
		}
	} else {
		before = tokenGuards(s.Text)
		after = tokenGuards(replacement)
	}
	// Swapping && with || or changing an existing boundary is allowed.
	if after.logical > before.logical {
		for expr, count := range after.exemptions {
			if count > before.exemptions[expr] {
				return errors.New("new &&/|| guard with a comparison, literal or method exemption")
			}
		}
	}
	return nil
}

type guards struct {
	branches, logical int
	exemptions        map[string]int
}

func logical(n ast.Node) bool {
	x, ok := n.(*ast.BinaryExpr)
	return ok && (x.Op == token.LAND || x.Op == token.LOR)
}

func inOperand(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		if logical(stack[i]) {
			return true
		}
		if _, ok := stack[i].(ast.Stmt); ok {
			return false
		}
	}
	return false
}

// An exemption must be new and inside a logical operand. Count occurrences by
// expression so deleting an unrelated comparison cannot hide an added guard.
func goGuards(code string, operandsOnly bool) guards {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "", code, parser.SkipObjectResolution)
	if err != nil {
		return tokenGuards(code)
	}
	g := guards{exemptions: make(map[string]int)}
	ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
		candidate := false
		switch x := n.(type) {
		case *ast.IfStmt:
			g.branches++
			if x.Else != nil {
				g.branches++
			}
		case *ast.BinaryExpr:
			if logical(x) {
				g.logical++
			}
			switch x.Op {
			case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
				candidate = true
			}
		case *ast.CallExpr, *ast.BasicLit:
			candidate = true
		case *ast.Ident:
			candidate = x.Name == "nil" || x.Name == "false" || x.Name == "true"
		}
		if candidate && (!operandsOnly || inOperand(stack)) {
			start, end := set.PositionFor(n.Pos(), false).Offset, set.PositionFor(n.End(), false).Offset
			g.exemptions[code[start:end]]++
		}
		return true
	})
	return g
}

// Consume quoted literals and comments before operators so their contents
// cannot introduce fake predicates. Also used for Rust brace matching.
var tokens = regexp.MustCompile(`//[^\n]*|(?s:/\*.*?\*/)|"(?:[^"\\]|\\.)*"|'(?:[^'\\\n]|\\.)*'|&&|\|\||==|!=|<=|>=|\w+|[^\s]`)
var identifier = regexp.MustCompile(`^[a-zA-Z_]\w*$`)

func tokenGuards(code string) guards {
	g := guards{exemptions: make(map[string]int)}
	prev := ""
	for _, t := range tokens.FindAllString(code, -1) {
		switch t {
		case "if", "else":
			g.branches++
		case "&&", "||":
			g.logical++
		case "==", "!=", "<", ">", "<=", ">=", "true", "false", "null", "nil":
			g.exemptions[t]++
		case "(":
			if identifier.MatchString(prev) {
				g.exemptions[prev+"("]++
			}
		default:
			if t[0] == '"' || t[0] == '\'' || t[0] >= '0' && t[0] <= '9' {
				g.exemptions[t]++
			}
		}
		prev = t
	}
	return g
}
