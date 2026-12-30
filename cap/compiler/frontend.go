package compiler

import (
	"context"

	"github.com/lengzhao/vm/cap/abi"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/gas"
)

// Prepared binds Go contract semantics before selecting a build environment.
type Prepared struct {
	IntegerBits             int
	Source, Entry, PolicyID string
	ABI                     *abi.ABI
	GasProfile              *gas.GasProfile
	Guarantees              artifact.PolicyGuarantees
}
type Frontend interface {
	Prepare(context.Context, string) (Prepared, error)
}
