package proof

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func isValidTestFunc(fn *ast.FuncDecl) bool {
	if fn == nil || fn.Recv != nil || fn.Body == nil || fn.Type.Params.NumFields() != 1 || fn.Type.Results != nil {
		return false
	}
	return isValidTestName(fn.Name.Name)
}

func isValidTestName(name string) bool {
	suffix, ok := strings.CutPrefix(name, "Test")
	r, _ := utf8.DecodeRuneInString(suffix)
	return ok && suffix != "" && name != "TestMain" && !unicode.IsLower(r)
}

func countDirectives(f *ast.File) int {
	n := 0
	for _, group := range f.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "// +build") {
				n++
			}
		}
	}
	return n
}

func countSkips(f *ast.File) int {
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "Skip", "Skipf", "SkipNow":
				n++
			}
		}
		return true
	})
	return n
}

func (p Patch) testName() (string, error) {
	code := p.Code
	if p.Op == "append" {
		code = "package appended\n" + code
	}
	f, err := parser.ParseFile(token.NewFileSet(), p.File, code, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return "", err
	}
	if countDirectives(f) > 0 {
		return "", errors.New("test directives are not allowed")
	}
	name := ""
	for _, decl := range f.Decls {
		if d, ok := decl.(*ast.GenDecl); ok && p.Op == "create" && d.Tok == token.IMPORT {
			continue
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || name != "" || !isValidTestFunc(fn) {
			return "", errors.New("expected a single new TestXxx function")
		}
		name = fn.Name.Name
	}
	if !isValidTestName(name) {
		return "", errors.New("expected a new TestXxx function")
	}
	if p.TestName != "" && p.TestName != name {
		return "", fmt.Errorf("test_name %q does not match function %q", p.TestName, name)
	}
	return name, nil
}

func (p Patch) validateEdit(orig, updated string, start, end int) (string, error) {
	origSet := token.NewFileSet()
	origFile, err := parser.ParseFile(origSet, p.File, orig, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return "", fmt.Errorf("parse original test file: %w", err)
	}
	newSet := token.NewFileSet()
	newFile, err := parser.ParseFile(newSet, p.File, updated, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return "", fmt.Errorf("parse edited test file: %w", err)
	}
	if countDirectives(newFile) > countDirectives(origFile) {
		return "", errors.New("test directives are not allowed")
	}
	if countSkips(newFile) > countSkips(origFile) {
		return "", errors.New("adding test skips is not allowed")
	}
	origTests := map[string]bool{}
	origSpecial := 0
	for _, decl := range origFile.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if fn.Name.Name == "init" || fn.Name.Name == "TestMain" {
			origSpecial++
		}
		if isValidTestFunc(fn) {
			origTests[fn.Name.Name] = true
		}
	}
	newTests := map[string]bool{}
	newSpecial := 0
	enclosingTest := ""
	for _, decl := range newFile.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if fn.Name.Name == "init" || fn.Name.Name == "TestMain" {
			newSpecial++
		}
		if isValidTestFunc(fn) {
			newTests[fn.Name.Name] = true
			fnStart := newSet.Position(fn.Pos()).Offset
			fnEnd := newSet.Position(fn.End()).Offset
			if start >= fnStart && end <= fnEnd {
				enclosingTest = fn.Name.Name
			}
		}
	}
	if newSpecial > origSpecial {
		return "", errors.New("adding init or TestMain is not allowed")
	}
	for name := range origTests {
		if !newTests[name] {
			return "", fmt.Errorf("edit removed existing test %q", name)
		}
	}
	if enclosingTest != "" {
		if p.TestName != "" && p.TestName != enclosingTest {
			return "", fmt.Errorf("test_name %q does not match edited function %q", p.TestName, enclosingTest)
		}
		return enclosingTest, nil
	}
	if !isValidTestName(p.TestName) || !newTests[p.TestName] {
		return "", errors.New("edit outside a TestXxx function must name an existing TestXxx in the file")
	}
	return p.TestName, nil
}

// Apply confines all writes to a repo-relative *_test.go inside dir, rejecting
// symlinks and Git metadata paths.
func (p Patch) Apply(dir string) (string, error) {
	if p.Op != "create" && p.Op != "append" && p.Op != "edit" {
		return "", errors.New("invalid test patch operation")
	}
	if !fs.ValidPath(p.File) || !filepath.IsLocal(p.File) || strings.ContainsAny(p.File, "\\:\x00") || !strings.HasSuffix(p.File, "_test.go") {
		return "", errors.New("expected a repo-relative *_test.go path")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	parts := strings.Split(p.File, "/")
	for i, part := range parts {
		if strings.EqualFold(part, ".git") {
			return "", errors.New("invalid Git metadata path")
		}
		fi, err := root.Lstat(filepath.Join(parts[:i+1]...))
		last := i == len(parts)-1
		if last && p.Op == "create" && os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 || (!last && !fi.IsDir()) || (last && !fi.Mode().IsRegular()) {
			return "", fmt.Errorf("unsafe test path component %q", part)
		}
	}
	rel := filepath.FromSlash(p.File)
	if p.Op == "edit" {
		if p.Old == "" {
			return "", errors.New("edit requires a non-empty old snippet")
		}
		if p.Code == p.Old {
			return "", errors.New("edit must change the test file")
		}
		rf, err := root.Open(rel)
		if err != nil {
			return "", err
		}
		raw, readErr := io.ReadAll(rf)
		if closeErr := rf.Close(); readErr != nil || closeErr != nil {
			return "", errors.Join(readErr, closeErr)
		}
		orig := string(raw)
		count := strings.Count(orig, p.Old)
		if count == 0 {
			return "", errors.New("old snippet not found in test file")
		}
		if count > 1 {
			return "", errors.New("old snippet matched multiple locations in test file")
		}
		idx := strings.Index(orig, p.Old)
		updated := orig[:idx] + p.Code + orig[idx+len(p.Old):]
		name, err := p.validateEdit(orig, updated, idx, idx+len(p.Code))
		if err != nil {
			return "", err
		}
		wf, err := root.OpenFile(rel, os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			return "", err
		}
		_, err = wf.WriteString(updated)
		return name, errors.Join(err, wf.Close())
	}
	name, err := p.testName()
	if err != nil {
		return "", err
	}
	flags := os.O_WRONLY
	code := strings.TrimSpace(p.Code) + "\n"
	if p.Op == "create" {
		flags |= os.O_CREATE | os.O_EXCL
	} else {
		flags |= os.O_APPEND
		code = "\n" + code
	}
	f, err := root.OpenFile(rel, flags, 0644)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(code)
	return name, errors.Join(err, f.Close())
}
