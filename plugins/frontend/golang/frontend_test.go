package golang

import (
	"strings"
	"testing"

	"github.com/lengzhao/vm/abi"
)

func TestGenerateEntryUsesContractAPIGas(t *testing.T) {
	compiler := &Frontend{}
	entry, err := compiler.GenerateEntry(&abi.ABI{Version: abi.SchemaVersion})
	if err != nil {
		t.Fatalf("generateEntryFile: %v", err)
	}
	for _, want := range []string{
		"__vmAPI.InitGas",
		"__vmAPI.ConsumeGas",
		"__vmAPI.GasUsed()",
		"__vmAPI.ResetGas()",
		"__vmAPI.GasEntryBase",
	} {
		if !strings.Contains(entry, want) {
			t.Fatalf("entry missing %q, got:\n%s", want, entry)
		}
	}
	if strings.Contains(entry, "__vmGasConsumed +=") {
		t.Fatal("entry should not maintain local __vmGasConsumed counter")
	}
	if strings.Contains(entry, "var __vmGasConsumed") || strings.Contains(entry, "var __vmGasLimit") {
		t.Fatal("entry should not declare local __vmGasConsumed/__vmGasLimit")
	}
}
