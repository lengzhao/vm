package gosource

import (
	_ "embed"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	wire "github.com/lengzhao/vm/cap/abi"
)

const sdkPath = "github.com/lengzhao/vm/contractapi"

//go:embed sdk.go.tmpl
var sdkDecls string

// sdkSymbol reports the public package-level surface accepted by source review.
func sdkSymbol(name string) bool {
	_, ok := sdkEffects[name]
	return name == "Object" || ok
}

type effectImporter struct {
	types.Importer
	sdk *types.Package
}

func (i *effectImporter) Import(path string) (*types.Package, error) {
	if path != sdkPath {
		return i.Importer.Import(path)
	}
	if i.sdk == nil {
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, "sdk.go", sdkDecls, 0)
		if err != nil {
			return nil, err
		}
		i.sdk, err = (&types.Config{IgnoreFuncBodies: true}).Check(path, fs, []*ast.File{f}, nil)
		if err != nil {
			return nil, err
		}
	}
	return i.sdk, nil
}

var sdkEffects = map[string]string{
	"BlockHeight": "", "BlockTime": "", "Sender": "", "ContractAddress": "", "OpenObject": "", "BalanceOf": "", "Object.Balance": "", "Object.ExpireHeight": "", "Object.Get": "", "Object.Owner": "", "Object.ID": "", "Object.Exists": "", "GetAs": "", "Encode": "", "Decode": "",
	"Log": "event", "Call": "writable call", "CallAs": "writable call", "CreateObject": "create", "Collect": "asset collection", "Transfer": "asset transfer", "Object.Deposit": "deposit", "Object.Withdraw": "withdraw", "Object.Renew": "renew", "Object.Set": "write", "SetAs": "write", "Object.Delete": "delete", "Object.Transfer": "asset transfer", "Object.Destroy": "destroy",
}

type effectNode struct {
	name    string
	callers []effectEdge
	next    *effectNode
	pos     token.Pos
	reason  string
}
type effectEdge struct {
	caller *effectNode
	pos    token.Pos
}

func resolveCall(info *types.Info, call *ast.CallExpr) types.Object {
	e := ast.Unparen(call.Fun)
	switch x := e.(type) {
	case *ast.IndexExpr:
		if id := baseIdent(x.X); id != nil && info.Instances[id].Type != nil {
			e = x.X
		}
	case *ast.IndexListExpr:
		e = x.X
	}
	if id := baseIdent(e); id != nil {
		return info.ObjectOf(id)
	}
	return nil
}
func baseIdent(e ast.Expr) *ast.Ident {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}
	return nil
}

func externalEffect(fn *types.Func) string {
	if fn.Pkg() == nil {
		return "dynamic dispatch"
	}
	name := fn.Name()
	if recv := fn.Signature().Recv(); recv != nil {
		name = types.TypeString(recv.Type(), func(*types.Package) string { return "" }) + "." + name
	}
	path := fn.Pkg().Path()
	if path == sdkPath {
		if reason, ok := sdkEffects[name]; ok {
			if reason == "" {
				return ""
			}
			return name + " (" + reason + ")"
		}
	}
	// Formatting arbitrary values can invoke user methods. Only allow known
	// scalar operations without callbacks.
	switch path + "." + name {
	case "errors.New", "strconv.Itoa", "strconv.Atoi", "strconv.FormatInt", "strconv.FormatUint", "strconv.ParseInt", "strconv.ParseUint", "strconv.FormatBool", "strconv.ParseBool", "math.Abs", "math.Min", "math.Max":
		return ""
	}
	return "unknown effect " + path + "." + name
}

func (s *Source) checkViews(a *wire.ABI) error {
	fs, file := s.fs, s.file
	roots := map[string]bool{}
	for _, f := range a.Functions {
		if f.View {
			roots[f.Name] = true
		}
	}
	if len(roots) == 0 {
		return nil
	}
	if s.info == nil {
		if err, local := s.CheckTypes(0); err != nil {
			return err
		} else if local != nil {
			return local
		}
	}
	info := s.info
	nodes := map[*types.Func]*effectNode{}
	var funcs []*ast.FuncDecl
	var views, queue []*effectNode
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok {
			n := &effectNode{name: f.Name.Name}
			nodes[info.Defs[f.Name].(*types.Func)] = n
			funcs = append(funcs, f)
			if f.Recv == nil && (roots[n.name] || n.name == "init") {
				views = append(views, n)
			}
		}
	}
	inspect := func(n *effectNode, body ast.Node) {
		if f, ok := body.(*ast.FuncDecl); ok && f.Body == nil {
			n.reason = "missing body"
			n.pos = f.Pos()
			queue = append(queue, n)
			return
		}
		ast.Inspect(body, func(x ast.Node) bool {
			c, ok := x.(*ast.CallExpr)
			if n.pos.IsValid() {
				return false
			}
			if loop, isRange := x.(*ast.RangeStmt); isRange {
				if _, iterator := info.TypeOf(loop.X).Underlying().(*types.Signature); iterator {
					n.reason = "dynamic iterator"
					n.pos = loop.X.Pos()
					queue = append(queue, n)
					return false
				}
			}
			if !ok || info.Types[c.Fun].IsType() {
				return true
			}
			switch obj := resolveCall(info, c).(type) {
			case *types.Builtin:
				if obj.Name() != "print" && obj.Name() != "println" {
					return true
				}
				n.reason = obj.Name()
			case *types.Func:
				if dst := nodes[obj.Origin()]; dst != nil {
					dst.callers = append(dst.callers, effectEdge{n, c.Pos()})
					return true
				}
				n.reason = externalEffect(obj.Origin())
			default:
				n.reason = "dynamic call"
			}
			if n.reason != "" {
				n.pos = c.Pos()
				queue = append(queue, n)
				return false
			}
			return true
		})
	}
	for _, f := range funcs {
		inspect(nodes[info.Defs[f.Name].(*types.Func)], f)
	}
	for _, init := range info.InitOrder {
		n := &effectNode{name: "package init"}
		views = append(views, n)
		inspect(n, init.Rhs)
	}
	// Reverse fixed point: a seed reaches every member of its recursive
	// component before convergence. Each caller receives one shortest witness.
	for i := 0; i < len(queue); i++ {
		dst := queue[i]
		for _, edge := range dst.callers {
			n := edge.caller
			if n.pos.IsValid() {
				continue
			}
			n.next = dst
			n.pos = edge.pos
			queue = append(queue, n)
		}
	}
	for _, root := range views {
		if !root.pos.IsValid() {
			continue
		}
		var path []string
		for n := root; n != nil; n = n.next {
			path = append(path, fmt.Sprintf("%s@%s", n.name, fs.PositionFor(n.pos, false)))
			if n.next == nil {
				path = append(path, n.reason)
			}
		}
		return fmt.Errorf("view effect: %s", strings.Join(path, " -> "))
	}
	return nil
}

// CheckTypes checks bodies even without view roots. Import failures
// indicate an unavailable local dependency, not a type error in the contract.
func (s *Source) CheckTypes(bits int) (typeErr, localErr error) {
	if s.info != nil && s.bits == bits {
		return nil, nil
	}
	file, err := s.Syntax()
	if err != nil {
		return err, nil
	}
	s.info = nil
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}, Instances: map[*ast.Ident]types.Instance{}}

	imp := &effectImporter{Importer: importer.Default()}
	if bits != 0 {
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err, nil
			}
			if _, err := imp.Import(path); err != nil {
				return nil, err
			}
		}
	}
	cfg := types.Config{Importer: imp, DisableUnusedImportCheck: bits == 0}
	if bits != 0 {
		arch := "wasm"
		if bits == 32 {
			arch = "386"
		}
		cfg.GoVersion = "go1.26"
		cfg.Sizes = types.SizesFor("gc", arch)
	}
	_, err = cfg.Check("contract", s.fs, []*ast.File{file}, info)
	if err == nil {
		s.info, s.bits = info, bits
	}
	return err, nil
}
