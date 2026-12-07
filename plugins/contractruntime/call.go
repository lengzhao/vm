package contractruntime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/lengzhao/vm/cap/protocol"
	"io"
)

// Call invokes a different, inactive contract within the shared temporary store.
// The returned bytes encode the child's JSON result, not a Go typed value.
func Call(address, function string, args ...any) (data []byte, err error) {
	objectIO.Lock()
	defer objectIO.Unlock()
	defer func() {
		if err != nil && objectIO.callFailure == nil {
			objectIO.callFailure = err
		}
	}()
	if objectIO.callFailure != nil {
		return nil, objectIO.callFailure
	}
	consumeGas(protocol.GasCrossCall)
	if objectIO.reader == nil || objectIO.writer == nil {
		return nil, fmt.Errorf("call host unavailable")
	}
	objectIO.calls++
	if objectIO.calls > protocol.MaxObjectCalls {
		return nil, fmt.Errorf("host call limit exceeded")
	}
	if args == nil {
		args = []any{}
	}
	gas := usedGas()
	payload, err := json.Marshal(protocol.CrossCallRequest{Version: protocol.ProtocolVersion, Type: "call", Address: address, Function: function, Args: args, Gas: &gas, Events: drainEvents()})
	if err != nil {
		return nil, err
	}
	if len(payload) > 1<<20 {
		return nil, fmt.Errorf("call request exceeds 1 MiB")
	}
	if _, err = objectIO.writer.Write(append(payload, '\n')); err != nil {
		return nil, err
	}
	line, err := objectIO.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var response protocol.CrossCallResponse
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&response); err != nil {
		return nil, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, fmt.Errorf("multiple call replies")
	}
	if response.Version != protocol.ProtocolVersion || response.OK == nil || !*response.OK || response.Gas == nil || len(response.Result) > protocol.MaxCrossResultBytes || !json.Valid(response.Result) {
		return nil, fmt.Errorf("invalid cross-call reply")
	}
	consumeGas(*response.Gas)
	return response.Result, nil
}

// callFailure is reserved for entry code so an ignored local transport/encoding
// failure cannot turn into a successful transaction.
func callFailure() error { objectIO.Lock(); defer objectIO.Unlock(); return objectIO.callFailure }
