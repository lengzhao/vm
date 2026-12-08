package security

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	cappolicy "github.com/lengzhao/vm/cap/policy"
)

// Reviewer 安全审查模块实现
type Reviewer struct {
	allowedKeywords map[string]bool
	allowedImports  map[string]bool
}

// NewSecurityReviewer 创建新的安全审查模块实例
func NewReviewer() *Reviewer {
	reviewer := &Reviewer{
		allowedKeywords: make(map[string]bool),
		allowedImports:  make(map[string]bool),
	}

	allowedKeywords := []string{
		"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "complex64", "complex128",
		"string", "bool", "byte", "rune",
		"const", "iota", "var", "type", "struct", "interface", "func",
		"if", "else", "for", "switch", "case", "default", "break", "continue", "fallthrough", "return",
		"package", "import", "nil", "true", "false",
		"len", "new", "make", "append", "copy", "delete",
	}

	for _, keyword := range allowedKeywords {
		reviewer.allowedKeywords[keyword] = true
	}

	allowedImports := []string{
		"fmt",
		"strconv",
		"math",
		"time",
		"errors",
		"github.com/lengzhao/vm/contractapi",
	}

	for _, imp := range allowedImports {
		reviewer.allowedImports[imp] = true
	}

	return reviewer
}

// Review 对合约源代码进行安全审查
func (s *Reviewer) Review(sourceCode string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", sourceCode, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return err
	}

	if err := ReviewRuntimeBoundary(file); err != nil {
		return err
	}

	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, "\"")
		if !s.IsImportAllowed(importPath) {
			return &cappolicy.SecurityError{
				Message:    "不允许的导入: " + importPath,
				ErrorType:  cappolicy.ImportNotAllowed,
				ImportPath: importPath,
			}
		}
	}

	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.VAR {
			continue
		}
		for _, spec := range genDecl.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			names := make([]string, 0, len(valueSpec.Names))
			for _, name := range valueSpec.Names {
				names = append(names, name.Name)
			}
			return &cappolicy.SecurityError{
				Message:   fmt.Sprintf("不允许包级可变全局变量: %s", strings.Join(names, ", ")),
				ErrorType: cappolicy.GlobalVarNotAllowed,
				Keyword:   "var",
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

// IsKeywordAllowed 检查关键字是否被允许
func (s *Reviewer) IsKeywordAllowed(keyword string) bool {
	dangerousKeywords := map[string]bool{
		"unsafe": true,
		"go":     true,
		"select": true,
		"chan":   true,
		"goto":   true,
		"map":    true,
		"cap":    true,
	}

	if dangerousKeywords[keyword] {
		return false
	}

	if s.allowedKeywords[keyword] {
		return true
	}

	return true
}

// IsImportAllowed 检查导入是否被允许
func (s *Reviewer) IsImportAllowed(importPath string) bool {
	return s.allowedImports[importPath]
}

// ReviewRuntimeBoundary keeps compiler-owned controls inaccessible to contract source.
// It also runs when optional language security checks are disabled.
func ReviewRuntimeBoundary(file *ast.File) error {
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
		if path != "github.com/lengzhao/vm/contractapi" {
			if path == "github.com/lengzhao/vm" || strings.HasPrefix(path, "github.com/lengzhao/vm/") {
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
	allowed := map[string]bool{"BlockHeight": true, "BlockTime": true, "Sender": true, "ContractAddress": true, "Log": true, "DefaultObject": true, "CreateObject": true, "OpenObject": true, "Call": true, "Encode": true, "Decode": true, "GetAs": true, "SetAs": true, "CallAs": true, "Object": true}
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
		case *ast.FuncDecl:
			if x.Recv == nil && x.Name.Name == "init" {
				boundaryErr = fmt.Errorf("contract init functions are not allowed")
			}
		case *ast.CompositeLit:
			if typ, ok := x.Type.(*ast.SelectorExpr); ok && typ.Sel.Name == "Object" {
				if owner, ok := typ.X.(*ast.Ident); ok && owner.Obj == nil && aliases[owner.Name] {
					boundaryErr = fmt.Errorf("construct Object through SDK factories")
				}
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Obj == nil && aliases[id.Name] && !allowed[x.Sel.Name] {
				boundaryErr = fmt.Errorf("contractapi runtime symbol is not allowed: %s", x.Sel.Name)
			}
		}
		return boundaryErr == nil
	})
	return boundaryErr
}
