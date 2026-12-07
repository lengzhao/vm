package query

import (
	"context"
	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/gas"
	"github.com/lengzhao/vm/cap/policy"
	"testing"
)

type emptyResults struct {
	compiler.ABIGenerator
	policy.SourcePolicy
	policy.ArtifactValidator
	gas.GasEstimator
	record *contract.Contract
}

func (e *emptyResults) Get(context.Context, string) (*contract.Contract, error) { return e.record, nil }
func (*emptyResults) DryRun(context.Context, execution.ExecutionRequest) (*execution.ExecuteResult, error) {
	return nil, nil
}
func TestEstimationRejectsEmptyPluginResults(t *testing.T) {
	for _, name := range []string{"nil-contract", "missing-code", "nil-simulation"} {
		t.Run(name, func(t *testing.T) {
			d := &emptyResults{}
			if name == "missing-code" {
				d.record = &contract.Contract{Address: "a"}
			}
			s, err := New(struct{}{}, Deps{Policy: d, ABI: d, Contracts: d, Validator: d, Estimator: d, Simulator: d})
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
