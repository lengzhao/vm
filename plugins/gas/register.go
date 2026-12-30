// Package gas registers instrumentation, profiling and per-call meters.
package gas

import (
	"github.com/lengzhao/pluginkit"

	capgas "github.com/lengzhao/vm/cap/gas"
)

type Config struct{}

func NewProfiler(Config) (capgas.GasProfiler, error)   { return &Profiler{}, nil }
func NewMeters(Config) (capgas.GasMeterFactory, error) { return &Factory{}, nil }
func init() {
	pluginkit.Register("gas/profiler", NewProfiler)
	pluginkit.Register("gas/meters", NewMeters)
}
