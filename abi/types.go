package abi

import (
	"fmt"
	binary "github.com/lengzhao/binary"
	"go/ast"
	"go/importer"
	"go/token"
	"go/types"
	"strconv"
)

// Signature checking needs imported types, not function bodies. SDK operations
// remain checked by the real builder against the bundled SDK.
type signatureImporter struct{ base types.Importer }

func (i signatureImporter) Import(path string) (*types.Package, error) {
	if path == "github.com/lengzhao/vm/contractapi" {
		p := types.NewPackage(path, "contractapi")
		// Object is an opaque business handle: usable by internal helpers but
		// never serializable as a public ABI value.
		objectName := types.NewTypeName(token.NoPos, p, "Object", nil)
		types.NewNamed(objectName, types.NewStruct([]*types.Var{types.NewVar(token.NoPos, p, "object", types.Typ[types.Uint8])}, nil), nil)
		p.Scope().Insert(objectName)
		p.MarkComplete()
		return p, nil
	}
	return i.base.Import(path)
}
func populateSchemas(a *ABI, fset *token.FileSet, f *ast.File) error {
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}}
	cfg := types.Config{IgnoreFuncBodies: true, Importer: signatureImporter{importer.Default()}, DisableUnusedImportCheck: true}
	if _, e := cfg.Check("contract", fset, []*ast.File{f}, info); e != nil {
		return e
	}
	funcs := map[string]*types.Signature{}
	for id, o := range info.Defs {
		if fn, ok := o.(*types.Func); ok {
			sig := fn.Type().(*types.Signature)
			if sig.Recv() == nil {
				funcs[id.Name] = sig
			}
		}
	}
	budget := 0
	for i := range a.Functions {
		fn := &a.Functions[i]
		sig := funcs[fn.Name]
		if sig == nil {
			return fmt.Errorf("missing signature %s", fn.Name)
		}
		if fn.Generic {
			return fmt.Errorf("generic exports unsupported")
		}
		if sig.Variadic() {
			return fmt.Errorf("variadic exports unsupported")
		}
		for j := range fn.Inputs {
			s, e := schemaFromType(sig.Params().At(j).Type(), 1, &budget, map[types.Type]bool{})
			if e != nil {
				return e
			}
			fn.Inputs[j].Schema = &s
		}
		for j := range fn.Outputs {
			t := sig.Results().At(j).Type()
			if types.Identical(t, types.Universe.Lookup("error").Type()) {
				fn.Outputs[j].Type = "error"
				continue
			}
			s, e := schemaFromType(t, 1, &budget, map[types.Type]bool{})
			if e != nil {
				return e
			}
			fn.Outputs[j].Schema = &s
		}
	}
	return nil
}
func schemaFromType(t types.Type, depth int, n *int, seen map[types.Type]bool) (binary.Schema, error) {
	t = types.Unalias(t)
	original := t
	*n++
	if depth > 32 || *n > 4096 {
		return binary.Schema{}, binary.ErrLimitExceeded
	}
	if seen[t] {
		return binary.Schema{}, binary.ErrUnsupportedType
	}
	seen[t] = true
	defer delete(seen, original)
	if named, ok := t.(*types.Named); ok {
		if types.NewMethodSet(named).Len() > 0 || types.NewMethodSet(types.NewPointer(named)).Len() > 0 {
			for _, name := range []string{"MarshalBinary", "UnmarshalBinary"} {
				if o, _, _ := types.LookupFieldOrMethod(named, true, nil, name); o != nil {
					return binary.Schema{}, binary.ErrUnsupportedType
				}
			}
		}
		t = named.Underlying()
	}
	s := binary.Schema{}
	switch x := t.(type) {
	case *types.Basic:
		s.Kind = x.Name()
		if s.Kind == "byte" {
			s.Kind = "uint8"
		}
		if s.Kind == "rune" {
			s.Kind = "int32"
		}
	case *types.Slice:
		s.Kind = "slice"
		e, err := schemaFromType(x.Elem(), depth+1, n, seen)
		s.Elem = &e
		return s, err
	case *types.Array:
		if x.Len() > 65536 {
			return s, binary.ErrLimitExceeded
		}
		s.Kind = "array"
		s.Len = uint32(x.Len())
		e, err := schemaFromType(x.Elem(), depth+1, n, seen)
		s.Elem = &e
		return s, err
	case *types.Struct:
		s.Kind = "struct"
		if x.NumFields() > 256 {
			return s, binary.ErrLimitExceeded
		}
		for i := 0; i < x.NumFields(); i++ {
			f := x.Field(i)
			if !f.Exported() || f.Embedded() {
				return s, binary.ErrUnsupportedType
			}
			tag := x.Tag(i)
			if hasBinaryTag(tag) {
				return s, binary.ErrUnsupportedType
			}
			e, err := schemaFromType(f.Type(), depth+1, n, seen)
			if err != nil {
				return s, err
			}
			s.Fields = append(s.Fields, binary.Field{Name: f.Name(), Type: e})
		}
		return s, nil
	default:
		return s, binary.ErrUnsupportedType
	}
	if e := binary.NewCodec(nil).CheckSchema(s); e != nil {
		return s, e
	}
	return s, nil
}
func hasBinaryTag(tag string) bool {
	for tag != "" {
		for len(tag) > 0 && tag[0] == ' ' {
			tag = tag[1:]
		}
		i := 0
		for i < len(tag) && tag[i] != ':' {
			i++
		}
		if i >= len(tag) {
			break
		}
		key := tag[:i]
		tag = tag[i+1:]
		if len(tag) == 0 || tag[0] != '"' {
			break
		}
		j := 1
		for j < len(tag) {
			if tag[j] == '\\' {
				j += 2
				continue
			}
			if tag[j] == '"' {
				break
			}
			j++
		}
		if j >= len(tag) {
			break
		}
		if _, e := strconv.Unquote(tag[:j+1]); e != nil {
			break
		}
		if key == "binary" {
			return true
		}
		tag = tag[j+1:]
	}
	return false
}
