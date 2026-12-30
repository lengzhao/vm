package gopolicy

import (
	"go/ast"
	"go/token"
	"strings"

	cappolicy "github.com/lengzhao/vm/cap/policy"
)

func reviewSyntax(file *ast.File) error {
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, "\"")
		switch importPath {
		case "fmt", "strconv", "math", "time", "errors", "github.com/lengzhao/vm/contractapi":
			continue
		default:
			return &cappolicy.SecurityError{
				Message:    "不允许的导入: " + importPath,
				ErrorType:  cappolicy.ImportNotAllowed,
				ImportPath: importPath,
			}
		}
	}

	var reviewErr error
	ast.Inspect(file, func(n ast.Node) bool {
		if reviewErr != nil {
			return false
		}

		switch x := n.(type) {
		case *ast.GoStmt:
			reviewErr = &cappolicy.SecurityError{
				Message:   "不允许的关键字: go",
				ErrorType: cappolicy.KeywordNotAllowed,
				Keyword:   "go",
			}
			return false
		case *ast.SelectStmt:
			reviewErr = &cappolicy.SecurityError{
				Message:   "不允许的关键字: select",
				ErrorType: cappolicy.KeywordNotAllowed,
				Keyword:   "select",
			}
			return false
		case *ast.ChanType:
			reviewErr = &cappolicy.SecurityError{
				Message:   "不允许的关键字: chan",
				ErrorType: cappolicy.KeywordNotAllowed,
				Keyword:   "chan",
			}
			return false
		case *ast.MapType:
			reviewErr = &cappolicy.SecurityError{
				Message:   "不允许的关键字: map",
				ErrorType: cappolicy.KeywordNotAllowed,
				Keyword:   "map",
			}
			return false
		case *ast.BranchStmt:
			if x.Tok == token.GOTO {
				reviewErr = &cappolicy.SecurityError{
					Message:   "不允许的关键字: goto",
					ErrorType: cappolicy.KeywordNotAllowed,
					Keyword:   "goto",
				}
				return false
			}
		case *ast.CallExpr:
			if ident, ok := x.Fun.(*ast.Ident); ok && ident.Name == "cap" {
				reviewErr = &cappolicy.SecurityError{
					Message:   "不允许的关键字: cap",
					ErrorType: cappolicy.KeywordNotAllowed,
					Keyword:   "cap",
				}
				return false
			}
		case *ast.SelectorExpr:
			if ident, ok := x.X.(*ast.Ident); ok && ident.Name == "unsafe" {
				reviewErr = &cappolicy.SecurityError{
					Message:   "不允许的关键字: unsafe",
					ErrorType: cappolicy.KeywordNotAllowed,
					Keyword:   "unsafe",
				}
				return false
			}
		}
		return true
	})

	return reviewErr
}
