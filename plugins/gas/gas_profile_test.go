package gas

import (
	"testing"

	capgas "github.com/lengzhao/vm/cap/gas"
)

func TestEstimateRejectsUnsupportedProfileVersion(t *testing.T) {
	for _, version := range []int{0, -1, 1} {
		p := &capgas.GasProfile{Version: version, Functions: map[string]capgas.FunctionGasProfile{"Add": {FuncEntries: 1}}}
		if _, _, err := EstimateFromProfile(p, "Add", 0); err == nil {
			t.Errorf("unsupported profile version %d accepted", version)
		}
	}
}
func TestBuilderProducesSupportedProfile(t *testing.T) {
	p, err := BuildGasProfile("package main\n\nfunc Add(a, b int64) int64 { return a + b }\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != 2 {
		t.Fatalf("profile version=%d, want 2", p.Version)
	}
	if _, _, err := EstimateFromProfile(p, "Add", 0); err != nil {
		t.Fatal(err)
	}
}
