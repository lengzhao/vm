package gas

import (
	"go/ast"
	"reflect"

	binary "github.com/lengzhao/binary"
)

func scalarReflect(name string) reflect.Type {
	switch name {
	case "bool":
		return reflect.TypeOf(false)
	case "int8":
		return reflect.TypeOf(int8(0))
	case "int16":
		return reflect.TypeOf(int16(0))
	case "int32", "rune":
		return reflect.TypeOf(int32(0))
	case "int64":
		return reflect.TypeOf(int64(0))
	case "uint8", "byte":
		return reflect.TypeOf(uint8(0))
	case "uint16":
		return reflect.TypeOf(uint16(0))
	case "uint32":
		return reflect.TypeOf(uint32(0))
	case "uint64":
		return reflect.TypeOf(uint64(0))
	}
	return nil
}
func scalarCodecGas(t reflect.Type, input bool) uint64 {
	var total uint64
	c := binary.NewCodec(func(n uint64) { total += n })
	s, _ := c.Schema(t)
	if input {
		c.CheckSchema(s)
		b, _ := binary.Marshal(reflect.Zero(t).Interface())
		c.Unmarshal(b, reflect.New(t).Interface())
	} else {
		c.Marshal(reflect.Zero(t).Interface())
	}
	return total
}
func signatureCodecGas(fn *ast.FuncDecl) (uint64, bool) {
	var cost uint64
	dynamic := false
	for _, entry := range []struct {
		list  *ast.FieldList
		input bool
	}{{fn.Type.Params, true}, {fn.Type.Results, false}} {
		if entry.list == nil {
			continue
		}
		for _, f := range entry.list.List {
			id, ok := f.Type.(*ast.Ident)
			if ok && id.Name == "error" && !entry.input {
				continue
			}
			if !ok {
				dynamic = true
				continue
			}
			t := scalarReflect(id.Name)
			if t == nil {
				// int/uint/float contracts are rejected by ABI validation. Preserve the
				// standalone source profiler's syntax-only behavior for these types.
				if id.Name != "int" && id.Name != "uint" && id.Name != "float32" && id.Name != "float64" {
					dynamic = true
				}
				continue
			}
			n := len(f.Names)
			if n == 0 {
				n = 1
			}
			cost += uint64(n) * scalarCodecGas(t, entry.input)
		}
	}
	return cost, dynamic
}
func usesDynamicCodec(node ast.Node, apiPkg string) bool {
	found := false
	if apiPkg == "" {
		return false
	}
	ast.Inspect(node, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch s.Sel.Name {
		case "Get", "Set", "Delete", "Destroy":
			found = true
		}
		owner, ok := s.X.(*ast.Ident)
		if !ok || owner.Name != apiPkg || owner.Obj != nil {
			return true
		}
		switch s.Sel.Name {
		case "Encode", "Decode", "GetAs", "SetAs", "CallAs", "Call", "BalanceOf", "Transfer", "Collect":
			found = true
		}
		return true
	})
	return found
}
