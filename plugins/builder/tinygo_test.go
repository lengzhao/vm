package builder

import (
	"context"
	"errors"
	capbuilder "github.com/lengzhao/vm/cap/builder"
	"os"
	"strings"
	"testing"
)

func TestTinyGoRejectsNonWASITargetBeforeToolchainLookup(t *testing.T) {
	b, err := NewTinyGo(TinyGoConfig{Binary: "/missing/tinygo"})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []capbuilder.Target{{}, {OS: "linux", Arch: "amd64"}} {
		if _, err := b.Probe(context.Background(), target); err == nil {
			t.Fatal("accepted unsupported target")
		}
	}
}

func TestTinyGoPublishedToolchain(t *testing.T) {
	binary := os.Getenv("VM_TEST_TINYGO")
	if binary == "" {
		t.Skip("set VM_TEST_TINYGO, VM_TEST_TINYGO_GOROOT and VM_TEST_WASMOPT for real toolchain verification")
	}
	b, e := NewTinyGo(TinyGoConfig{Binary: binary, GoRoot: os.Getenv("VM_TEST_TINYGO_GOROOT"), WasmOpt: os.Getenv("VM_TEST_WASMOPT")})
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("TINYGOROOT", "/invalid/ambient/tinygo")
	t.Setenv("WASMOPT", "/invalid/ambient/wasm-opt")
	t.Setenv("GOFLAGS", "-invalid")
	tc, e := b.Probe(context.Background(), capbuilder.Target{OS: "wasip1", Arch: "wasm"})
	if e != nil {
		t.Fatal(e)
	}
	if len(tc.BinarySHA256) != 64 || !strings.Contains(tc.Version, "tinygo version") || tc.Recipe != "tinygo-wasi-v1" {
		t.Fatalf("incomplete build identity: %+v", tc)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = b.Probe(ctx, capbuilder.Target{OS: "wasip1", Arch: "wasm"}); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancellation lost: %v", e)
	}
}
