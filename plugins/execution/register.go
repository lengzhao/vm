package execution

import (
	"fmt"
	"time"

	"github.com/lengzhao/pluginkit"
)

type Config struct {
	MaxCallDepth      int    `json:"maxCallDepth"`
	MaxGasLimit       uint64 `json:"maxGasLimit"`
	EnableGasMetering bool   `json:"enableGasMetering"`
	ExecutionTimeout  string `json:"executionTimeout"`
}

func New(c Config, d Deps) (*Kernel, error) {
	var timeout time.Duration
	if c.ExecutionTimeout != "" {
		var err error
		timeout, err = time.ParseDuration(c.ExecutionTimeout)
		if err != nil {
			return nil, err
		}
		if timeout <= 0 {
			return nil, fmt.Errorf("executionTimeout must be positive")
		}
	}
	return NewKernel(Options{MaxCallDepth: c.MaxCallDepth, MaxGasLimit: c.MaxGasLimit, EnableGasMetering: c.EnableGasMetering, ExecutionTimeout: timeout}, d)
}
func init() { pluginkit.Register("execution/default", New) }
