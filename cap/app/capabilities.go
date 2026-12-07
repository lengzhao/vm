package app

import (
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
)

// App is an application facade composed from business capabilities. State,
// diagnostics and lifecycle are optional concerns, never plugin requirements.
type App interface {
	capcompiler.ContractCompiler
	capdeployment.ContractDeployer
	capcontract.ContractReader
	capexecution.Executor
	capexecution.ABIService
	capexecution.GasEstimationService
}
