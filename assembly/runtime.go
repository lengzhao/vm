package assembly

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lengzhao/pluginkit/build"

	capapp "github.com/lengzhao/vm/cap/app"
)

// Constructors must not acquire live resources. Start acquires them only after
// the complete graph has been constructed and type checked by PluginKit.
type Starter interface{ Start(context.Context) error }
type Stopper interface{ Stop(context.Context) error }

type Runtime struct {
	app      capapp.App
	Result   *build.Result
	mu       sync.Mutex
	stopped  bool
	stopErr  error
	shutdown []build.Instance
}

// App returns the configured application, or nil for a single-capability root
// that does not implement the application facade.
func (r *Runtime) App() capapp.App { return r.app }

func Build(ctx context.Context, cfg Config) (*Runtime, error) {
	if cfg.Root == "" || len(cfg.Plugins) == 0 {
		return nil, fmt.Errorf("root and plugins required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	engine, result, err := build.Build[capapp.App](ctx, cfg.Plugins, cfg.Root)
	if err != nil {
		return nil, err
	}
	return start(ctx, engine, result)
}

func start(ctx context.Context, e capapp.App, result *build.Result) (*Runtime, error) {
	rt := &Runtime{app: e, Result: result}
	for _, instance := range result.Instances {
		err := ctx.Err()
		if err == nil {
			if s, ok := instance.Value.(Starter); ok {
				// Include the attempted instance: Start may acquire resources before failing.
				rt.shutdown = append(rt.shutdown, instance)
				err = s.Start(ctx)
			}
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			stopErr := rt.Stop(cleanup)
			cancel()
			return nil, errors.Join(fmt.Errorf("start plugin %q: %w", instance.ID, err), stopErr)
		}
	}
	// After successful startup, Stop-only plugins may lazily acquire resources.
	rt.shutdown = append([]build.Instance(nil), result.Instances...)
	return rt, nil
}

// Stop releases resources in reverse dependency order. Cancellation retains
// pending plugins for retry; successfully stopped plugins are never called twice.
func (r *Runtime) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return r.stopErr
	}
	for len(r.shutdown) > 0 {
		// Keep unattempted plugins queued when this shutdown's budget runs out.
		if err := ctx.Err(); err != nil {
			return errors.Join(r.stopErr, err)
		}
		i := len(r.shutdown) - 1
		instance := r.shutdown[i]
		var err error
		if stopper, ok := instance.Value.(Stopper); ok {
			err = stopper.Stop(ctx)
		}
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
	r.stopped = true
	return r.stopErr
}

// BuildAs supports execution-only or compiler-only roots with the same lifecycle handling.
// Runtime.App() returns non-nil only for roots that also implement the application facade.
func BuildAs[T any](ctx context.Context, cfg Config) (T, *Runtime, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	root, result, err := build.Build[T](ctx, cfg.Plugins, cfg.Root)
	if err != nil {
		return zero, nil, err
	}
	app, _ := any(root).(capapp.App)
	rt, err := start(ctx, app, result)
	if err != nil {
		return zero, nil, err
	}
	return root, rt, nil
}
