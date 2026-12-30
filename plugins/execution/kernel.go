package execution

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lengzhao/vm/callcontext"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcall "github.com/lengzhao/vm/cap/call"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	capstate "github.com/lengzhao/vm/cap/state"
)

type Options struct {
	MaxCallDepth      int
	MaxGasLimit       uint64
	EnableGasMetering bool
	ExecutionTimeout  time.Duration
}
type Deps struct {
	Binding   capcontract.ContractValidator `json:"binding"`
	Objects   capobjects.ObjectService      `json:"objects,omitempty"`
	Contracts capcontract.ContractReader    `json:"contracts"`
	Runner    caprunner.Runner              `json:"runner"`
	Meters    capgas.GasMeterFactory        `json:"meters,omitempty"`
	Validator cappolicy.ArtifactValidator   `json:"validator"`
}
type Kernel struct {
	options Options
	deps    Deps
}

func NewKernel(o Options, d Deps) (*Kernel, error) {
	if d.Binding == nil || d.Contracts == nil || d.Runner == nil || d.Validator == nil || (o.EnableGasMetering && d.Meters == nil) {
		return nil, fmt.Errorf("execution dependencies required")
	}
	if o.MaxCallDepth == 0 {
		o.MaxCallDepth = capcall.DefaultMaxCallDepth
	}
	if o.MaxCallDepth < 1 || o.MaxCallDepth > capcall.MaxCallDepth {
		return nil, fmt.Errorf("invalid maxCallDepth")
	}

	return &Kernel{options: o, deps: d}, nil
}
func (e *Kernel) ExecuteTransaction(ctx context.Context, req capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if tx == nil {
		return nil, fmt.Errorf("state transaction required")
	}
	if req.Address == "" || req.Function == "" {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidRequest, Message: "contract address and function required"}
	}
	ctx, cancel := capexecution.Budget(ctx, e.options.ExecutionTimeout)
	defer cancel()
	contract, err := e.loadExecution(ctx, req.Address)
	if err != nil {
		return nil, err
	}
	return e.runTransaction(ctx, req, contract, capstate.Restrict(tx))
}
func (e *Kernel) loadExecution(ctx context.Context, address string) (*capartifact.Artifact, error) {
	c, err := e.Resolve(ctx, address)
	if err != nil {
		return nil, err
	}
	return c.Artifact, nil
}
func (e *Kernel) runTransaction(ctx context.Context, req capexecution.ExecutionRequest, contract *capartifact.Artifact, tx capstate.ReadWriter) (out *capexecution.ExecuteResult, executionErr error) {
	defer func() {
		if executionErr != nil && out != nil {
			out.Data = nil
			out.Events = nil
		}
	}()
	cc := req.CallContext
	if cc == nil {
		cc = &caphost.CallContext{}
	} else {
		snapshot := *cc
		cc = &snapshot
	}
	if cc.ContractAddress == nil {
		a := caphost.Address(req.Address)
		cc.ContractAddress = &a
	}
	resolved := callcontext.Resolve(cc)
	var meter capgas.GasMetering
	if e.options.EnableGasMetering {
		meter = e.deps.Meters.NewMeter()
		if meter == nil {
			return nil, fmt.Errorf("gas factory returned nil meter")
		}
		ceiling := e.options.MaxGasLimit
		if ceiling > 0 && (!resolved.GasLimitSet || resolved.GasLimit == 0 || resolved.GasLimit > ceiling) {
			resolved.GasLimit = ceiling
			resolved.GasLimitSet = true
		}
		if resolved.GasLimitSet {
			meter.SetGasLimit(resolved.GasLimit)
		}
		if ceiling > 0 {
			ctx = callcontext.WithGasLimit(ctx, ceiling)
		}
	}
	// Resolve Host exactly once and pass only isolated per-call values to Runner.
	cc = &caphost.CallContext{}
	if resolved.BlockHeightSet {
		cc.BlockHeight = &resolved.BlockHeight
	}
	if resolved.BlockTimeSet {
		cc.BlockTime = &resolved.BlockTime
	}
	if resolved.SenderSet {
		cc.Sender = &resolved.Sender
	}
	if resolved.ContractSet {
		cc.ContractAddress = &resolved.Contract
	}
	if resolved.GasLimitSet {
		cc.GasLimit = &resolved.GasLimit
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx = callcontext.WithCallContext(ctx, cc)
	session := &callSession{engine: e, ctx: ctx, tx: tx}
	result, err := session.run(ctx, contract, req.Address, req.Function, req.Args, cc, []string{req.Address})
	if result == nil {
		if err != nil {
			return nil, err
		}
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidResponse, Message: "runner returned nil result"}
	}
	out = &capexecution.ExecuteResult{Data: result.Data, Type: result.Type, Events: result.Events, GasConsumed: result.GasConsumed}
	if meter != nil {
		consumed := result.GasConsumed
		if consumed == 0 {
			consumed = 10
		}
		if gasErr := meter.ConsumeGas(consumed); gasErr != nil && err == nil {
			err = &capprotocol.ExecutionError{Code: capprotocol.CodeGasLimitExceeded, Message: gasErr.Error(), Cause: gasErr}
		}
	}
	if err == nil && ctx.Err() != nil {
		err = stateError(ctx.Err())
	}
	return out, err
}
func (e *Kernel) Get(ctx context.Context, address string) (*capcontract.Contract, error) {
	return e.Resolve(ctx, address)
}
func (e *Kernel) Resolve(ctx context.Context, address string) (*capcontract.Contract, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	contract, err := e.deps.Contracts.Get(ctx, address)
	if err != nil {
		return nil, err
	}
	if contract == nil || contract.Artifact == nil || contract.Address != address {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidResponse, Message: "contract reader returned an invalid binding"}
	}
	if err := e.deps.Binding.ValidateContract(ctx, contract); err != nil {
		return nil, err
	}
	if err := e.deps.Validator.ValidateArtifact(ctx, contract.Artifact); err != nil {
		return nil, err
	}
	return contract, nil
}
func stateError(err error) error {
	code := caphost.CodeStateFailure
	if errors.Is(err, capstate.ErrStateConflict) {
		code = caphost.CodeStateConflict
	}
	if errors.Is(err, context.Canceled) {
		code = capprotocol.CodeCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = capprotocol.CodeTimeout
	}
	return &capprotocol.ExecutionError{Code: code, Message: err.Error(), Cause: err}
}
