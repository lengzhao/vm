package wasm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/plugins/artifact"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
)

func TestWazeroRejectsUnsafeConfiguration(t *testing.T) {
	for _, c := range []Options{{MemoryMB: -1}, {MemoryMB: 4097}, {MaxModuleMB: -1}, {Timeout: -time.Second}} {
		if _, err := New(c); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}
func TestWazeroRejectsNativeArtifacts(t *testing.T) {
	r, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop(context.Background()) })
	c := artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion})
	if _, err := r.Run(context.Background(), c, caprunner.CallRequest{Function: "F"}); err == nil {
		t.Fatal("native artifact accepted")
	}
}
func TestWazeroTerminatesUnmeteredLoop(t *testing.T) {
	// Module with _start containing an unconditional loop (no source Gas hooks).
	data := []byte{0, 97, 115, 109, 1, 0, 0, 0, 1, 4, 1, 96, 0, 0, 3, 2, 1, 0, 7, 10, 1, 6, 95, 115, 116, 97, 114, 116, 0, 0, 10, 9, 1, 7, 0, 3, 64, 12, 0, 11, 11}
	path := filepath.Join(t.TempDir(), "loop.wasm")
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	c := artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion})
	b := c.Manifest.Build
	b.Toolchain.GOOS = "wasip1"
	b.Toolchain.GOARCH = "wasm"
	if err := artifact.Seal(context.Background(), c, b); err != nil {
		t.Fatal(err)
	}
	r, _ := New(Options{Timeout: 100 * time.Millisecond})
	t.Cleanup(func() { _ = r.Stop(context.Background()) })
	started := time.Now()
	_, err := r.Run(context.Background(), c, caprunner.CallRequest{Function: "F"})
	var e *capprotocol.ExecutionError
	if !errors.As(err, &e) || e.Code != capprotocol.CodeTimeout || time.Since(started) > 3*time.Second {
		t.Fatalf("unmetered loop: %v", err)
	}
}

func TestWazeroRejectsOversizedAndMalformedModules(t *testing.T) {
	for _, mode := range []string{"oversize", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			data := []byte("not wasm")
			if mode == "oversize" {
				data = make([]byte, 2<<20)
			}
			path := filepath.Join(t.TempDir(), "artifact")
			if err := os.WriteFile(path, data, 0755); err != nil {
				t.Fatal(err)
			}
			c := artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion})
			b := c.Manifest.Build
			b.Toolchain.GOOS = "wasip1"
			b.Toolchain.GOARCH = "wasm"
			if err := artifact.Seal(context.Background(), c, b); err != nil {
				t.Fatal(err)
			}
			r, _ := New(Options{MaxModuleMB: 1})
			t.Cleanup(func() { _ = r.Stop(context.Background()) })
			_, err := r.Run(context.Background(), c, caprunner.CallRequest{Function: "F"})
			var e *capprotocol.ExecutionError
			if !errors.As(err, &e) || e.Code != capprotocol.CodeProcessFailure {
				t.Fatalf("invalid module: %v", err)
			}
		})
	}
}
func TestWazeroPreCanceledDoesNotReadArtifact(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, _ := New(Options{})
	t.Cleanup(func() { _ = r.Stop(context.Background()) })
	_, err := r.Run(ctx, nil, caprunner.CallRequest{Function: "F"})
	var e *capprotocol.ExecutionError
	if !errors.As(err, &e) || e.Code != capprotocol.CodeCanceled {
		t.Fatalf("pre-canceled: %v", err)
	}
}

func TestWazeroArtifactValidationKeepsCancellationCode(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := readArtifact(ctx, nil, 1024)
	var e *capprotocol.ExecutionError
	if !errors.As(err, &e) || e.Code != capprotocol.CodeCanceled || !errors.Is(err, context.Canceled) {
		t.Fatalf("validation cancellation: %v", err)
	}
}

func TestWazeroRejectsUnprovidedHostImports(t *testing.T) {
	data := []byte{0, 97, 115, 109, 1, 0, 0, 0, 1, 4, 1, 96, 0, 0, 2, 12, 1, 3, 101, 110, 118, 4, 101, 118, 105, 108, 0, 0}
	path := filepath.Join(t.TempDir(), "import.wasm")
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	c := artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion})
	b := c.Manifest.Build
	b.Toolchain.GOOS = "wasip1"
	b.Toolchain.GOARCH = "wasm"
	if err := artifact.Seal(context.Background(), c, b); err != nil {
		t.Fatal(err)
	}
	r, _ := New(Options{})
	t.Cleanup(func() { _ = r.Stop(context.Background()) })
	_, err := r.Run(context.Background(), c, caprunner.CallRequest{Function: "F"})
	if err == nil || !strings.Contains(err.Error(), "env") {
		t.Fatalf("unknown host import: %v", err)
	}
}

func TestWazeroWarmCacheStillRejectsChangedFiles(t *testing.T) {
	// A valid module with an empty _start warms compiled code, then fails the
	// contract response protocol. A later call must still check the actual file.
	data := []byte{0, 97, 115, 109, 1, 0, 0, 0, 1, 4, 1, 96, 0, 0, 3, 2, 1, 0, 7, 10, 1, 6, 95, 115, 116, 97, 114, 116, 0, 0, 10, 4, 1, 2, 0, 11}
	path := filepath.Join(t.TempDir(), "empty.wasm")
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	a := artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion})
	build := a.Manifest.Build
	build.Toolchain.GOOS, build.Toolchain.GOARCH = "wasip1", "wasm"
	if err := artifact.Seal(context.Background(), a, build); err != nil {
		t.Fatal(err)
	}
	r, _ := New(Options{})
	t.Cleanup(func() { _ = r.Stop(context.Background()) })
	_, _ = r.Run(context.Background(), a, caprunner.CallRequest{Function: "F"})
	if len(r.code.entries) != 1 {
		t.Fatal("module did not warm compilation cache")
	}
	for _, change := range []string{"binary", "permissions"} {
		if change == "binary" {
			if err := os.WriteFile(path, []byte("changed"), 0755); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := os.WriteFile(path, data, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0644); err != nil {
				t.Fatal(err)
			}
		}
		_, err := r.Run(context.Background(), a, caprunner.CallRequest{Function: "F"})
		var ee *capprotocol.ExecutionError
		if !errors.As(err, &ee) || ee.Code != capartifact.CodeArtifactIntegrity {
			t.Fatalf("warm cache accepted %s change: %v", change, err)
		}
	}
}
