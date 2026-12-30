package gopolicy_test

import (
	"testing"

	"github.com/lengzhao/vm/gosource"

	policy "github.com/lengzhao/vm/plugins/gopolicy"
)

func TestRuntimeImportsRejectedInEveryProfile(t *testing.T) {
	for _, options := range []policy.Options{{}, {EnableSecurity: true}, {Deterministic: true}} {
		p, err := policy.NewSource(options)
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range []string{
			`import r "github.com/lengzhao/vm/contractruntime";func F(){r.Begin(0,nil,nil)}`,
			`import . "github.com/lengzhao/vm/contractruntime";func F(){Begin(0,nil,nil)}`,
			`import _ "github.com/lengzhao/vm/contractruntime";func F(){}`,
			`import r "github.com/lengzhao/vm/contractruntime";func F(){f:=r.Begin;f(0,nil,nil)}`,
			`import p "github.com/lengzhao/vm/cap/protocol";func F(){_ = p.GasEntryBase}`,
		} {
			if err := p.Review(gosource.NewSource("package main;" + body)); err == nil {
				t.Errorf("profile %+v accepted runtime import: %s", options, body)
			}
		}
	}
}
