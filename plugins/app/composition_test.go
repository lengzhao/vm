package app

import (
	"context"
	"time"

	capexecution "github.com/lengzhao/vm/cap/execution"

	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/gas"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/gosource"
	"github.com/lengzhao/vm/plugins/estimator"
	"github.com/lengzhao/vm/plugins/execution"
	"github.com/lengzhao/vm/plugins/executor"
)

type testOptions = execution.Options
type testDependencies struct {
	Objects   objects.ObjectService
	Policy    gosource.SourcePolicy
	ABI       capexecution.ABIService
	Compiler  compiler.ContractCompiler
	Deployer  deployment.ContractDeployer
	Contracts contract.ContractReader
	Runner    runner.Runner
	Meters    gas.GasMeterFactory
	Estimator gas.GasEstimator
	State     state.StateStore
	Validator policy.ArtifactValidator
}
type testApp struct {
	kernel    *execution.Kernel
	simulator capexecution.Simulator
	*App
	deps    testDependencies
	options testOptions
}

func composeTestApp(o testOptions, d testDependencies) (*testApp, error) {
	k, err := execution.NewKernel(o, execution.Deps{Binding: testBindings{}, Objects: d.Objects, Contracts: d.Contracts, Runner: d.Runner, Meters: d.Meters, Validator: d.Validator})
	if err != nil {
		return nil, err
	}
	timeout := o.ExecutionTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	e, err := executor.New(executor.Config{ExecutionTimeout: timeout.String()}, executor.Deps{State: d.State, Kernel: k})
	if err != nil {
		return nil, err
	}
	q, err := estimator.New(struct{}{}, estimator.Deps{Contracts: k, Estimator: d.Estimator, Simulator: e})
	if err != nil {
		return nil, err
	}
	app, err := NewApp(struct{}{}, AppDeps{Compiler: d.Compiler, Deployer: d.Deployer, Contracts: k, Executor: e, ABI: d.ABI, Estimation: q})
	if err != nil {
		return nil, err
	}
	return &testApp{k, e, app, d, o}, nil
}

type testBindings struct{}

func (testBindings) ValidateContract(context.Context, *contract.Contract) error { return nil }
