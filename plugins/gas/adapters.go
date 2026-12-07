package gas

import (
	capgas "github.com/lengzhao/vm/cap/gas"
)

type Factory struct{}

func (*Factory) NewMeter() capgas.GasMetering { return NewMeter() }

type Profiler struct{}

func (*Profiler) BuildProfile(s string) (*capgas.GasProfile, error) { return BuildGasProfile(s) }
func (*Profiler) Estimate(p *capgas.GasProfile, f string, b uint64) (uint64, map[string]uint64, error) {
	return EstimateFromProfile(p, f, b)
}
