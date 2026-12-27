package abi

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

// Scan all groups in source order so detached directives cannot disappear.
func viewDirectives(fs *token.FileSet, f *ast.File) (map[*ast.CommentGroup]token.Position, error) {
	entries := map[*ast.CommentGroup]bool{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.IsExported() && fn.Doc != nil {
			entries[fn.Doc] = true
		}
	}
	views := map[*ast.CommentGroup]token.Position{}
	for _, g := range f.Comments {
		for _, c := range g.List {
			if !strings.HasPrefix(c.Text, "//vm:") {
				continue
			}
			p := fs.PositionFor(c.Pos(), false)
			switch {
			case strings.TrimRight(c.Text, " \t") != "//vm:view":
				return nil, fmt.Errorf("%s: unknown VM directive %q", p, c.Text)
			case !entries[g]:
				return nil, fmt.Errorf("%s: //vm:view requires an adjacent exported package function", p)
			case views[g].Line != 0:
				return nil, fmt.Errorf("%s: duplicate //vm:view", p)
			}
			views[g] = p
		}
	}
	return views, nil
}

// Keep Go signatures intact for wrapper generation. Only business values
// appear in v3 outputs. Historical function JSON retains its original shape.
type signature Function
type wireFunction struct {
	signature
	Inputs       []Parameter `json:"inputs"`
	Outputs      []Parameter `json:"outputs"`
	ReturnsError bool        `json:"returns_error,omitempty"`
}

func (fn Function) MarshalJSON() ([]byte, error) {
	if fn.View == nil {
		return json.Marshal(signature(fn))
	}
	w := wireFunction{signature: signature(fn), Inputs: fn.Inputs, Outputs: fn.Outputs}
	if n := len(w.Outputs); n > 0 && w.Outputs[n-1].Type == "error" {
		w.ReturnsError = true
		w.Outputs = w.Outputs[:n-1]
	}
	if w.Inputs == nil {
		w.Inputs = []Parameter{}
	}
	if w.Outputs == nil {
		w.Outputs = []Parameter{}
	}
	return json.Marshal(w)
}

func (fn *Function) UnmarshalJSON(data []byte) error {
	var w wireFunction
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if w.View != nil {
		for _, p := range w.Outputs {
			if p.Type == "error" {
				return fmt.Errorf("error is not a business output")
			}
		}
	}
	if w.ReturnsError {
		if w.View == nil {
			return fmt.Errorf("returns_error requires ABI v3")
		}
		w.Outputs = append(w.Outputs, Parameter{Type: "error"})
	}
	*fn = Function(w.signature)
	fn.Inputs, fn.Outputs = w.Inputs, w.Outputs
	return nil
}
