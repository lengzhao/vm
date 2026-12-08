package execution

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	binary "github.com/lengzhao/binary"

	capcall "github.com/lengzhao/vm/cap/call"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

func (o *objectOutput) handleCall(line []byte) error {
	reject := func(code capprotocol.ErrorCode, err error) error { o.fail(code, err); return err }
	if err := interruption(o.ctx); err != nil {
		o.err = err
		o.cancel()
		return err
	}
	var req capprotocol.CrossCallRequest
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&req); err != nil {
		return reject(capprotocol.CodeInvalidResponse, err)
	}
	if e := capprotocol.ValidateValues(req.Args); e != nil {
		return reject(capprotocol.CodeInvalidResponse, e)
	}
	if req.ExpectedReturnType != nil {
		if e := binary.NewCodec(nil).CheckSchema(*req.ExpectedReturnType); e != nil {
			return reject(capprotocol.CodeInvalidResponse, e)
		}
	}
	o.calls++
	if req.Version != capprotocol.ProtocolVersion || req.Gas == nil || req.Args == nil || req.Address == "" || req.Function == "" || o.calls > caphost.MaxObjectCalls {
		return reject(capprotocol.CodeInvalidResponse, fmt.Errorf("invalid cross-call request"))
	}
	if *req.Gas < o.gasFloor || *req.Gas-o.gasFloor < capprotocol.GasCrossCall {
		return reject(capprotocol.CodeInvalidResponse, fmt.Errorf("undercharged cross-call"))
	}
	if o.gasLimit > 0 && *req.Gas >= o.gasLimit {
		return reject(capprotocol.CodeGasLimitExceeded, fmt.Errorf("no remaining cross-call gas"))
	}
	o.gasFloor = *req.Gas
	caller, ok := capcall.ContractCallerFromContext(o.ctx)
	if !ok {
		return reject(capcall.CodeCallFailure, fmt.Errorf("cross-contract caller unavailable"))
	}
	events := make([]caphost.Event, len(req.Events))
	for i, event := range req.Events {
		events[i] = caphost.Event{Name: event.Name, Fields: event.Fields}
	}
	result, err := caller.Call(o.ctx, capcall.CrossCallRequest{Address: req.Address, Function: req.Function, Args: req.Args, ExpectedReturnType: req.ExpectedReturnType, GasConsumed: *req.Gas, Events: events})
	if err != nil {
		code := capcall.CodeCallFailure
		var ee *capprotocol.ExecutionError
		if errors.As(err, &ee) {
			code = ee.Code
		}
		return reject(code, err)
	}
	if result == nil || len(result.Data) > capcall.MaxCrossResultBytes {
		return reject(capprotocol.CodeInvalidResponse, fmt.Errorf("invalid child result"))
	}
	if result.GasConsumed > ^uint64(0)-*req.Gas {
		return reject(capprotocol.CodeGasLimitExceeded, fmt.Errorf("cross-call gas overflow"))
	}
	o.gasFloor = *req.Gas + result.GasConsumed
	if o.gasLimit > 0 && o.gasFloor > o.gasLimit {
		return reject(capprotocol.CodeGasLimitExceeded, fmt.Errorf("child exceeds shared gas budget"))
	}
	value := capprotocol.Value{Type: result.Type, Data: result.Data}
	if err := capprotocol.ValidateValue(value); err != nil {
		return reject(capprotocol.CodeInvalidResponse, err)
	}
	ok = true
	gas := result.GasConsumed
	payload, err := json.Marshal(capprotocol.CrossCallResponse{Version: capprotocol.ProtocolVersion, OK: &ok, Result: value, Gas: &gas})
	if err != nil {
		return reject(capprotocol.CodeInvalidResponse, err)
	}
	return o.sendReply(payload)
}
