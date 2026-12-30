package vm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/vm"
	"github.com/lengzhao/vm/assembly"
	capapp "github.com/lengzhao/vm/cap/app"
	"github.com/lengzhao/vm/cap/artifact"
)

var _ func(context.Context, assembly.Config) (*vm.Runtime, error) = vm.Open

var startupFailure = errors.New("startup rejected")

type testApp struct {
	capapp.App
	failStart bool
	stops     int
}

func (a *testApp) Compile(context.Context, string) (*artifact.Artifact, error) {
	return &artifact.Artifact{}, nil
}
func (a *testApp) Prepare(context.Context) error {
	if a.failStart {
		return startupFailure
	}
	return nil
}
func (a *testApp) Close(context.Context) error { a.stops++; return nil }

func init() {
	pluginkit.Register("test/root-runtime", func(c struct {
		FailStart bool `json:"failStart"`
	}) (capapp.App, error) {
		return &testApp{failStart: c.FailStart}, nil
	})
}

func runtimeConfig(failStart bool) assembly.Config {
	return assembly.Config{Root: "app", Plugins: map[string]any{
		"app": map[string]any{"use": "test/root-runtime", "config": map[string]any{"failStart": failStart}},
	}}
}

func TestOpenExposesApplicationAndLifecycle(t *testing.T) {
	rt, err := vm.Open(context.Background(), runtimeConfig(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	app, ok := rt.App().(*testApp)
	if !ok || rt.App() != app {
		t.Fatal("application identity not preserved")
	}
	if result, err := rt.App().Compile(context.Background(), "source"); err != nil || result == nil {
		t.Fatalf("application capability unavailable: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := rt.Stop(ctx); !errors.Is(err, context.Canceled) || app.stops != 0 {
		t.Fatalf("canceled stop: %v, calls=%d", err, app.stops)
	}
	for i := 0; i < 2; i++ {
		if err := rt.Stop(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if app.stops != 1 {
		t.Fatalf("stop calls=%d, want 1", app.stops)
	}
}

func TestOpenStartupFailureReturnsNilInterface(t *testing.T) {
	rt, err := vm.Open(context.Background(), runtimeConfig(true))
	if !errors.Is(err, startupFailure) || rt != nil {
		t.Fatalf("runtime=%v, error=%v", rt, err)
	}
}

func TestOpenRejectsInvalidConfiguration(t *testing.T) {
	if rt, err := vm.Open(context.Background(), assembly.Config{}); err == nil || rt != nil {
		t.Fatalf("invalid application graph: runtime=%v, error=%v", rt, err)
	}
}
