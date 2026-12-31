package gas

import (
	"testing"

	"github.com/lengzhao/vm/cap/protocol"
)

func TestOwnedObjectStaticCosts(t *testing.T) {
	for _, tc := range []struct {
		name, body, api string
		cost            uint64
	}{
		{"create", `_,e:=api.CreateObject(id);return e`, "CreateObject", protocol.GasObjectCreate},
		{"exists", `_,e:=api.OpenObject(id).Exists();return e`, "Object.Exists", protocol.GasObjectGet},
		{"owner", `_,e:=api.OpenObject(id).Owner();return e`, "Object.Owner", protocol.GasObjectGet},
		{"transfer", `return api.OpenObject(id).Transfer("bob")`, "Object.Transfer", protocol.GasObjectTransfer},
		{"destroy", `return api.OpenObject(id).Destroy()`, "Object.Destroy", protocol.GasObjectDestroy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e := BuildGasProfile(`package main; import api "github.com/lengzhao/vm/contractapi"; func Run(id string) error {` + tc.body + `}`)
			if e != nil {
				t.Fatal(e)
			}
			if p.Functions["Run"].APICalls[tc.api] != 1 {
				t.Fatalf("missing %s: %+v", tc.api, p.Functions["Run"])
			}
			if gasAPITable[tc.api] != tc.cost {
				t.Fatal("wrong API charge")
			}
			if _, _, e := EstimateFromProfile(p, "Run", 0); e == nil {
				t.Fatal("string codec cost must require dry run")
			}
		})
	}
}
