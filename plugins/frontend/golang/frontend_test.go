package golang

import (
	capgas "github.com/lengzhao/vm/cap/gas"
	"go/ast"
	"strings"
	"testing"

	"github.com/lengzhao/vm/cap/abi"
	"github.com/lengzhao/vm/gosource"
)

func TestGenerateEntryUsesHostRuntime(t *testing.T) {
	compiler := &Frontend{}
	entry, err := compiler.GenerateEntry(&abi.ABI{Version: abi.SchemaVersion})
	if err != nil {
		t.Fatalf("generateEntryFile: %v", err)
	}
	for _, want := range []string{
		"__vmRuntime.Begin(limit, reader, __vmOS.Stdout)",
		"__vmRuntime.ConsumeGas",
		"__vmRuntime.GasUsed()",
		"__vmRuntime.DrainEvents()",
		"__vmRuntime.CallFailure()",
		"__vmProtocol.GasEntryBase",
	} {
		if !strings.Contains(entry, want) {
			t.Fatalf("entry missing %q, got:\n%s", want, entry)
		}
	}
	if strings.Contains(entry, "contractapi") || strings.Contains(entry, "ResetGas") || strings.Contains(entry, "InitGas") {
		t.Fatal("entry still relies on public SDK runtime controls")
	}
	if strings.Contains(entry, "__vmGasConsumed +=") {
		t.Fatal("entry should not maintain local __vmGasConsumed counter")
	}
	if strings.Contains(entry, "var __vmGasConsumed") || strings.Contains(entry, "var __vmGasLimit") {
		t.Fatal("entry should not declare local __vmGasConsumed/__vmGasLimit")
	}
}

type permissivePolicy struct{}

func (permissivePolicy) ID() string                    { return "custom" }
func (permissivePolicy) Review(*gosource.Source) error { return nil }

type emptyProfile struct{}

func (emptyProfile) BuildProfile(*ast.File) (*capgas.GasProfile, error) {
	return &capgas.GasProfile{}, nil
}

func TestBoundaryWithCustomPolicy(t *testing.T) {
	f, err := New(Config{}, Deps{Policy: permissivePolicy{}, Profiler: emptyProfile{}})
	if err != nil {
		t.Fatal(err)
	}
	src := `package main;import r "github.com/lengzhao/vm/contractruntime";func F(){r.Begin(0,nil,nil)}`
	if _, err := f.GenerateABI(t.Context(), src); err == nil {
		t.Fatal("inspection bypassed boundary")
	}
	if _, err := f.Prepare(t.Context(), src); err == nil {
		t.Fatal("compilation bypassed boundary")
	}
}
