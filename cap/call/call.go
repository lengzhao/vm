package call

import (
	"context"
	binary "github.com/lengzhao/binary"

	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
)

const (
	DefaultMaxCallDepth                       = 8
	MaxCallDepth                              = 32
	MaxCrossCalls                             = 1024
	MaxCrossResultBytes                       = capprotocol.MaxCrossResultBytes
	MaxCallEventBytes                         = 1 << 20
	CodeCallFailure     capprotocol.ErrorCode = "CALL_FAILURE"
	CodeCallDepth       capprotocol.ErrorCode = "CALL_DEPTH_EXCEEDED"
	CodeReentrancy      capprotocol.ErrorCode = "REENTRANCY"
)

// CrossCallRequest carries the call point's inclusive gas and preceding events.
// It never grants transaction completion or sender/context selection.
type CrossCallRequest struct {
	ViewOnly           bool // Require a validated View target, even from a Write frame.
	Address            string
	Function           string
	Args               []capprotocol.Value
	ExpectedReturnType *binary.Schema
	GasConsumed        uint64
	Events             []caphost.Event
}

type ContractCaller interface {
	Call(context.Context, CrossCallRequest) (*caprunner.CallResult, error)
}

type contractCallerKey struct{}

func WithContractCaller(ctx context.Context, caller ContractCaller) context.Context {
	return context.WithValue(ctx, contractCallerKey{}, caller)
}

func ContractCallerFromContext(ctx context.Context) (ContractCaller, bool) {
	c, ok := ctx.Value(contractCallerKey{}).(ContractCaller)
	return c, ok && c != nil
}
