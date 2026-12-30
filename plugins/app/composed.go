package app

import (
	"fmt"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/execution"
)

type AppDeps struct {
	Compiler   compiler.ContractCompiler      `json:"compiler"`
	Deployer   deployment.ContractDeployer    `json:"deployer"`
	Contracts  contract.ContractReader        `json:"contracts"`
	Executor   execution.Executor             `json:"executor"`
	ABI        execution.ABIService           `json:"abi"`
	Estimation execution.GasEstimationService `json:"estimation"`
}
type App struct {
	compiler.ContractCompiler
	deployment.ContractDeployer
	contract.ContractReader
	execution.Executor
	execution.ABIService
	execution.GasEstimationService
}

func NewApp(_ struct{}, d AppDeps) (*App, error) {
	if d.Compiler == nil || d.Deployer == nil || d.Contracts == nil || d.Executor == nil || d.ABI == nil || d.Estimation == nil {
		return nil, fmt.Errorf("app capabilities required")
	}
	return &App{d.Compiler, d.Deployer, d.Contracts, d.Executor, d.ABI, d.Estimation}, nil
}
func init() { pluginkit.Register("app/default", NewApp) }
