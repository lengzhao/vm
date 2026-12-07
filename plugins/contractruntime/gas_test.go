package contractruntime

import (
	"testing"
)

func TestConsumeGasAndLimit(t *testing.T) {
	initGas(0)
	defer initGas(0)
	initGas(5)
	consumeGas(3)
	if usedGas() != 3 {
		t.Fatalf("got %d", usedGas())
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()
	consumeGas(3) // 超限
}

func TestAPIChargesGas(t *testing.T) {
	initGas(0)
	initGas(100)
	_ = BlockHeight()
	_ = Sender()
	Log("x", "k", "v")
	// 1 + 1 + 2 = 4
	if usedGas() != 4 {
		t.Fatalf("got %d want 4", usedGas())
	}
}
