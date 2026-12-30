package gosource

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"

	wire "github.com/lengzhao/vm/cap/abi"
)

// ExtractCallableABI rejects unsupported public signatures before code generation.
func ExtractCallableABI(code []byte) (*wire.ABI, error) {
	return NewSource(string(code)).CallableABI()
}
func (s *Source) CallableABI() (*wire.ABI, error) {
	a, err := s.extract()
	if err != nil {
		return nil, err
	}
	f := s.file
	if err = s.checkViews(a); err != nil {
		return nil, err
	}
	if err = CheckPackageState(f); err != nil {
		return nil, err
	}
	if err = s.populateSchemas(a); err != nil {
		return nil, err
	}
	if err = wire.ValidateCallable(a); err != nil {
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
	if wire.IsScalarType(name) {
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
