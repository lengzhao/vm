// Package estimator combines static gas estimation and transaction simulation.
package estimator

import (
	"context"
	"fmt"

	"github.com/lengzhao/pluginkit"

	capcontract "github.com/lengzhao/vm/cap/contract"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
)

type Deps struct {
	Contracts capcontract.ContractResolver `json:"contracts"`
	Estimator capgas.GasEstimator          `json:"estimator"`
	Simulator capexecution.Simulator       `json:"simulator"`
}
type Service struct{ deps Deps }

func New(_ struct{}, d Deps) (*Service, error) {
	if d.Contracts == nil || d.Estimator == nil || d.Simulator == nil {
		return nil, fmt.Errorf("gas estimation capabilities required")
	}
	return &Service{deps: d}, nil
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
	c, err := e.deps.Contracts.Resolve(ctx, address)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.Artifact == nil || c.Address != address {
		return nil, fmt.Errorf("contract reader returned no valid binding")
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
func init() { pluginkit.Register("gas/estimator", New) }
