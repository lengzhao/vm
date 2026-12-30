package execution

import (
	"context"

	"github.com/lengzhao/vm/cap/abi"
	caphost "github.com/lengzhao/vm/cap/host"
)

// ExecutionRequest contains call data; cancellation belongs to context.Context.
type ExecutionRequest struct {
	Address     string
	Function    string
	Args        []any
	CallContext *caphost.CallContext
}

type Executor interface {
	Execute(context.Context, ExecutionRequest) (*ExecuteResult, error)
}

type ABIService interface {
	GenerateABI(context.Context, string) (*abi.ABI, error)
}

type GasEstimationService interface {
	EstimateGas(context.Context, string, string, *EstimateOptions) (*GasEstimate, error)
}
