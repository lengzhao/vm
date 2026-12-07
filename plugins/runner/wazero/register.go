package wasm

import (
	"fmt"
	"time"

	"github.com/lengzhao/pluginkit"

	caprunner "github.com/lengzhao/vm/cap/runner"
)

type WazeroConfig struct {
	Timeout     string `json:"timeout"`
	MemoryMB    int    `json:"memoryMB"`
	MaxModuleMB int    `json:"maxModuleMB"`
	Engine      string `json:"engine"`
}

func NewPlugin(c WazeroConfig) (caprunner.Runner, error) {
	var timeout time.Duration
	if c.Timeout != "" {
		var err error
		timeout, err = time.ParseDuration(c.Timeout)
		if err != nil {
			return nil, err
		}
		if timeout <= 0 {
			return nil, fmt.Errorf("timeout must be positive")
		}
	}
	return New(Options{Timeout: timeout, MemoryMB: c.MemoryMB, MaxModuleMB: c.MaxModuleMB, Engine: c.Engine})
}
func init() { pluginkit.Register("runner/wazero", NewPlugin) }
