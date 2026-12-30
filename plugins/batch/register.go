// Package batch registers optional deterministic ordered scheduling.
package batch

import (
	"github.com/lengzhao/pluginkit"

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

func init() { pluginkit.Register("batch/ordered", NewOrdered) }
