package regression

import (
	capapp "github.com/lengzhao/vm/cap/app"
	capdeployment "github.com/lengzhao/vm/cap/deployment"

	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	binary "github.com/lengzhao/binary"

	capcall "github.com/lengzhao/vm/cap/call"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

const crossSource = `package main

import (
	"errors"

	"github.com/lengzhao/vm/contractapi"
)

func Read() (ReadResult, error) {
	v, ok, err := contractapi.DefaultObject().Get("x")
	return ReadResult{string(v), ok}, err
}
func Child(v string) (string, error) {
	if err := contractapi.DefaultObject().Set("x", []byte(v)); err != nil {
		return "", err
	}
	contractapi.Log("child")
	return v, nil
}
func Fail(v string) error { Child(v); return errors.New("child failed") }
func Burn(v string) {
	Child(v)
	for i := 0; i < 1000000; i++ {
	}
}
func Spin(v string) {
	Child(v)
	for {
	}
}
func Info(v string) InfoResult {
	return InfoResult{contractapi.Sender(), contractapi.ContractAddress(), contractapi.BlockHeight(), contractapi.BlockTime()}
}
func Relay(next string, fn string, v string) (string, error) {
	contractapi.DefaultObject().Set("x", []byte("parent"))
	contractapi.Log("before")
	data, err := contractapi.Call(next, fn, v)
	contractapi.Log("after")
	return string(data), err
}
func Ignore(next string, fn string, v string) string {
	contractapi.DefaultObject().Set("x", []byte("ignored"))
	contractapi.Call(next, fn, v)
	return "ignored error"
}
func Bounce(next string) (string, error) {
	_, err := contractapi.Call(next, "Bounce", contractapi.ContractAddress())
	return "", err
}
func ReadBack(next string) (string, error) {
	if _, err := contractapi.Call(next, "Child", "pending"); err != nil {
		return "", err
	}
	data, err := contractapi.Call(next, "Read")
	return string(data), err
}
func Twice(next string) (string, error) {
	contractapi.Log("before")
	if _, err := contractapi.Call(next, "Child", "one"); err != nil {
		return "", err
	}
	contractapi.Log("middle")
	data, err := contractapi.Call(next, "Child", "two")
	contractapi.Log("after")
	return string(data), err
}

type ReadResult struct {
	Out0 string
	Out1 bool
}
type InfoResult struct {
	Out0 string
	Out1 string
	Out2 uint64
	Out3 uint64
}
`

func deployCrossPair(t *testing.T) (capapp.App,

	string, string) {
	t.Helper()
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 100000, ExecutionTimeout: 5 * time.Second})
	c, err := e.Compile(context.Background(), crossSource)
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test", Sender: "deployer", Nonce: 1}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test", Sender: "deployer", Nonce: 2}})
	if err != nil {
		t.Fatal(err)
	}
	return e, a, b
}
func TestCrossContractTemporaryStoreCommitAndDryRun(t *testing.T) {
	e, a, b := deployCrossPair(t)
	result, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Relay", CallContext: nil, Args: []any{b, "Child", "stored"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Events) != 3 || result.Events[0].Name != "before" || result.Events[1].Name != "child" || result.Events[2].Name != "after" {
		t.Fatalf("events=%v", result.Events)
	}
	for _, item := range []struct{ address, want string }{{a, encoded(t, struct {
		Out0 string
		Out1 bool
	}{"parent", true})}, {b, encoded(t, struct {
		Out0 string
		Out1 bool
	}{"stored", true})}} {
		data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: item.address, Function: "Read"})
		if err != nil || string(data.Data) != item.want {
			t.Fatalf("Read=%v %v", data, err)
		}
	}
	if _, err := e.EstimateGas(context.Background(), a, "Relay", &EstimateOptions{DryRun: true, Args: []any{b, "Child", "dry"}}); err != nil {
		t.Fatal(err)
	}
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: b, Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"stored", true}) {
		t.Fatalf("dry run published: %v %v", data, err)
	}
	result, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Twice", CallContext: nil, Args: []any{b}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Events) != 5 || result.Events[0].Name != "before" || result.Events[1].Name != "child" || result.Events[2].Name != "middle" || result.Events[3].Name != "child" || result.Events[4].Name != "after" {
		t.Fatalf("sequential child events=%v", result.Events)
	}
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: b, Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"two", true}) {
		t.Fatalf("second call not visible: %v %v", data, err)
	}
}
func TestCrossContractFailuresDiscardEntireTemporaryStore(t *testing.T) {
	e, a, b := deployCrossPair(t)
	for _, test := range []struct {
		parent, child, target string
		code                  capprotocol.ErrorCode
	}{{"Relay", "Fail", b, capprotocol.CodeContractError}, {"Ignore", "Fail", b, capprotocol.CodeContractError}, {"Relay", "Burn", b, capprotocol.CodeGasLimitExceeded}, {"Relay", "Child", a, capcall.CodeReentrancy}, {"Relay", "Missing", b, capprotocol.CodeUnknownFunction}} {
		out, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: test.parent, Args: []any{test.target, test.child, "failed"}})
		requireCode(t, err, test.code)
		if out != nil && (len(out.Events) > 0 || len(out.Data) > 0) {
			t.Fatalf("failure published %+v", out)
		}
		for _, address := range []string{a, b} {
			if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Read"}); err != nil || string(data.Data) !=
				encoded(t, struct {
					Out0 string
					Out1 bool
				}{"", false}) {
				t.Fatalf("partial commit: %v %v", data, err)
			}
		}
	}
}
func TestCrossContractSenderAndBlockSnapshot(t *testing.T) {
	e, a, b := deployCrossPair(t)
	result, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Relay", CallContext: &CallContext{Sender: AddressPtr("origin"), ContractAddress: AddressPtr("display"), BlockHeight: Uint64Ptr(42), BlockTime: Uint64Ptr(99)}, Args: []any{b, "Info", ""}})
	if err != nil {
		t.Fatal(err)
	}
	var encoded string
	if err := binary.NewCodec(nil).Unmarshal(result.Data, &encoded); err != nil {
		t.Fatal(err)
	}
	want := []byte(encodedBytes(t, struct {
		Out0 string
		Out1 string
		Out2 uint64
		Out3 uint64
	}{a, b, 42, 99}))
	if encoded != string(want) {
		t.Fatalf("context=%s want %s", encoded, want)
	}
}

func TestCrossContractDepthBoundary(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 100000})
	source := `package main

import "github.com/lengzhao/vm/contractapi"

func Chain(path string) (string, error) {
	contractapi.DefaultObject().Set("x", []byte("chain"))
	if path == "" {
		return "done", nil
	}
	i := 0
	for i < len(path) && path[i] != ';' {
		i++
	}
	if i == len(path) {
		return "done", nil
	}
	_, err := contractapi.Call(path[:i], "Chain", path[i+1:])
	return "done", err
}
func Read() (ReadResult, error) {
	v, ok, err := contractapi.DefaultObject().Get("x")
	return ReadResult{string(v), ok}, err
}

type ReadResult struct {
	Out0 string
	Out1 bool
}
`
	c, err := e.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	addresses := make([]string, 9)
	for i := range addresses {
		addresses[i], err = e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "depth", Sender: "alice", Nonce: uint64(i)}})
		if err != nil {
			t.Fatal(err)
		}
	}
	path := strings.Join(addresses[1:8], ";") + ";"
	if _, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: addresses[0], Function: "Chain", Args: []any{path}}); err != nil {
		t.Fatalf("8 frames rejected: %v", err)
	}
	path = strings.Join(addresses[1:], ";") + ";"
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: addresses[0], Function: "Chain", Args: []any{path}})
	requireCode(t, err, capcall.CodeCallDepth)
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: addresses[8], Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"", false}) {
		t.Fatalf("ninth frame ran: %v %v", data, err)
	}
}
func TestCrossContractPendingWritesAndIndirectReentry(t *testing.T) {
	e, a, b := deployCrossPair(t)
	data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "ReadBack", Args: []any{b}})
	if err != nil {
		t.Fatal(err)
	}
	var encoded string
	if err := binary.NewCodec(nil).Unmarshal(data.Data, &encoded); err != nil {
		t.Fatal(err)
	}
	if encoded != encodedBytes(t, struct {
		Out0 string
		Out1 bool
	}{"pending", true}) {
		t.Fatalf("child missed temporary write: %s", encoded)
	}
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Bounce", Args: []any{b}})
	requireCode(t, err, capcall.CodeReentrancy)
}
func TestCrossContractDeterministicReplay(t *testing.T) {
	var reference *ExecuteResult
	var rootAddress string
	for i := 0; i < 2; i++ {
		e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir(), RequireDeterminism: true, EnableGasMetering: true, MaxGasLimit: 100000})
		c, err := e.Compile(context.Background(), crossSource)
		if err != nil {
			t.Fatal(err)
		}
		a, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "replay", Sender: "alice", Nonce: 1}})
		if err != nil {
			t.Fatal(err)
		}
		b, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "replay", Sender: "alice", Nonce: 2}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Relay", CallContext: nil, Args: []any{b, "Child", "same"}})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			reference = result
			rootAddress = a
		} else if a != rootAddress || !reflect.DeepEqual(reference, result) {
			t.Fatalf("replay differed: %+v %+v", reference, result)
		}
	}
}
func TestCrossContractGasBudgetEnforced(t *testing.T) {
	e, a, b := deployCrossPair(t)
	child, err := e.EstimateGas(context.Background(), b, "Child", &EstimateOptions{DryRun: true, Args: []any{"v"}})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := e.EstimateGas(context.Background(), a, "Relay", &EstimateOptions{DryRun: true, Args: []any{b, "Child", "v"}})
	if err != nil {
		t.Fatal(err)
	}
	if parent.Estimated <= child.Estimated {
		t.Fatalf("parent=%d child=%d", parent.Estimated, child.Estimated)
	}
	limit := parent.Estimated - 1
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Relay", CallContext: &CallContext{GasLimit: &limit}, Args: []any{b, "Child", "v"}})
	requireCode(t, err, capprotocol.CodeGasLimitExceeded)
	for _, address := range []string{a, b} {
		if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Read"}); err != nil || string(data.Data) !=
			encoded(t, struct {
				Out0 string
				Out1 bool
			}{"", false}) {
			t.Fatalf("gas failure committed %v %v", data, err)
		}
	}
}
func TestIgnoredLocalCallEncodingFailureDiscardsStore(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
	source := `package main

import "github.com/lengzhao/vm/contractapi"

func F() int64 {
	contractapi.DefaultObject().Set("x", []byte("bad"))
	contractapi.Call("child", "F", complex(1, 2))
	return 7
}
func Read() (ReadResult, error) {
	v, ok, err := contractapi.DefaultObject().Get("x")
	return ReadResult{string(v), ok}, err
}

type ReadResult struct {
	Out0 string
	Out1 bool
}
`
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
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "F"})
	requireCode(t, err, capprotocol.CodeUnsupportedType)
	if data, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Read"}); err != nil || string(data.Data) !=
		encoded(t, struct {
			Out0 string
			Out1 bool
		}{"", false}) {
		t.Fatalf("ignored local failure committed %v %v", data, err)
	}
}
