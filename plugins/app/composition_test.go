package app

import (
	"context"
	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/gas"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/execution"
	"github.com/lengzhao/vm/plugins/executor"
	"github.com/lengzhao/vm/plugins/query"
	"time"
)

type testOptions = execution.Options
type testDependencies struct {
	Objects   objects.ObjectService
	Policy    policy.SourcePolicy
	ABI       compiler.ABIGenerator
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
	q, err := query.New(struct{}{}, query.Deps{Policy: d.Policy, ABI: d.ABI, Contracts: k, Validator: d.Validator, Estimator: d.Estimator, Simulator: e})
	if err != nil {
		return nil, err
	}
	app, err := NewApp(struct{}{}, AppDeps{Compiler: d.Compiler, Deployer: d.Deployer, Contracts: k, Executor: e, Kernel: k, ABI: q, Estimation: q, Simulation: e})
	if err != nil {
		return nil, err
	}
	return &testApp{app, d, o}, nil
}

type testBindings struct{}

func (testBindings) ValidateContract(context.Context, *contract.Contract) error { return nil }
