package compiler

import (
	"context"
	"testing"

	builderplugin "github.com/lengzhao/vm/plugins/builder"

	"github.com/lengzhao/vm/plugins/gas"
	policy "github.com/lengzhao/vm/plugins/gopolicy"
)

func TestWASICompilerProducesDistinctTarget(t *testing.T) {
	sourcePolicy, _ := policy.NewSource(policy.Options{EnableSecurity: true, Deterministic: true})
	profiler, _ := gas.NewProfiler(gas.Config{})
	f := testFrontend(t, testDependencies{Policy: sourcePolicy, Profiler: profiler})
	deps := Deps{Frontend: f, Builder: builderplugin.NewBackend(builderplugin.Options{})}
	cfg := Config{OutputDir: t.TempDir(), RequireDeterminism: true}
	wasi, err := NewWASI(cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	source := "package main\nfunc Add(a,b int64)int64{return a+b}"
	c, err := wasi.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if c.Manifest.Build.Toolchain.GOOS != "wasip1" || c.Manifest.Build.Toolchain.GOARCH != "wasm" {
		t.Fatalf("wrong target: %+v", c.Manifest.Build.Toolchain)
	}
	native, err := New(cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	n, err := native.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if c.SourceHash == n.SourceHash || c.ExecutablePath == n.ExecutablePath {
		t.Fatal("WASI hit native cache")
	}
}
