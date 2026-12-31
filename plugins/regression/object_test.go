package regression

import (
	"github.com/lengzhao/vm/callcontext"
	capdeployment "github.com/lengzhao/vm/cap/deployment"

	"context"
	"reflect"
	"testing"
	"time"

	capexecution "github.com/lengzhao/vm/cap/execution"
)

const objectSource = `package main

import (
	"errors"

	"github.com/lengzhao/vm/contractapi"
)

func DefaultOwner() (string, error) {
	o := contractapi.OpenObject("")
	ok, err := o.Exists()
	if err != nil || !ok || o.ID() != "" { return "", errors.New("missing default object") }
	owner, err := o.Owner()
	if owner != contractapi.ContractAddress() { return "", errors.New("inconsistent identity") }
	return owner, err
}
func Put(v string) error { return contractapi.OpenObject("").Set("value", []byte(v)) }
func Read() (ReadResult, error) {
	v, ok, err := contractapi.OpenObject("").Get("value")
	return ReadResult{string(v), ok}, err
}
func Remove() error { return contractapi.OpenObject("").Delete("value") }
func Change(v string) (string, error) {
	o := contractapi.OpenObject("")
	if err := o.Set("value", []byte(v)); err != nil {
		return "", err
	}
	b, _, err := o.Get("value")
	contractapi.Log("Changed", "value", string(b))
	return string(b), err
}
func Fail() error {
	if err := Put("failed"); err != nil {
		return err
	}
	contractapi.Log("Failed")
	return errors.New("business failure")
}
func Panic() { Put("panic"); contractapi.Log("Panicked"); panic("failed") }
func Burn() {
	Put("oog")
	contractapi.Log("Burned")
	for i := 0; i < 10000; i++ {
	}
}
func Spin() {
	Put("timeout")
	contractapi.Log("Spin")
	for {
	}
}

type ReadResult struct {
	Out0 string
	Out1 bool
}
`

func TestDefaultObjectEndToEndAndDryRun(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 1000})
	c, err := e.Compile(context.Background(), objectSource)
	if err != nil {
		t.Fatal(err)
	}
	address, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx := callcontext.WithFrameAddress(context.Background(), "spoofed")
	owner, err := e.Execute(ctx, capexecution.ExecutionRequest{Address: address, Function: "DefaultOwner"})
	if err != nil || string(owner.Data) != encoded(t, string(address)) {
		t.Fatalf("default owner=%v err=%v want %s", owner, err, address)
	}
	read := func(want string, exists bool) {
		t.Helper()
		data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Read"})
		if err != nil || string(data.Data) != encoded(t, struct {
			Out0 string
			Out1 bool
		}{want, exists}) {
			t.Fatalf("Read=%v %v want %s", data, err, want)
		}
	}
	read("", false)
	result, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Change", Args: []any{"stored"}})
	if err != nil || len(result.Events) != 1 || string(result.Data) !=
		encoded(t, "stored") {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	read("stored", true)
	if _, err := e.EstimateGas(context.Background(), address, "Change", &EstimateOptions{DryRun: true, Args: []any{"dry"}}); err != nil {
		t.Fatal(err)
	}
	read("stored", true)
	if _, err := e.EstimateGas(context.Background(), address, "Change", &capexecution.EstimateOptions{DryRun: true, Args: []any{"native-dry"}}); err != nil {
		t.Fatal(err)
	}
	read("stored", true)
	for _, fn := range []string{"Fail", "Panic", "Burn"} {
		out, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: fn})
		if err == nil {
			t.Fatalf("%s succeeded", fn)
		}
		if out != nil && (len(out.Events) != 0 || len(out.Data) != 0) {
			t.Fatalf("%s published %+v", fn, out)
		}
		read("stored", true)
	}
	if _, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Put", Args: []any{""}}); err != nil {
		t.Fatal(err)
	}
	read("", true)
	if _, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Remove"}); err != nil {
		t.Fatal(err)
	}
	read("", false)
}
func TestObjectIsolationAndCancellation(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, ExecutionTimeout: 5 * time.Second})
	c, err := e.Compile(context.Background(), objectSource)
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test", Sender: "alice", Nonce: 1}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test", Sender: "alice", Nonce: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Put", Args: []any{"first"}}); err != nil {
		t.Fatal(err)
	}
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: b, Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"", false}) {
		t.Fatalf("cross-contract state: %v %v", data, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := e.Execute(ctx, capexecution.ExecutionRequest{Address: a, Function: "Spin"}); err == nil {
		t.Fatal("uncanceled spin")
	}
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"first", true}) {
		t.Fatalf("canceled call committed: %v %v", data, err)
	}
}

func TestObjectDeterministicReplay(t *testing.T) {
	const source = `package main
 import "github.com/lengzhao/vm/contractapi"
 func Change(v string)(string,error){o:=contractapi.OpenObject("");if err:=o.Set("x",[]byte(v));err!=nil{return "",err};b,_,err:=o.Get("x");contractapi.Log("Changed","value",string(b));return string(b),err}`
	var reference *ExecuteResult
	for i := 0; i < 2; i++ {
		e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), RequireDeterminism: true, EnableGasMetering: true, MaxGasLimit: 1000})
		c, err := e.Compile(context.Background(), source)
		if err != nil {
			t.Fatal(err)
		}
		a, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
			Sender: "test",
		}},
		)
		if err != nil {
			t.Fatal(err)
		}
		result, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Change", CallContext: nil, Args: []any{"same"}})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			reference = result
		} else if string(result.Data) != string(reference.Data) || result.GasConsumed != reference.GasConsumed || !reflect.DeepEqual(result.Events, reference.Events) {
			t.Fatalf("replay differed: %+v %+v", reference, result)
		}
	}
}

func TestObjectRuntimeControlsRemainPrivate(t *testing.T) {
	for _, secure := range []bool{false, true} {
		e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: secure})
		for _, body := range []string{`contractapi.InitObjectIO(nil,nil)`, `_ = contractapi.ObjectRequest{}`, `_ = contractapi.ObjectResponse{}`, `_ = contractapi.MaxObjectCalls`, `_ = contractapi.ObjectSource`, `_ = contractapi.Object{}`} {
			if _, err := e.Compile(context.Background(), `package main;import "github.com/lengzhao/vm/contractapi";func F(){`+body+`}`); err == nil {
				t.Fatalf("runtime symbol accepted: %s", body)
			}
		}
	}
}
