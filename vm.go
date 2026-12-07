// Package vm opens explicitly configured Go contract applications.
// Register required plugins before Open (for example by importing plugins/all).
package vm

import (
	"context"
	"github.com/lengzhao/vm/assembly"
)

func Open(ctx context.Context, cfg assembly.Config) (*assembly.Runtime, error) {
	return assembly.Build(ctx, cfg)
}
