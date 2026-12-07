// Package batch registers optional deterministic ordered scheduling.
package batch

import (
	"github.com/lengzhao/pluginkit"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capstate "github.com/lengzhao/vm/cap/state"
)

type Config struct {
	Workers  int `json:"workers"`
	MaxBatch int `json:"maxBatch"`
}
type Deps struct {
	State    capstate.SnapshotStore           `json:"state"`
	Executor capexecution.TransactionExecutor `json:"executor"`
}

func New(c Config, d Deps) (capbatch.BatchExecutor, error) {
	return NewOrdered(Options{Workers: c.Workers, MaxBatch: c.MaxBatch}, Dependencies{State: d.State, Executor: d.Executor})
}
func init() { pluginkit.Register("batch/ordered", New) }
