package app

import (
	"fmt"

	"github.com/lengzhao/pluginkit"

	capapp "github.com/lengzhao/vm/cap/app"
	capbatch "github.com/lengzhao/vm/cap/batch"
)

type Recoverable struct {
	capapp.App
	capbatch.RecoverableBatchExecutor
}
type RecoverableDeps struct {
	App   capapp.App                        `json:"app"`
	Batch capbatch.RecoverableBatchExecutor `json:"batch"`
}

func NewRecoverable(_ struct{}, d RecoverableDeps) (*Recoverable, error) {
	if d.App == nil || d.Batch == nil {
		return nil, fmt.Errorf("engine and recoverable batch capabilities required")
	}
	return &Recoverable{App: d.App, RecoverableBatchExecutor: d.Batch}, nil
}
func init() { pluginkit.Register("app/recoverable", NewRecoverable) }
