package execution

import (
	"fmt"

	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

type checkedCall struct {
	readOnly bool
	result   binary.Schema
}

func lookup(a *capartifact.Artifact, name string) *abi.Function {
	for i := range a.ABI.Functions {
		fn := &a.ABI.Functions[i]
		if fn.Name == name {
			return fn
		}
	}
	return nil
}

func checkABI(a *capartifact.Artifact, name string, args []capprotocol.Value, expected *binary.Schema) (checkedCall, error) {
	if a.ABI == nil {
		return checkedCall{}, callError(capprotocol.CodeUnsupportedABI, "missing ABI")
	}
	fn := lookup(a, name)
	if fn == nil {
		return checkedCall{}, callError(capprotocol.CodeUnknownFunction, "unknown function: "+name)
	}
	if len(fn.Inputs) != len(args) {
		return checkedCall{}, callError(capprotocol.CodeInvalidArguments, "wrong argument count")
	}
	if e := capprotocol.ValidateValues(args); e != nil {
		return checkedCall{}, callError(capprotocol.CodeInvalidArguments, e.Error())
	}
	for i, p := range fn.Inputs {
		if e := capprotocol.CheckType(args[i].Type, paramSchema(p)); e != nil {
			return checkedCall{}, callError(capprotocol.CodeInvalidArguments, fmt.Sprintf("arg %d: %v", i, e))
		}
	}
	result := binary.Schema{Kind: "unit"}
	if len(fn.Outputs) > 0 && fn.Outputs[0].Type != "error" {
		result = paramSchema(fn.Outputs[0])
	}
	if expected != nil {
		if e := capprotocol.CheckType(*expected, result); e != nil {
			return checkedCall{}, callError(capprotocol.CodeInvalidResult, e.Error())
		}
	}
	return checkedCall{readOnly: fn.View, result: result}, nil
}

func paramSchema(p abi.Parameter) binary.Schema {
	if p.Schema != nil {
		return *p.Schema
	}
	return binary.Schema{Kind: p.Type}
}

func (c checkedCall) checkResult(result capprotocol.Value) error {
	if e := capprotocol.ValidateValue(result); e != nil {
		return callError(capprotocol.CodeInvalidResponse, e.Error())
	}
	if e := capprotocol.CheckType(result.Type, c.result); e != nil {
		return callError(capprotocol.CodeInvalidResult, e.Error())
	}
	return nil
}
