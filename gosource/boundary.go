package gosource

import (
	"fmt"
	"go/ast"
	"strconv"
	"strings"
)

// ReviewRuntimeBoundary keeps compiler-owned controls inaccessible to contract source.
// It also runs when optional language security checks are disabled.
func (s *Source) ReviewRuntimeBoundary() error {
	if s.reviewed {
		return s.boundaryErr
	}
	s.boundaryErr = s.reviewBoundary()
	s.reviewed = true
	return s.boundaryErr
}

func (s *Source) reviewBoundary() error {
	file, err := s.Syntax()
	if err != nil {
		return err
	}
	if err := CheckPackageState(file); err != nil {
		return err
	}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:") {
				return fmt.Errorf("contract compiler directives are not allowed")
			}
		}
	}
	aliases := map[string]bool{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return err
		}
		if path == "unsafe" {
			return fmt.Errorf("unsafe can bypass the runtime boundary")
		}
		if path != sdkPath {
			if path == "github.com/lengzhao/vm" || strings.HasPrefix(path, "github.com/lengzhao/vm") {
				return fmt.Errorf("contract may only import the public contractapi SDK, not %q", path)
			}
			continue
		}
		name := "contractapi"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			return fmt.Errorf("contractapi dot import is not allowed")
		}
		aliases[name] = true
	}

	var boundaryErr error
	ast.Inspect(file, func(n ast.Node) bool {
		if boundaryErr != nil {
			return false
		}
		switch x := n.(type) {
		case *ast.Ident:
			if strings.HasPrefix(x.Name, "__vm") || x.Name == "recover" {
				boundaryErr = fmt.Errorf("reserved runtime identifier: %s", x.Name)
			}
		case *ast.CompositeLit:
			if typ, ok := x.Type.(*ast.SelectorExpr); ok && typ.Sel.Name == "Object" {
				if owner, ok := typ.X.(*ast.Ident); ok && owner.Obj == nil && aliases[owner.Name] {
					boundaryErr = fmt.Errorf("construct Object through SDK factories")
				}
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Obj == nil && aliases[id.Name] && !sdkSymbol(x.Sel.Name) {
				boundaryErr = fmt.Errorf("contractapi runtime symbol is not allowed: %s", x.Sel.Name)
			}
		}
		return boundaryErr == nil
	})
	return boundaryErr
}
