package execution

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/lengzhao/vm/callcontext"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcall "github.com/lengzhao/vm/cap/call"
	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/defaultobject"
)

// callSession owns one temporary store for the entire tree. Only execute can
// publish it. There are no child commits, savepoints or compensating writes.
type callSession struct {
	engine     *Kernel
	ctx        context.Context
	tx         capstate.ReadWriter
	mu         sync.Mutex
	err        error
	calls      int
	eventBytes int
}

func callError(code capprotocol.ErrorCode, message string) error {
	return &capprotocol.ExecutionError{Code: code, Message: message}
}

func (s *callSession) fail(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.err = err
	}
	return s.err
}

func (s *callSession) failure() error { s.mu.Lock(); defer s.mu.Unlock(); return s.err }

func (s *callSession) events(events []caphost.Event) error {
	if len(events) == 0 {
		return nil
	}
	encoded, err := json.Marshal(events)
	if err != nil {
		return s.fail(callError(capprotocol.CodeInvalidResult, err.Error()))
	}
	s.mu.Lock()
	s.eventBytes += len(encoded)
	exceeded := s.eventBytes > capcall.MaxCallEventBytes
	s.mu.Unlock()
	if exceeded {
		return s.fail(callError(capprotocol.CodeOutputLimit, "call tree events exceed 1 MiB"))
	}
	return nil
}

type callFrame struct {
	readOnly bool
	session  *callSession
	address  string
	stack    []string
	cc       *caphost.CallContext
	limit    uint64
	mu       sync.Mutex // serializes child calls; each child has its own frame lock
	floor    uint64
	events   []caphost.Event
	closed   bool
}

func (s *callSession) run(ctx context.Context, contract *capartifact.Artifact, address, function string, args []any, cc *caphost.CallContext, stack []string) (*caprunner.CallResult, error) {
	if err := s.failure(); err != nil {
		return nil, err
	}
	values, e := capprotocol.EncodeValues(args, nil)
	if e != nil {
		return nil, s.fail(callError(capprotocol.CodeInvalidArguments, e.Error()))
	}
	call, e := checkABI(contract, function, values, nil)
	if e != nil {
		return nil, s.fail(e)
	}
	return s.runChecked(ctx, contract, address, function, valueArgs(values), cc, stack, call)
}

func (s *callSession) runChecked(ctx context.Context, contract *capartifact.Artifact, address, function string, args []any, cc *caphost.CallContext, stack []string, call checkedCall) (*caprunner.CallResult, error) {
	if err := s.failure(); err != nil {
		return nil, err
	}
	f := &callFrame{readOnly: call.readOnly, session: s, address: address, stack: stack, cc: cc}
	if cc.GasLimit != nil {
		f.limit = *cc.GasLimit
	}
	tx := s.tx
	if f.readOnly {
		tx = viewState{s}
	}
	object := defaultobject.Bind(tx, caphost.Address(address))
	ctx = caphost.WithObjectStore(ctx, object)
	var objects capobjects.ObjectSession
	if s.engine.deps.Objects != nil {
		scope := capobjects.ObjectScope{Contract: caphost.Address(address)}
		if cc.Sender != nil {
			scope.Sender = *cc.Sender
		}
		objects = s.engine.deps.Objects.Bind(tx, scope)
		if objects == nil {
			return nil, s.fail(stateError(fmt.Errorf("object service returned nil session")))
		}
		if f.readOnly {
			objects = viewObjects{objects, s}
		}
		ctx = capobjects.WithObjects(ctx, objects)
		defer objects.Close()
	}
	ctx = capcall.WithContractCaller(ctx, f)
	ctx = callcontext.WithCallContext(ctx, cc)
	ctx = callcontext.WithGasLimit(ctx, f.limit)
	result, err := s.engine.deps.Runner.Run(ctx, contract, caprunner.CallRequest{Function: function, Args: args})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	if err == nil && ctx.Err() != nil {
		err = stateError(ctx.Err())
	}
	if err == nil && object.Err() != nil {
		err = stateError(object.Err())
	}
	if err == nil && objects != nil && objects.Err() != nil {
		if business, ok := objects.Err().(*capprotocol.ExecutionError); ok && business.Code == capobjects.CodeObjectFailure {
			err = business
		} else {
			err = stateError(objects.Err())
		}
	}
	if result == nil {
		if err == nil {
			err = callError(capprotocol.CodeInvalidResponse, "runner returned nil result")
		}
		if f.floor > 0 {
			result = &caprunner.CallResult{GasConsumed: f.floor}
		}
	} else {
		if err == nil && (result.GasConsumed < f.floor || (f.limit > 0 && result.GasConsumed > f.limit)) {
			err = callError(capprotocol.CodeGasLimitExceeded, "call frame gas exceeds budget or omits child gas")
		}
		if result.GasConsumed < f.floor {
			result.GasConsumed = f.floor
		}
		if err == nil {
			err = call.checkResult(capprotocol.Value{Type: result.Type, Data: result.Data})
		}
		if err == nil {
			err = f.recordEvents(result.Events)
		}
		result = &caprunner.CallResult{Data: result.Data, Type: result.Type, GasConsumed: result.GasConsumed, Events: f.events, Stdout: result.Stdout, Stderr: result.Stderr}
	}
	if err != nil {
		err = s.fail(err)
	} else {
		err = s.failure()
	}
	return result, err
}

func (f *callFrame) Call(ctx context.Context, req capcall.CrossCallRequest) (*caprunner.CallResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.session
	if f.closed {
		return nil, callError(capcall.CodeCallFailure, "call frame already finished")
	}
	reject := func(err error) (*caprunner.CallResult, error) { return nil, s.fail(err) }
	if err := s.failure(); err != nil {
		return nil, err
	}
	if err := s.ctx.Err(); err != nil {
		return reject(stateError(err))
	}
	if err := ctx.Err(); err != nil {
		return reject(stateError(err))
	}
	if req.Address == "" || req.Function == "" {
		return reject(callError(capcall.CodeCallFailure, "target address and function required"))
	}
	if req.GasConsumed < f.floor || req.GasConsumed-f.floor < capprotocol.GasCrossCall {
		return reject(callError(capprotocol.CodeInvalidResponse, "undercharged cross-contract call"))
	}
	f.floor = req.GasConsumed
	if len(f.stack) >= s.engine.options.MaxCallDepth {
		return reject(callError(capcall.CodeCallDepth, "maximum call depth exceeded"))
	}
	for _, address := range f.stack {
		if req.Address == address {
			return reject(callError(capcall.CodeReentrancy, "contract already active in call stack"))
		}
	}
	remaining := uint64(0)
	if f.limit > 0 {
		if req.GasConsumed >= f.limit || f.limit-req.GasConsumed < capprotocol.GasEntryBase {
			return reject(callError(capprotocol.CodeGasLimitExceeded, "insufficient remaining gas for child"))
		}
		remaining = f.limit - req.GasConsumed
	}
	s.mu.Lock()
	s.calls++
	exceeded := s.calls > capcall.MaxCrossCalls
	s.mu.Unlock()
	if exceeded {
		return reject(callError(capcall.CodeCallFailure, "cross-contract call limit exceeded"))
	}
	if f.readOnly && !req.ViewOnly {
		return nil, s.violation()
	}
	if err := f.recordEvents(req.Events); err != nil {
		return nil, err
	}

	// An operation cannot detach the nested call from the root deadline, even if
	// a custom runner supplies a fresh context.
	childCtx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	contract, err := s.engine.Resolve(childCtx, req.Address)
	if err != nil {
		return reject(err)
	}
	call, err := checkABI(contract.Artifact, req.Function, req.Args, req.ExpectedReturnType)
	if err != nil {
		return reject(err)
	}
	if req.ViewOnly && !call.readOnly {
		return nil, s.violation()
	}
	childCC := *f.cc
	sender, address := caphost.Address(f.address), caphost.Address(req.Address)
	childCC.Sender = &sender
	childCC.ContractAddress = &address
	childCC.GasLimit = &remaining
	stack := append(append([]string(nil), f.stack...), req.Address)
	result, err := s.runChecked(childCtx, contract.Artifact, req.Address, req.Function, valueArgs(req.Args), &childCC, stack, call)
	if result != nil {
		if result.GasConsumed > ^uint64(0)-req.GasConsumed {
			return reject(callError(capprotocol.CodeGasLimitExceeded, "cross-contract gas overflow"))
		}
		f.floor = req.GasConsumed + result.GasConsumed
		if f.limit > 0 && f.floor > f.limit {
			return reject(callError(capprotocol.CodeGasLimitExceeded, "child exceeds shared gas budget"))
		}
	}
	if err != nil {
		return nil, s.fail(err)
	}
	if result == nil {
		return reject(callError(capprotocol.CodeInvalidResponse, "nil child result"))
	}
	if len(result.Data) > capcall.MaxCrossResultBytes {
		return reject(callError(capprotocol.CodeInvalidResponse, "invalid or oversized child JSON result"))
	}
	f.events = append(f.events, result.Events...)
	return &caprunner.CallResult{Data: result.Data, Type: result.Type, GasConsumed: result.GasConsumed}, nil
}

var _ capcall.ContractCaller = (*callFrame)(nil)

func valueArgs(values []capprotocol.Value) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func (s *callSession) violation() error {
	return s.fail(callError(capcall.CodeCallFailure, "read-only frame violation"))
}

type viewState struct{ s *callSession }

func (v viewState) Get(ctx context.Context, k capstate.StateKey) ([]byte, bool, error) {
	return v.s.tx.Get(ctx, k)
}

func (v viewState) Set(context.Context, capstate.StateKey, []byte) error { return v.s.violation() }

func (v viewState) Delete(context.Context, capstate.StateKey) error { return v.s.violation() }

type viewObjects struct {
	capobjects.ObjectSession
	s *callSession
}

func (v viewObjects) Apply(ctx context.Context, c capobjects.ObjectCommand) (capobjects.ObjectReply, error) {
	switch c.Op {
	case "get", "owner":
		return v.ObjectSession.Apply(ctx, c)
	default:
		return capobjects.ObjectReply{}, v.s.violation()
	}
}

func (f *callFrame) recordEvents(events []caphost.Event) error {
	if f.readOnly && len(events) > 0 {
		return f.session.violation()
	}
	if err := f.session.events(events); err != nil {
		return err
	}
	f.events = append(f.events, events...)
	return nil
}
