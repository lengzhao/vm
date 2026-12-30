// Package builder defines target-independent Go toolchain execution.
package builder

import (
	"context"
)

type Target struct {
	OS, Arch    string
	IntegerBits int
}

// Toolchain is one probed, pinned build environment; actual identity participates in the artifact.
type Toolchain struct {
	IntegerBits                                        int
	GOOS, GOARCH, Image, BinarySHA256, Binary, Version string
	CGOEnabled                                         bool
	Recipe                                             string
	Flags                                              []string
	Env                                                []string
}
type Plan struct{ Directory, Output string }
type Builder interface {
	Probe(context.Context, Target) (Toolchain, error)
	Build(context.Context, Toolchain, Plan) (string, error)
}
