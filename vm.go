// Package vm opens explicitly configured Go contract applications.
// Register required plugins before Open (for example by importing plugins/all).
package vm

import (
	"context"
	"io"

	"github.com/lengzhao/vm/assembly"
	capapp "github.com/lengzhao/vm/cap/app"
)

// Runtime pairs the minimal application with its owning graph.
type Runtime struct {
	app capapp.App
	*assembly.Lifecycle
}

func (r *Runtime) App() capapp.App { return r.app }
func Open(ctx context.Context, cfg assembly.Config) (*Runtime, error) {
	app, life, err := assembly.BuildAs[capapp.App](ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Runtime{app, life}, nil
}
func Load(ctx context.Context, r io.Reader) (*Runtime, error) {
	cfg, err := assembly.Decode(r)
	if err != nil {
		return nil, err
	}
	return Open(ctx, cfg)
}
