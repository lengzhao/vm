// Package query provides source inspection and gas estimation capabilities.
package query

import (
	"context"
	"fmt"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/abi"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type Deps struct {
	Policy    cappolicy.SourcePolicy      `json:"policy"`
	ABI       capcompiler.ABIGenerator    `json:"abi"`
	Contracts capcontract.ContractReader  `json:"contracts"`
	Validator cappolicy.ArtifactValidator `json:"validator"`
	Estimator capgas.GasEstimator         `json:"estimator"`
	Simulator capexecution.Simulator      `json:"simulator"`
}
type Service struct{ deps Deps }

func New(_ struct{}, d Deps) (*Service, error) {
	if d.Policy == nil || d.ABI == nil || d.Contracts == nil || d.Validator == nil || d.Estimator == nil || d.Simulator == nil {
		return nil, fmt.Errorf("query capabilities required")
	}
	return &Service{deps: d}, nil
}
func (e *Service) GenerateABI(ctx context.Context, source string) (*abi.ABI, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := e.deps.Policy.Review(source); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return e.deps.ABI.Generate(source)
}
func (e *Service) EstimateGas(ctx context.Context, address, function string, opts *capexecution.EstimateOptions) (*capexecution.GasEstimate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts != nil && opts.DryRun {
		out, err := e.deps.Simulator.DryRun(ctx, capexecution.ExecutionRequest{Address: address, Function: function, Args: opts.Args, CallContext: opts.CallCtx})
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if out == nil {
			return nil, fmt.Errorf("simulator returned no result")
		}
		return &capexecution.GasEstimate{Estimated: out.GasConsumed, Mode: "dry_run"}, nil
	}
	c, err := e.deps.Contracts.Get(ctx, address)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.Artifact == nil || c.Address != address {
		return nil, fmt.Errorf("contract reader returned no valid binding")
	}
	if err := e.deps.Validator.ValidateArtifact(ctx, c.Artifact); err != nil {
		return nil, err
	}
	if c.GasProfile == nil {
		return nil, fmt.Errorf("gas profile not found for contract %s", address)
	}
	var bound uint64
	if opts != nil {
		bound = opts.LoopBound
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	estimated, breakdown, err := e.deps.Estimator.Estimate(c.GasProfile, function, bound)
	if err != nil {
		return nil, err
	}
	return &capexecution.GasEstimate{Estimated: estimated, Mode: "static", ProfileUsed: true, Breakdown: breakdown}, nil
}
func init() { pluginkit.Register("query/default", New) }
