package execution

import (
	"context"
)

type Simulator interface {
	DryRun(context.Context, ExecutionRequest) (*ExecuteResult, error)
}
