// Package contract binds a deployed address to immutable code.
package contract

import (
	"context"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/deployment"
)

type Contract struct {
	Address    string
	Deployment *deployment.DeploymentRecord
	*artifact.Artifact
}
type ContractReader interface {
	Get(context.Context, string) (*Contract, error)
}
type ContractCreator interface {
	Create(context.Context, string, *Contract) error
}
type ContractStore interface {
	ContractReader
	ContractCreator
}

// ContractValidator owns deployment identity rules, independently of code acceptance.
type ContractValidator interface {
	ValidateContract(context.Context, *Contract) error
}

// ContractResolver returns a binding after checking address, deployment and artifact acceptance.
type ContractResolver interface {
	Resolve(context.Context, string) (*Contract, error)
}
