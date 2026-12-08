package compiler

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/lengzhao/vm/cap/builder"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/plugins/abi"
	builderplugin "github.com/lengzhao/vm/plugins/builder"
	"github.com/lengzhao/vm/plugins/gas"
	"github.com/lengzhao/vm/plugins/policy"
	"github.com/lengzhao/vm/plugins/security"
)

type rejectingBuilder struct{ called bool }

var errBuilder = errors.New("custom builder reached")

func (b *rejectingBuilder) Probe(context.Context, builder.Target) (builder.Toolchain, error) {
	b.called = true
	return builder.Toolchain{}, errBuilder
}
func (*rejectingBuilder) Build(context.Context, builder.Toolchain, builder.Plan) (string, error) {
	panic("build after failed probe")
}
func TestCompilerUsesReplaceableBuilder(t *testing.T) {
	b := &rejectingBuilder{}
	p, _ := policy.NewSource(policy.Options{}, security.NewReviewer())
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: p, ABI: abi.NewGenerator(), Injector: &gas.Injector{}, Profiler: &gas.Profiler{}, Builder: b})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n")
	if !errors.Is(err, errBuilder) || !b.called {
		t.Fatal(err, b.called)
	}
}

type rejectingFrontend struct{}

func (rejectingFrontend) Prepare(context.Context, string) (capcompiler.Prepared, error) {
	return capcompiler.Prepared{}, errBuilder
}
func TestCompilerAcceptsIndependentFrontend(t *testing.T) {
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Frontend: rejectingFrontend{}, Builder: &rejectingBuilder{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Compile(context.Background(), "source"); !errors.Is(err, errBuilder) {
		t.Fatal(err)
	}
}

type trackingBuilder struct {
	builder.Builder
	revision       string
	probes, builds int
}

func (b *trackingBuilder) Probe(ctx context.Context, target builder.Target) (builder.Toolchain, error) {
	b.probes++
	tc, err := b.Builder.Probe(ctx, target)
	if err == nil {
		tc.Recipe += "/revision-" + b.revision
	}
	return tc, err
}
func (b *trackingBuilder) Build(ctx context.Context, tc builder.Toolchain, p builder.Plan) (string, error) {
	b.builds++
	return b.Builder.Build(ctx, tc, p)
}
func TestReplacementBuilderIdentityInvalidatesCache(t *testing.T) {
	b := &trackingBuilder{Builder: builderplugin.NewBackend(builderplugin.Options{}), revision: "a"}
	p, _ := policy.NewSource(policy.Options{}, security.NewReviewer())
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: p, ABI: abi.NewGenerator(), Injector: &gas.Injector{}, Profiler: &gas.Profiler{}, Builder: b})
	if err != nil {
		t.Fatal(err)
	}
	source := "package main\n\nfunc Answer() int64 { return 1 }\n"
	first, err := c.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	b.revision = "b"
	second, err := c.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	third, err := c.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if first.Manifest.Build.Toolchain.BinarySHA256 != second.Manifest.Build.Toolchain.BinarySHA256 {
		t.Fatal("test changed toolchain binary instead of builder recipe")
	}
	if first.Manifest.Build.Toolchain.BuilderID == second.Manifest.Build.Toolchain.BuilderID {
		t.Fatal("builder recipe missing from manifest")
	}
	if first.ManifestSHA256 == second.ManifestSHA256 || first.ExecutablePath == second.ExecutablePath {
		t.Fatal("changed toolchain identity reused cache")
	}
	if second.ManifestSHA256 != third.ManifestSHA256 || b.probes != 3 || b.builds != 2 {
		t.Fatal("cache/probe boundary", b.probes, b.builds)
	}
}

type targetBuilder struct {
	builder.Builder
	seen     builder.Target
	mismatch bool
	builds   int
}

func (b *targetBuilder) Probe(ctx context.Context, target builder.Target) (builder.Toolchain, error) {
	b.seen = target
	tc, err := b.Builder.Probe(ctx, target)
	if b.mismatch {
		tc.GOOS = "wrong-target"
	}
	return tc, err
}
func (b *targetBuilder) Build(ctx context.Context, tc builder.Toolchain, p builder.Plan) (string, error) {
	b.builds++
	return b.Builder.Build(ctx, tc, p)
}
func TestCompilerPinsTargetIndependentlyOfBuilder(t *testing.T) {
	b := &targetBuilder{Builder: builderplugin.NewBackend(builderplugin.Options{})}
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: testPolicy{}, ABI: testABI{}, Injector: testInjector{}, Profiler: testProfiler{}, Builder: b})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n"); err != nil {
		t.Fatal(err)
	}
	if b.seen.OS != runtime.GOOS || b.seen.Arch != runtime.GOARCH {
		t.Fatal("compiler delegated target choice to builder", b.seen)
	}
}
func TestCompilerRejectsProbeTargetMismatch(t *testing.T) {
	b := &targetBuilder{Builder: builderplugin.NewBackend(builderplugin.Options{}), mismatch: true}
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: testPolicy{}, ABI: testABI{}, Injector: testInjector{}, Profiler: testProfiler{}, Builder: b})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n")
	if err == nil || !strings.Contains(err.Error(), "target") || b.builds != 0 {
		t.Fatal("mismatched target reached build", err, b.builds)
	}
}

type cgoBuilder struct{ builds int }

func (*cgoBuilder) Probe(_ context.Context, target builder.Target) (builder.Toolchain, error) {
	return builder.Toolchain{GOOS: target.OS, GOARCH: target.Arch, Recipe: "custom-cgo", CGOEnabled: true}, nil
}
func (b *cgoBuilder) Build(context.Context, builder.Toolchain, builder.Plan) (string, error) {
	b.builds++
	return "", errBuilder
}
func TestCompilerRejectsCGOBuilderBeforeBuild(t *testing.T) {
	b := &cgoBuilder{}
	c, err := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: testPolicy{}, ABI: testABI{}, Injector: testInjector{}, Profiler: testProfiler{}, Builder: b})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Compile(context.Background(), "package main")
	if err == nil || !strings.Contains(err.Error(), "CGO") || b.builds != 0 {
		t.Fatalf("CGO builder reached build: %v builds=%d", err, b.builds)
	}
}

type wrongIntegerBuilder struct {
	builder.Builder
	builds int
}

func (b *wrongIntegerBuilder) Probe(ctx context.Context, t builder.Target) (builder.Toolchain, error) {
	tc, e := b.Builder.Probe(ctx, t)
	tc.IntegerBits = 32
	return tc, e
}
func (b *wrongIntegerBuilder) Build(context.Context, builder.Toolchain, builder.Plan) (string, error) {
	b.builds++
	return "", errBuilder
}
func TestCompilerRejectsIntegerModelMismatch(t *testing.T) {
	b := &wrongIntegerBuilder{Builder: builderplugin.NewBackend(builderplugin.Options{})}
	p, e := policy.NewSource(policy.Options{Deterministic: true}, security.NewReviewer())
	if e != nil {
		t.Fatal(e)
	}
	c, e := newTestCompiler(t, Options{OutputDir: t.TempDir()}, testDependencies{Policy: p, ABI: abi.NewGenerator(), Injector: &gas.Injector{}, Profiler: &gas.Profiler{}, Builder: b})
	if e != nil {
		t.Fatal(e)
	}
	_, e = c.Compile(context.Background(), "package contract\nfunc Value() int64 {var n int=2147483647;n++;return int64(n)}")
	if e == nil || !strings.Contains(e.Error(), "integer model mismatch") || b.builds != 0 {
		t.Fatalf("wrong model reached build: %v builds=%d", e, b.builds)
	}
}
