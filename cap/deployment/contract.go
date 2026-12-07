package deployment

import (
	"context"
)

// ContractDeployer owns address assignment and deployment acceptance rules.
type ContractDeployer interface {
	Deploy(context.Context, DeploymentRequest) (string, error)
}
