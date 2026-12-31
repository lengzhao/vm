package execution_test

import (
	"context"
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/abi"
	capcontract "github.com/lengzhao/vm/cap/contract"
	"testing"

	"github.com/lengzhao/vm/cap/artifact"
	exec "github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/cap/state"
	kernel "github.com/lengzhao/vm/plugins/execution"
)

type capabilities struct{}

func (*capabilities) Get(_ context.Context, address string) (*capcontract.Contract, error) {
	return &capcontract.Contract{Address: address, Artifact: &artifact.Artifact{ABI: &abi.ABI{Version: abi.SchemaVersion, Functions: []abi.Function{{Name: "F", Outputs: []abi.Parameter{{Type: "int64"}}}}}}}, nil
}
func (*capabilities) ValidateArtifact(context.Context, *artifact.Artifact) error { return nil }
func (*capabilities) Run(ctx context.Context, _ *artifact.Artifact, _ runner.CallRequest) (*runner.CallResult, error) {
	o, ok := objects.ObjectsFromContext(ctx)
	if !ok {
		panic("missing scoped object")
	}
	if _, err := o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("candidate")}); err != nil {
		return nil, err
	}
	return &runner.CallResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, GasConsumed: 12}, nil
}

type view struct{ value []byte }

func (v *view) Get(context.Context, state.StateKey) ([]byte, bool, error) {
	return v.value, v.value != nil, nil
}
func (v *view) Set(_ context.Context, _ state.StateKey, b []byte) error {
	v.value = append([]byte(nil), b...)
	return nil
}
func (v *view) Delete(context.Context, state.StateKey) error { v.value = nil; return nil }
func TestKernelNeedsOnlyExecutionCapabilities(t *testing.T) {
	d := &capabilities{}
	k, err := kernel.New(kernel.Config{}, kernel.Deps{Binding: d, Contracts: d, Runner: d, Validator: d})
	if err != nil {
		t.Fatal(err)
	}
	v := &view{}
	out, err := k.ExecuteTransaction(context.Background(), exec.ExecutionRequest{Address: "a", Function: "F"}, v)
	if err != nil || string(out.Data) !=
		encoded(t, int64(1)) ||
		string(v.value) != "candidate" {
		t.Fatal(out, err, string(v.value))
	}
}

func (*capabilities) ValidateContract(context.Context, *capcontract.Contract) error { return nil }

type mismatchedBinding struct{ capabilities }

func (*mismatchedBinding) Get(context.Context, string) (*capcontract.Contract, error) {
	return &capcontract.Contract{Address: "another", Artifact: &artifact.Artifact{ABI: &abi.ABI{Version: abi.SchemaVersion, Functions: []abi.Function{{Name: "F", Outputs: []abi.Parameter{{Type: "int64"}}}}}}}, nil
}
func TestKernelRejectsMismatchedBindingAddress(t *testing.T) {
	d := &mismatchedBinding{}
	k, err := kernel.New(kernel.Config{}, kernel.Deps{Binding: d, Contracts: d, Runner: d, Validator: d})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = k.ExecuteTransaction(context.Background(), exec.ExecutionRequest{Address: "requested", Function: "F"}, &view{}); err == nil {
		t.Fatal("reader changed the requested contract identity")
	}
}
