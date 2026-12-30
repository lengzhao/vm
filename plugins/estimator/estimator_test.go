package estimator

import (
	"context"
	"testing"

	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/gas"
)

type estimateProbe struct {
	resolved int
	record   *contract.Contract
}

func (e *estimateProbe) Resolve(context.Context, string) (*contract.Contract, error) {
	e.resolved++
	return e.record, nil
}
func (*estimateProbe) DryRun(context.Context, execution.ExecutionRequest) (*execution.ExecuteResult, error) {
	return nil, nil
}
func TestEstimationRejectsEmptyPluginResults(t *testing.T) {
	for _, name := range []string{"nil-contract", "missing-code", "nil-simulation"} {
		t.Run(name, func(t *testing.T) {
			d := &estimateProbe{}
			if name == "missing-code" {
				d.record = &contract.Contract{Address: "a"}
			}
			s, err := New(struct{}{}, Deps{Contracts: d, Estimator: d, Simulator: d})
			if err != nil {
				t.Fatal(err)
			}
			opts := &execution.EstimateOptions{DryRun: name == "nil-simulation"}
			if _, err := s.EstimateGas(context.Background(), "a", "F", opts); err == nil {
				t.Fatal("empty plugin result accepted")
			}
		})
	}
}

func (*estimateProbe) Estimate(*gas.GasProfile, string, uint64) (uint64, map[string]uint64, error) {
	return 42, nil, nil
}
func TestStaticEstimateResolvesOnce(t *testing.T) {
	d := &estimateProbe{record: &contract.Contract{Address: "a", Artifact: &artifact.Artifact{GasProfile: &gas.GasProfile{}}}}
	s, err := New(struct{}{}, Deps{Contracts: d, Estimator: d, Simulator: d})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.EstimateGas(t.Context(), "a", "F", nil)
	if err != nil || result.Estimated != 42 || d.resolved != 1 {
		t.Fatalf("result %v resolutions %d error %v", result, d.resolved, err)
	}
}
