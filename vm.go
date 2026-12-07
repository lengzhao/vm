// Package vm opens explicitly configured Go contract applications.
// Register required plugins before Open (for example by importing plugins/all).
package vm

import (
	"context"

	"github.com/lengzhao/vm/assembly"
	capapp "github.com/lengzhao/vm/cap/app"
)

// Runtime exposes the application and owns the configured plugin graph's lifecycle.
// Assembly diagnostics remain available through assembly.Build.
type Runtime interface {
	App() capapp.App
	Stop(context.Context) error
}

var _ Runtime = (*assembly.Runtime)(nil)

// Open builds and starts the configured application. On failure it returns nil.
func Open(ctx context.Context, cfg assembly.Config) (Runtime, error) {
	rt, err := assembly.Build(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return rt, nil
}
