package proof

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (p Patch) testName() (string, error) {
	code := p.Code
	if p.Op == "append" {
		code = "package appended\n" + code
	}
	f, err := parser.ParseFile(token.NewFileSet(), p.File, code, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return "", err
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "// +build") {
				return "", errors.New("test directives are not allowed")
			}
		}
	}
	name := ""
	for _, decl := range f.Decls {
		if d, ok := decl.(*ast.GenDecl); ok && p.Op == "create" && d.Tok == token.IMPORT {
			continue
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || name != "" || fn.Recv != nil || fn.Body == nil || fn.Type.Params.NumFields() != 1 || fn.Type.Results != nil {
			return "", errors.New("expected a single new test function")
		}
		name = fn.Name.Name
	}
	suffix, ok := strings.CutPrefix(name, "Test")
	r, _ := utf8.DecodeRuneInString(suffix)
	if !ok || suffix == "" || name == "TestMain" || unicode.IsLower(r) {
		return "", errors.New("expected a new TestXxx function")
	}
	return name, nil
}

// Apply never truncates a file. The root confines access, and Lstat rejects
// even links that happen to resolve inside the checkout.
func (p Patch) Apply(dir string) (string, error) {
	if p.Op != "create" && p.Op != "append" {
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
	f, err := root.OpenFile(filepath.FromSlash(p.File), flags, 0644)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(code)
	return name, errors.Join(err, f.Close())
}
