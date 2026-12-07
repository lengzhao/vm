package gas

type GasInjector interface{ InjectGas(string) (string, error) }

type GasProfileBuilder interface {
	BuildProfile(string) (*GasProfile, error)
}

type GasEstimator interface {
	Estimate(*GasProfile, string, uint64) (uint64, map[string]uint64, error)
}

// GasProfiler keeps profile production and interpretation in one coherent model.
// Consumers depend on the appropriate narrow view; one plugin can implement both.
type GasProfiler interface {
	GasProfileBuilder
	GasEstimator
}

type GasMeterFactory interface{ NewMeter() GasMetering }
