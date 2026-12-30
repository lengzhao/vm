package assembly

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/pluginkit/build"
)

type Lifecycle struct {
	Result   *build.Result
	mu       sync.Mutex
	stopErr  error
	shutdown []build.Instance
}

func start(ctx context.Context, result *build.Result) (*Lifecycle, error) {
	rt := &Lifecycle{Result: result}
	for _, instance := range result.Instances {
		err := ctx.Err()
		if err == nil {
			if _, ok := instance.Value.(pluginkit.Closer); ok {
				// Queue before Prepare so a partially acquired resource is released.
				rt.shutdown = append(rt.shutdown, instance)
			}
			if prep, ok := instance.Value.(pluginkit.Preparer); ok {
				err = prep.Prepare(ctx)
				if err == nil {
					err = ctx.Err()
				}
			}
		}
		if err != nil {
			// Close-only plugins cannot acquire resources until the graph is live.
			rt.shutdown = slices.DeleteFunc(rt.shutdown, func(i build.Instance) bool {
				_, prepared := i.Value.(pluginkit.Preparer)
				return !prepared
			})
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return nil, errors.Join(fmt.Errorf("start plugin %q: %w", instance.ID, err), rt.Stop(cleanup))
		}
	}
	return rt, nil
}

// Stop releases resources in reverse dependency order. Cancellation retains
// pending plugins for retry; successfully stopped plugins are never called twice.
func (r *Lifecycle) Stop(ctx context.Context) error {
	ctx = nonNilContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	for len(r.shutdown) > 0 {
		// Keep unattempted plugins queued when this shutdown's budget runs out.
		if err := ctx.Err(); err != nil {
			return errors.Join(r.stopErr, err)
		}
		i := len(r.shutdown) - 1
		instance := r.shutdown[i]
		err := instance.Value.(pluginkit.Closer).Close(ctx)
		if err != nil {
			wrapped := fmt.Errorf("stop plugin %q: %w", instance.ID, err)
			// Cancellation is an incomplete shutdown attempt, not a permanent
			// plugin failure. Retain this plugin and its dependencies for retry.
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return errors.Join(r.stopErr, wrapped)
			}
			r.stopErr = errors.Join(r.stopErr, wrapped)
		}
		r.shutdown = r.shutdown[:i]
	}

	return r.stopErr
}

// BuildAs supports execution-only or compiler-only roots with the same lifecycle handling.
func BuildAs[T any](ctx context.Context, cfg Config) (T, *Lifecycle, error) {
	var zero T
	if len(cfg.Roots) != 0 || cfg.Root == "" || len(cfg.Plugins) == 0 {
		return zero, nil, fmt.Errorf("root and plugins required")
	}

	ctx = nonNilContext(ctx)
	root, result, err := build.Build[T](ctx, cfg.Plugins, cfg.Root)
	if err != nil {
		return zero, nil, err
	}
	return activate(ctx, root, result)
}

func activate[T any](ctx context.Context, root T, result *build.Result) (T, *Lifecycle, error) {
	var zero T

	rt, err := start(ctx, result)
	if err != nil {
		return zero, nil, err
	}
	return root, rt, nil
}

// BuildInto binds a graph to the JSON-tagged fields of a consumer struct.
// Every top-level entry is a field. Use BuildAs for a single reachable root.
// No partially prepared services escape on failure.
func BuildInto[T any](ctx context.Context, plugins map[string]any) (T, *Lifecycle, error) {
	var target, zero T
	ctx = nonNilContext(ctx)
	result, err := build.BuildInto(ctx, plugins, &target)
	if err != nil {
		return zero, nil, err
	}
	return activate(ctx, target, result)
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
