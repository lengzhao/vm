package contractruntime

import (
	"bytes"
	"encoding/json"
	"fmt"
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/protocol"
	"io"
)

// Call invokes a different, inactive contract within the shared temporary store.
// The returned bytes are the child's deterministic binary result.
func Call(address, function string, args ...any) ([]byte, error) {
	v, e := call(address, function, nil, args...)
	return v.Data, e
}
func call(address, function string, expected *binary.Schema, args ...any) (result protocol.Value, err error) {
	values, err := protocol.EncodeValues(args, consumeGas)
	if err != nil {
		return result, codecError(err)
	}
	objectIO.Lock()
	defer objectIO.Unlock()
	defer func() {
		if err != nil && objectIO.callFailure == nil {
			objectIO.callFailure = err
		}
	}()
	if objectIO.callFailure != nil {
		return result, objectIO.callFailure
	}
	consumeGas(protocol.GasCrossCall)
	if objectIO.reader == nil || objectIO.writer == nil {
		return result, fmt.Errorf("call host unavailable")
	}
	objectIO.calls++
	if objectIO.calls > protocol.MaxObjectCalls {
		return result, fmt.Errorf("host call limit exceeded")
	}

	gas := usedGas()
	payload, err := json.Marshal(protocol.CrossCallRequest{Version: protocol.ProtocolVersion, Type: "call", Address: address, Function: function, Args: values, ExpectedReturnType: expected, Gas: &gas, Events: drainEvents()})
	if err != nil {
		return result, err
	}
	if len(payload) > 1<<20 {
		return result, fmt.Errorf("call request exceeds 1 MiB")
	}
	if _, err = objectIO.writer.Write(append(payload, '\n')); err != nil {
		return result, err
	}
	line, err := objectIO.reader.ReadBytes('\n')
	if err != nil {
		return result, err
	}
	var response protocol.CrossCallResponse
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&response); err != nil {
		return result, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return result, fmt.Errorf("multiple call replies")
	}
	if response.Version != protocol.ProtocolVersion || response.OK == nil || !*response.OK || response.Gas == nil || len(response.Result.Data) > protocol.MaxCrossResultBytes {
		return result, fmt.Errorf("invalid cross-call reply")
	}
	consumeGas(*response.Gas)
	if err = binary.NewCodec(consumeGas).Validate(response.Result.Type, response.Result.Data); err != nil {
		return result, err
	}
	if expected != nil {
		if err = protocol.CheckType(response.Result.Type, *expected); err != nil {
			return result, err
		}
	}
	return response.Result, nil
}

// callFailure is reserved for entry code so an ignored local transport/encoding
// failure cannot turn into a successful transaction.
func callFailure() error { objectIO.Lock(); defer objectIO.Unlock(); return objectIO.callFailure }
