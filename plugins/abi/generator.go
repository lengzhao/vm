package abi

import (
	"github.com/lengzhao/vm/abi"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

type Generator struct{}

func NewGenerator() *Generator { return &Generator{} }
func (*Generator) Generate(source string) (*abi.ABI, error) {
	a, err := abi.ExtractCallableABI([]byte(source))
	if err != nil {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeUnsupportedABI, Message: err.Error(), Cause: err}
	}
	return a, nil
}
