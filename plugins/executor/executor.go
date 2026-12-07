package executor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lengzhao/pluginkit"

	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
)

type Deps struct {
	State  capstate.StateStore              `json:"state"`
	Kernel capexecution.TransactionExecutor `json:"kernel"`
}
type Config struct {
	ExecutionTimeout string `json:"executionTimeout"`
}
type Service struct {
	deps    Deps
	timeout time.Duration
}

func New(c Config, d Deps) (*Service, error) {
	if d.State == nil || d.Kernel == nil {
		return nil, fmt.Errorf("state and kernel required")
	}
	timeout := 30 * time.Second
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
	return &Service{deps: d, timeout: timeout}, nil
}
func (e *Service) Execute(ctx context.Context, req capexecution.ExecutionRequest) (*capexecution.ExecuteResult, error) {
	return e.execute(ctx, req, false)
}
func (e *Service) DryRun(ctx context.Context, req capexecution.ExecutionRequest) (*capexecution.ExecuteResult, error) {
	return e.execute(ctx, req, true)
}
func (e *Service) execute(ctx context.Context, req capexecution.ExecutionRequest, dryRun bool) (out *capexecution.ExecuteResult, executionErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Address == "" || req.Function == "" {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidRequest, Message: "contract address and function required"}
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	tx, err := e.deps.State.Begin(ctx)
	if err != nil {
		return nil, stateError(err)
	}
	if tx == nil {
		return nil, stateError(fmt.Errorf("state store returned nil transaction"))
	}
	committed := false
	defer func() {
		if !committed {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				executionErr = errors.Join(executionErr, stateError(rollbackErr))
			}
		}
		if executionErr != nil && out != nil {
			out.Data = nil
			out.Events = nil
		}
	}()
	out, executionErr = e.deps.Kernel.ExecuteTransaction(ctx, req, capstate.Restrict(tx))
	if executionErr == nil && ctx.Err() != nil {
		executionErr = stateError(ctx.Err())
	}
	if executionErr == nil && out == nil {
		executionErr = &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidResponse, Message: "kernel returned nil result"}
	}
	if executionErr == nil && !dryRun {
		if commitErr := tx.Commit(ctx); commitErr != nil {
			executionErr = stateError(commitErr)
		} else {
			committed = true
		}
	}
	if dryRun && out != nil {
		out.Events = nil
	}
	return out, executionErr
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

func init() { pluginkit.Register("executor/default", New) }
