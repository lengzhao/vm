package execution

import (
	"fmt"
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

func checkABI(a *capartifact.Artifact, name string, args []capprotocol.Value, expected *binary.Schema) error {
	if a.ABI == nil {
		return callError(capprotocol.CodeUnsupportedABI, "missing ABI")
	}
	for _, fn := range a.ABI.Functions {
		if fn.Name != name {
			continue
		}
		if len(fn.Inputs) != len(args) {
			return callError(capprotocol.CodeInvalidArguments, "wrong argument count")
		}
		if e := capprotocol.ValidateValues(args); e != nil {
			return callError(capprotocol.CodeInvalidArguments, e.Error())
		}
		for i, p := range fn.Inputs {
			if e := capprotocol.CheckType(args[i].Type, paramSchema(p)); e != nil {
				return callError(capprotocol.CodeInvalidArguments, fmt.Sprintf("arg %d: %v", i, e))
			}
		}
		result := binary.Schema{Kind: "unit"}
		if len(fn.Outputs) > 0 && fn.Outputs[0].Type != "error" {
			result = paramSchema(fn.Outputs[0])
		}
		if expected != nil {
			if e := capprotocol.CheckType(*expected, result); e != nil {
				return callError(capprotocol.CodeInvalidResult, e.Error())
			}
		}
		return nil
	}
	return callError(capprotocol.CodeUnknownFunction, "unknown function: "+name)
}
func paramSchema(p abi.Parameter) binary.Schema {
	if p.Schema != nil {
		return *p.Schema
	}
	return binary.Schema{Kind: p.Type}
}

func checkResult(a *capartifact.Artifact, name string, result capprotocol.Value) error {
	if e := capprotocol.ValidateValue(result); e != nil {
		return callError(capprotocol.CodeInvalidResponse, e.Error())
	}
	for _, fn := range a.ABI.Functions {
		if fn.Name != name {
			continue
		}
		s := binary.Schema{Kind: "unit"}
		if len(fn.Outputs) > 0 && fn.Outputs[0].Type != "error" {
			s = paramSchema(fn.Outputs[0])
		}
		if e := capprotocol.CheckType(result.Type, s); e != nil {
			return callError(capprotocol.CodeInvalidResult, e.Error())
		}
		return nil
	}
	return callError(capprotocol.CodeUnknownFunction, "unknown result function")
}
