package gosource

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/types"
	"strconv"

	wire "github.com/lengzhao/vm/cap/abi"

	binary "github.com/lengzhao/binary"
)

func (s *Source) populateSchemas(a *wire.ABI) error {
	info := s.info
	if info == nil {
		info = &types.Info{Defs: map[*ast.Ident]types.Object{}}
		cfg := types.Config{IgnoreFuncBodies: true, Importer: &effectImporter{Importer: importer.Default()}, DisableUnusedImportCheck: true}
		if _, err := cfg.Check("contract", s.fs, []*ast.File{s.file}, info); err != nil {
			return err
		}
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
				if j != len(fn.Outputs)-1 || fn.ReturnsError {
					return fmt.Errorf("invalid error position")
				}
				fn.ReturnsError = true
				fn.Outputs = fn.Outputs[:j]
				break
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
