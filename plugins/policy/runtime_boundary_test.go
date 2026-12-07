package policy_test

import (
	"testing"

	"github.com/lengzhao/vm/plugins/policy"
	"github.com/lengzhao/vm/plugins/security"
)

type permissiveReviewer struct{}

func (permissiveReviewer) Review(string) error { return nil }

func TestCustomReviewerCannotDisableRuntimeBoundary(t *testing.T) {
	p, err := policy.NewSource(policy.Options{EnableSecurity: true}, permissiveReviewer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Review(`package main;import r "github.com/lengzhao/vm/plugins/contractruntime";func F(){r.Begin(0,nil,nil)}`); err == nil {
		t.Fatal("custom reviewer bypassed mandatory boundary")
	}
}

func TestRuntimeImportsRejectedInEveryProfile(t *testing.T) {
	for _, options := range []policy.Options{{}, {EnableSecurity: true}, {Deterministic: true}} {
		p, err := policy.NewSource(options, security.NewReviewer())
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range []string{
			`import r "github.com/lengzhao/vm/plugins/contractruntime";func F(){r.Begin(0,nil,nil)}`,
			`import . "github.com/lengzhao/vm/plugins/contractruntime";func F(){Begin(0,nil,nil)}`,
			`import _ "github.com/lengzhao/vm/plugins/contractruntime";func F(){}`,
			`import r "github.com/lengzhao/vm/plugins/contractruntime";func F(){f:=r.Begin;f(0,nil,nil)}`,
			`import p "github.com/lengzhao/vm/cap/protocol";func F(){_ = p.GasEntryBase}`,
		} {
			if err := p.Review("package main;" + body); err == nil {
				t.Errorf("profile %+v accepted runtime import: %s", options, body)
			}
		}
	}
}
