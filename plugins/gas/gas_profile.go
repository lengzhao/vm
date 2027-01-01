package gas

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"

	capgas "github.com/lengzhao/vm/cap/gas"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

// 已知 API 名称 → 单次调用 Gas（与 contractapi 常量一致）。
var gasAPITable = map[string]uint64{
	"BlockHeight":         capprotocol.GasBlockHeight,
	"BlockTime":           capprotocol.GasBlockTime,
	"Sender":              capprotocol.GasSender,
	"ContractAddress":     capprotocol.GasContractAddr,
	"Log":                 capprotocol.GasLog,
	"Call":                capprotocol.GasCrossCall,
	"BalanceOf":           capprotocol.GasCrossCall,
	"Transfer":            capprotocol.GasCrossCall,
	"Collect":             capprotocol.GasCrossCall,
	"Object.Balance":      capprotocol.GasObjectBalance,
	"Object.Deposit":      capprotocol.GasObjectFunds,
	"Object.Withdraw":     capprotocol.GasObjectFunds,
	"Object.ExpireHeight": capprotocol.GasObjectGet,
	"Object.Renew":        capprotocol.GasObjectSet,
	"Object.Get":          capprotocol.GasObjectGet,
	"Object.Set":          capprotocol.GasObjectSet,
	"Object.Delete":       capprotocol.GasObjectDelete,
	"CreateObject":        capprotocol.GasObjectCreate,
	"Object.Exists":       capprotocol.GasObjectGet,
	"Object.Owner":        capprotocol.GasObjectGet,
	"Object.Transfer":     capprotocol.GasObjectTransfer,
	"Object.Destroy":      capprotocol.GasObjectDestroy,
}

// BuildGasProfile 在注入前对原始合约源码做 AST 扫描，生成 capgas.GasProfile。
func BuildGasProfile(source string) (*capgas.GasProfile, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	return (&Profiler{}).BuildProfile(file)
}
func (*Profiler) BuildProfile(file *ast.File) (*capgas.GasProfile, error) {
	if file.Scope == nil {
		return nil, fmt.Errorf("gas profile requires resolved Go identifiers")
	}
	apiPkg := contractapiImportName(file)
	dynamic := dynamicFunctions(file, apiPkg)

	profile := &capgas.GasProfile{
		Version:   2,
		EntryGas:  capprotocol.GasEntryBase,
		Functions: make(map[string]capgas.FunctionGasProfile),
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !fn.Name.IsExported() {
			continue
		}
		fp := scanFunction(fn, apiPkg)
		fp.CodecGas, fp.RequiresDryRun = signatureCodecGas(fn)
		fp.RequiresDryRun = fp.RequiresDryRun || dynamic[fn]
		profile.Functions[fn.Name.Name] = fp
	}
	return profile, nil
}

// EstimateFromProfile 按静态公式估算指定函数的 Gas 启发式值，并返回分项 breakdown。
func EstimateFromProfile(p *capgas.GasProfile, function string, loopBound uint64) (uint64, map[string]uint64, error) {
	if p == nil {
		return 0, nil, fmt.Errorf("nil gas profile")
	}
	if p.Version != 2 {
		return 0, nil, fmt.Errorf("unsupported gas profile version %d; require version 2", p.Version)
	}
	fp, ok := p.Functions[function]
	if !ok {
		return 0, nil, fmt.Errorf("function %q not found in gas profile", function)
	}
	if fp.RequiresDryRun {
		return 0, nil, fmt.Errorf("dynamic codec or object costs require dry_run estimation")
	}
	if loopBound == 0 {
		loopBound = 1000
	}

	entry := p.EntryGas
	funcs := uint64(fp.FuncEntries) * capprotocol.GasFuncOrLoop
	loops := uint64(fp.LoopSites) * loopBound

	var api uint64
	for name, count := range fp.APICalls {
		cost, known := gasAPITable[name]
		if !known {
			continue
		}
		api += uint64(count) * cost
	}

	breakdown := map[string]uint64{
		"entry": entry,
		"funcs": funcs,
		"loops": loops,
		"api":   api,
		"codec": fp.CodecGas,
	}
	return entry + funcs + loops + api + fp.CodecGas, breakdown, nil
}

func functionBinding(id *ast.Ident) *ast.FuncDecl {
	if id.Obj == nil || id.Obj.Kind != ast.Fun {
		return nil
	}
	fn, _ := id.Obj.Decl.(*ast.FuncDecl)
	return fn
}

func contractapiImportName(file *ast.File) string {
	for _, imp := range file.Imports {
		pkgPath := strings.Trim(imp.Path.Value, `"`)
		if path.Base(pkgPath) != "contractapi" {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				return ""
			}
			return imp.Name.Name
		}
		return "contractapi"
	}
	return ""
}

func scanFunction(fn *ast.FuncDecl, apiPkg string) capgas.FunctionGasProfile {
	called := make(map[string]bool)
	apiCalls := make(map[string]int)
	loopSites := 0

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			loopSites++
		case *ast.CallExpr:
			collectDirectCall(x, fn.Name.Name, apiPkg, called, apiCalls)
		}
		return true
	})

	entries := 1 + len(called)
	return capgas.FunctionGasProfile{
		FuncEntries: entries,
		LoopSites:   loopSites,
		APICalls:    apiCalls,
	}
}

func collectDirectCall(
	call *ast.CallExpr,
	self string,

	apiPkg string,
	called map[string]bool,
	apiCalls map[string]int,
) {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		name := fun.Name
		if name != self && functionBinding(fun) != nil {
			called[name] = true
		}
	case *ast.SelectorExpr:
		if apiPkg == "" {
			return
		}
		if pkg, ok := fun.X.(*ast.Ident); ok && pkg.Obj == nil && pkg.Name == apiPkg {
			apiCalls[fun.Sel.Name]++
			return
		}
		// Without full type information, charge matching method names whenever
		// contractapi is imported. This may overcount unrelated methods; indirect
		// function-value calls remain outside this heuristic profile.
		if _, known := gasAPITable["Object."+fun.Sel.Name]; known {
			apiCalls["Object."+fun.Sel.Name]++
			return
		}

	}
}

// Propagate dynamic costs to callers, including recursive helpers and method
// references. A separate fixed-price entry should remain statically estimable.
func dynamicFunctions(file *ast.File, apiPkg string) map[*ast.FuncDecl]bool {
	dynamic := map[*ast.FuncDecl]bool{}
	if apiPkg == "" {
		return dynamic
	}
	// The parser binds lexical references, but leaves selectors unresolved.
	// Conservatively include methods with the selected name only.
	methods := map[string][]*ast.FuncDecl{}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil {
			methods[fn.Name.Name] = append(methods[fn.Name.Name], fn)
		}
	}
	callers := map[*ast.FuncDecl][]*ast.FuncDecl{}
	var queue []*ast.FuncDecl
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if usesDynamicCodec(fn.Body, apiPkg) {
			dynamic[fn] = true
			queue = append(queue, fn)
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch ref := n.(type) {
			case *ast.Ident:
				if target := functionBinding(ref); target != nil {
					callers[target] = append(callers[target], fn)
				}
			case *ast.SelectorExpr:
				for _, target := range methods[ref.Sel.Name] {
					callers[target] = append(callers[target], fn)
				}
			}
			return true
		})
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, caller := range callers[name] {
			if !dynamic[caller] {
				dynamic[caller] = true
				queue = append(queue, caller)
			}
		}
	}
	return dynamic
}
