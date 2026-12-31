package gas

import (
	"testing"
)

func TestObjectMethodGasProfile(t *testing.T) {
	profile, err := BuildGasProfile(`package main
 import api "github.com/lengzhao/vm/contractapi"
 func F(){o:=api.OpenObject("");o.Get("x");o.Set("x",nil);api.OpenObject("").Delete("x")}`)
	if err != nil {
		t.Fatal(err)
	}
	calls := profile.Functions["F"].APICalls
	if calls["Object.Get"] != 1 || calls["Object.Set"] != 1 || calls["Object.Delete"] != 1 {
		t.Fatalf("calls=%v", calls)
	}
	_, _, err = EstimateFromProfile(profile, "F", 1)
	if err == nil {
		t.Fatal("state-dependent operation needs dry_run")
	}
}

func TestObjectCostsFollowHelpers(t *testing.T) {
	p, e := BuildGasProfile(`package main
 import api "github.com/lengzhao/vm/contractapi"
 func helper(){api.OpenObject("x").Destroy()}
 func Dynamic(){helper()}
 func Fixed(){api.OpenObject("x").Exists()}`)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = EstimateFromProfile(p, "Dynamic", 0); e == nil {
		t.Fatal("helper cost omitted")
	}
	if _, parts, e := EstimateFromProfile(p, "Fixed", 0); e != nil || parts["api"] != 5 {
		t.Fatal(parts, e)
	}
}

func TestShadowedDynamicHelper(t *testing.T) {
	p, err := BuildGasProfile(`package main
 import api "github.com/lengzhao/vm/contractapi"
 func read(){api.OpenObject("").Get("x")}
 func Fixed()int64{read:=int64(42);return read}
 func Alias(){f:=read;f()}
 func Dynamic(){read()}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = EstimateFromProfile(p, "Fixed", 0); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alias", "Dynamic"} {
		if !p.Functions[name].RequiresDryRun {
			t.Fatal(name)
		}
	}
}
