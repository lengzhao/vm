package golang

import (
	"strings"
	"testing"

	"github.com/lengzhao/vm/abi"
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
