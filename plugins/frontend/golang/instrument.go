package golang

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
)

func instrument(sourceCode string) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", sourceCode, parser.ParseComments)
	if err != nil {
		return "", err
	}

	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "main" {
			return "", fmt.Errorf("contract source code should not contain main function")
		}
	}
	file.Name = ast.NewIdent("main")
	amount := uint64(1)

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body == nil || x.Name.Name == "main" {
				return true
			}
			x.Body.List = append([]ast.Stmt{consumeGasStmt(amount)}, x.Body.List...)
		case *ast.FuncLit:
			if x.Body != nil {
				x.Body.List = append([]ast.Stmt{consumeGasStmt(amount)}, x.Body.List...)
			}
		case *ast.ForStmt:
			if x.Body == nil {
				return true
			}
			x.Body.List = append([]ast.Stmt{consumeGasStmt(amount)}, x.Body.List...)
		case *ast.RangeStmt:
			if x.Body == nil {
				return true
			}
			x.Body.List = append([]ast.Stmt{consumeGasStmt(amount)}, x.Body.List...)
		}
		return true
	})

	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func consumeGasStmt(amount uint64) ast.Stmt {
	return &ast.ExprStmt{
		X: &ast.CallExpr{
			Fun: ast.NewIdent("__vmConsumeGas"),
			Args: []ast.Expr{
				&ast.BasicLit{Kind: token.INT, Value: fmt.Sprintf("%d", amount)},
			},
		},
	}
}
