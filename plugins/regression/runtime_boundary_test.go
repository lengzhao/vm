package regression

import (
	"context"
	"testing"
)

func TestMaliciousContractCannotAccessRuntimeControls(t *testing.T) {
	for _, secure := range []bool{false, true} {
		e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: secure})
		for name, source := range map[string]string{
			"unsafeMemory":         `import "unsafe";func F(){_ = unsafe.Pointer(nil)}`,
			"linkRuntime":          "import _ \"unsafe\"\n//go:linkname reset github.com/lengzhao/vm/plugins/contractruntime.initGas\nfunc reset(uint64)\nfunc F(){reset(0)}",
			"disableGas":           `import "github.com/lengzhao/vm/contractapi";func F(){contractapi.InitGas(0)}`,
			"resetGasAlias":        `import api "github.com/lengzhao/vm/contractapi";func F(){reset:=api.ResetGas;reset()}`,
			"clearEvents":          `import "github.com/lengzhao/vm/contractapi";func F(){contractapi.Reset()}`,
			"drainEvents":          `import "github.com/lengzhao/vm/contractapi";func F(){contractapi.DrainEvents()}`,
			"rebindIO":             `import "github.com/lengzhao/vm/contractapi";func F(){contractapi.InitObjectIO(nil,nil)}`,
			"runtimeDirect":        `import r "github.com/lengzhao/vm/plugins/contractruntime";func F(){r.Begin(0,nil,nil)}`,
			"runtimeFunctionValue": `import r "github.com/lengzhao/vm/plugins/contractruntime";func F(){begin:=r.Begin;begin(0,nil,nil)}`,
			"runtimeDot":           `import . "github.com/lengzhao/vm/plugins/contractruntime";func F(){Begin(0,nil,nil)}`,
			"runtimeBlank":         `import _ "github.com/lengzhao/vm/plugins/contractruntime";func F(){}`,
			"stealMeter":           `func F(){__vmConsumeGas(0)}`,
			"replaceMeter":         `func __vmConsumeGas(n uint64){};func F(){}`,
			"suppressOOG":          `func F(){defer func(){recover()}()}`,
			"forgePanic":           `import "github.com/lengzhao/vm/contractapi";func F(){panic(contractapi.GasLimitError{})}`,
		} {
			t.Run(name, func(t *testing.T) {
				if _, err := e.Compile(context.Background(), "package main;"+source); err == nil {
					t.Fatalf("malicious source accepted (security=%v)", secure)
				}
			})
		}
	}
}
