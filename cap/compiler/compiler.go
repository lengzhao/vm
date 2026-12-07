package compiler

import (
	"context"

	capartifact "github.com/lengzhao/vm/cap/artifact"
)

// ContractCompiler produces one executable artifact from source.
type ContractCompiler interface {
	Compile(context.Context, string) (*capartifact.Artifact, error)
}
