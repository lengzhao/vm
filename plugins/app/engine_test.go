package app

import (
	capcontract "github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/gosource"

	"context"
	"errors"
	"testing"

	"github.com/lengzhao/vm/cap/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	caprunner "github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/plugins/state"
)

type depsStub struct {
	loads int
	run   func(context.Context) (*caprunner.CallResult, error)
}

func (*depsStub) Review(*gosource.Source) error                         { return nil }
func (*depsStub) ID() string                                            { return "test-v1" }
func (*depsStub) GenerateABI(context.Context, string) (*abi.ABI, error) { return nil, nil }
func (*depsStub) Compile(ctx context.Context, _ string) (*capartifact.Artifact, error) {
	return nil, ctx.Err()
}
func (*depsStub) Deploy(ctx context.Context, _ capdeployment.DeploymentRequest) (string, error) {
	return "", ctx.Err()
}
func (d *depsStub) Get(ctx context.Context, address string) (*capcontract.Contract, error) {
	d.loads++
	return &capcontract.Contract{Address: address, Artifact: &capartifact.Artifact{ABI: &abi.ABI{Version: abi.SchemaVersion, Functions: []abi.Function{{Name: "F", Outputs: []abi.Parameter{{Type: "int64"}}}}}}}, ctx.Err()
}
func (d *depsStub) Run(ctx context.Context, _ *capartifact.Artifact, _ caprunner.CallRequest) (*caprunner.CallResult, error) {
	return d.run(ctx)
}
func (*depsStub) NewMeter() capgas.GasMetering { return nil }
func (*depsStub) Estimate(*capgas.GasProfile, string, uint64) (uint64, map[string]uint64, error) {
	return 0, nil, nil
}
func (*depsStub) ValidateArtifact(ctx context.Context, _ *capartifact.Artifact) error {
	return ctx.Err()
}
func testEngine(t *testing.T, d *depsStub) *testApp {
	t.Helper()
	e, err := composeTestApp(testOptions{}, testDependencies{State: state.NewMemory(), Policy: d, ABI: d, Compiler: d, Deployer: d, Contracts: d, Runner: d, Meters: d, Estimator: d, Validator: d})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestCanceledOperationDoesNotReadStorage(t *testing.T) {
	d := &depsStub{}
	e := testEngine(t, d)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Execute(ctx, capexecution.ExecutionRequest{Address: "x", Function: "F"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := e.Get(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if d.loads != 0 {
		t.Fatalf("canceled operation reached storage: %d", d.loads)
	}
}
func TestCallerCancellationReachesRunner(t *testing.T) {
	entered := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &depsStub{run: func(ctx context.Context) (*caprunner.CallResult, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	e := testEngine(t, d)
	done := make(chan error, 1)
	go func() {
		_, err := e.Execute(ctx, capexecution.ExecutionRequest{Address: "x", Function: "F"})
		done <- err
	}()
	<-entered
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
