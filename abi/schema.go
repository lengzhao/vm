package abi

import (
	"errors"
	"fmt"
	binary "github.com/lengzhao/binary"
	"go/ast"
	"go/parser"
	"go/token"
)

const SchemaVersion = 3

func IsScalarType(t string) bool {
	switch t {
	case "bool", "string", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune", "float32", "float64":
		return true
	}
	return false
}

// ValidateCallable applies the one shared type contract used by API and compiler.
func ValidateCallable(a *ABI) error {
	if a == nil || (a.Version != 2 && a.Version != SchemaVersion) {
		return fmt.Errorf("unsupported ABI version; require 2 or %d", SchemaVersion)
	}
	seen := map[string]bool{}
	for _, fn := range a.Functions {
		if (a.Version == SchemaVersion) != (fn.View != nil) {
			return fmt.Errorf("function %s: invalid view declaration for ABI v%d", fn.Name, a.Version)
		}
		if seen[fn.Name] || fn.Name == "" {
			return fmt.Errorf("duplicate or empty function name %q", fn.Name)
		}
		seen[fn.Name] = true
		if fn.Generic {
			return fmt.Errorf("function %s: generic exports are unsupported", fn.Name)
		}
		business := len(fn.Outputs)
		if business > 0 && fn.Outputs[business-1].Type == "error" {
			business--
		}
		if business > 1 {
			return fmt.Errorf("function %s: use a struct for multiple results", fn.Name)
		}
		for _, list := range [][]Parameter{fn.Inputs, fn.Outputs[:business]} {
			for _, p := range list {
				if p.Type == "error" {
					return fmt.Errorf("invalid error position")
				}
				s := p.Schema
				if s == nil {
					s = &binary.Schema{Kind: p.Type}
				}
				if s.Kind == "unit" || binary.NewCodec(nil).CheckSchema(*s) != nil {
					return fmt.Errorf("function %s: unsupported type %s", fn.Name, p.Type)
				}
			}
		}
	}
	return nil
}

// ExtractCallableABI rejects unsupported public signatures before code generation.
func ExtractCallableABI(code []byte) (*ABI, error) {
	a, err := ExtractABI(code)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", code, 0)
	if err != nil {
		return nil, err
	}
	if err = checkViews(a, fset, f); err != nil {
		return nil, err
	}
	if err = CheckPackageState(f); err != nil {
		return nil, err
	}
	if err = populateSchemas(a, fset, f); err != nil {
		return nil, err
	}
	if err = ValidateCallable(a); err != nil {
		return nil, err
	}
	// A package declaration must not redefine scalar names used by the generated ABI.
	for _, d := range f.Decls {
		var names []string
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						names = append(names, n.Name)
					}
				}
			}
		}
		for _, n := range names {
			if reservedPredeclared(n) {
				return nil, fmt.Errorf("reserved predeclared name is shadowed: %s", n)
			}
		}
	}
	return a, nil
}

func reservedPredeclared(name string) bool {
	if IsScalarType(name) {
		return true
	}
	switch name {
	case "error", "uintptr", "complex64", "complex128", "any", "comparable", "true", "false", "nil", "iota", "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "panic", "print", "println", "real", "recover":
		return true
	}
	return false
}

var ErrGlobalVariable = errors.New("contract global variables are not allowed")

// CheckPackageState applies to both original and linked contract files.
func CheckPackageState(f *ast.File) error {
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				return ErrGlobalVariable
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "init" {
				return fmt.Errorf("contract init functions are not allowed")
			}
		}
	}
	return nil
}
