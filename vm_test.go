package vm_test

import (
	"context"
	"github.com/lengzhao/vm"
	"github.com/lengzhao/vm/assembly"
	"testing"
)

func TestOpenRejectsInvalidConfiguration(t *testing.T) {
	if _, err := vm.Open(context.Background(), assembly.Config{}); err == nil {
		t.Fatal("invalid application graph accepted")
	}
}
