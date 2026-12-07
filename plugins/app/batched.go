package app

import (
	"fmt"

	"github.com/lengzhao/pluginkit"

	capapp "github.com/lengzhao/vm/cap/app"
	capbatch "github.com/lengzhao/vm/cap/batch"
)

// Batched composes independent application capabilities without widening Engine.
// The batch node's executor and this facade's engine must refer to the same engine
// instance; the preset wires both explicitly through PluginKit.
type Batched struct {
	capapp.App
	capbatch.BatchExecutor
}
type BatchedDeps struct {
	App   capapp.App             `json:"app"`
	Batch capbatch.BatchExecutor `json:"batch"`
}

func NewBatched(_ struct{}, d BatchedDeps) (*Batched, error) {
	if d.App == nil || d.Batch == nil {
		return nil, fmt.Errorf("engine and batch capabilities required")
	}
	return &Batched{App: d.App, BatchExecutor: d.Batch}, nil
}
func init() { pluginkit.Register("app/batched", NewBatched) }
