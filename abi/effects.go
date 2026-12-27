package abi

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

const sdkPath = "github.com/lengzhao/vm/contractapi"

// SDK signatures only. TestEffectSurface checks against the bundled SDK.
const sdkDecls = `package contractapi
type Object struct{ object byte }
func BlockHeight() uint64
func BlockTime() uint64
func Sender() string
func ContractAddress() string
func Log(name string, fields ...any)
func Call(address, function string, args ...any) ([]byte, error)
func DefaultObject() Object
func OpenObject(id string) Object
func CreateObject(id string) (Object, error)
func (o Object) Get(key string) ([]byte, bool, error)
func (o Object) Set(key string, value []byte) error
func (o Object) Delete(key string) error
func (o Object) Owner() (string, error)
func (o Object) Transfer(owner string) error
func (o Object) Destroy() error
func Encode[T any](value T) ([]byte, error) { panic("stub") }
func Decode[T any](data []byte) (T, error) { panic("stub") }
func GetAs[T any](object Object, key string) (T, bool, error) { panic("stub") }
func SetAs[T any](object Object, key string, value T) error { panic("stub") }
func CallAs[T any](address, function string, args ...any) (T, error) { panic("stub") }
`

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
	"BlockHeight": "", "BlockTime": "", "Sender": "", "ContractAddress": "", "DefaultObject": "", "OpenObject": "", "Object.Get": "", "Object.Owner": "", "GetAs": "", "Encode": "", "Decode": "",
	"Log": "event", "Call": "writable call", "CallAs": "writable call", "CreateObject": "create", "Object.Set": "write", "SetAs": "write", "Object.Delete": "delete", "Object.Transfer": "asset transfer", "Object.Destroy": "destroy",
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

func checkViews(a *ABI, fs *token.FileSet, file *ast.File) error {
	roots := map[string]bool{}
	for _, f := range a.Functions {
		if f.View != nil && *f.View {
			roots[f.Name] = true
		}
	}
	if len(roots) == 0 {
		return nil
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}, Instances: map[*ast.Ident]types.Instance{}}
	cfg := types.Config{Importer: &effectImporter{Importer: importer.Default()}, DisableUnusedImportCheck: true}
	if _, err := cfg.Check("contract", fs, []*ast.File{file}, info); err != nil {
		return err
	}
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

// CheckSourceTypes checks bodies even without view roots. Import failures
// indicate an unavailable local dependency, not a type error in the contract.
func CheckSourceTypes(fs *token.FileSet, file *ast.File, bits int) (typeErr, localErr error) {
	imp := &effectImporter{Importer: importer.Default()}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err, nil
		}
		if _, err := imp.Import(path); err != nil {
			return nil, err
		}
	}
	arch := "wasm"
	if bits == 32 {
		arch = "386"
	}
	cfg := types.Config{Importer: imp, GoVersion: "go1.26", Sizes: types.SizesFor("gc", arch)}
	_, err := cfg.Check("contract", fs, []*ast.File{file}, nil)
	return err, nil
}
