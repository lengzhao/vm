package execution

import (
	"fmt"
	"testing"

	"github.com/lengzhao/vm/cap/abi"
	"github.com/lengzhao/vm/cap/artifact"
)

// Each loaded artifact serves a single call frame. Include index construction.
func BenchmarkFrameLookup(b *testing.B) {
	for _, n := range []int{4, 16, 64, 256} {
		a := &artifact.Artifact{ABI: &abi.ABI{}}
		view := true
		for i := 0; i < n; i++ {
			a.ABI.Functions = append(a.ABI.Functions, abi.Function{Name: fmt.Sprintf("Method%d", i), View: view})
		}
		name := a.ABI.Functions[n-1].Name
		b.Run(fmt.Sprintf("scan/%d", n), func(b *testing.B) {
			for b.Loop() {
				if !lookup(a, name).View {
					b.Fatal(name)
				}
			}
		})
		b.Run(fmt.Sprintf("index/%d", n), func(b *testing.B) {
			for b.Loop() {
				idx := make(map[string]*abi.Function, n)
				for i := range a.ABI.Functions {
					f := &a.ABI.Functions[i]
					idx[f.Name] = f
				}
				if !idx[name].View {
					b.Fatal(name)
				}
			}
		})
	}
}
