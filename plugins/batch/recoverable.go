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
	Contracts capcontract.ContractResolver     `json:"contracts"`
}

func init() { pluginkit.Register("batch/recoverable", NewRecoverable) }
