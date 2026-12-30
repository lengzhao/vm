package gosource

import (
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
