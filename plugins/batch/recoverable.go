package batch

import (
	"github.com/lengzhao/pluginkit"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capexecution "github.com/lengzhao/vm/cap/execution"
)

type RecoverableConfig struct {
	Workers     int    `json:"workers"`
	MaxBatch    int    `json:"maxBatch"`
	ExecutionID string `json:"executionID"`
}
type RecoverableDeps struct {
	State     capbatch.RecoverableBatchStore   `json:"state"`
	Executor  capexecution.TransactionExecutor `json:"executor"`
	Contracts capcontract.ContractReader       `json:"contracts"`
}

func NewRecoverable(c RecoverableConfig, d RecoverableDeps) (capbatch.RecoverableBatchExecutor, error) {
	return NewRecovery(RecoverableOptions{Workers: c.Workers, MaxBatch: c.MaxBatch, ExecutionID: c.ExecutionID}, RecoveryDependencies{State: d.State, Executor: d.Executor, Contracts: d.Contracts})
}
func init() { pluginkit.Register("batch/recoverable", NewRecoverable) }
