package compiler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	cc "github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/plugins/abi"
	"github.com/lengzhao/vm/plugins/artifact"
	builderplugin "github.com/lengzhao/vm/plugins/builder"
	"github.com/lengzhao/vm/plugins/gas"
	"github.com/lengzhao/vm/plugins/policy"
	"github.com/lengzhao/vm/plugins/security"
)

func TestV04ColdWASI(t *testing.T) {
	for _, name := range []string{"add", "counter", "complex"} {
		t.Run(name, func(t *testing.T) {
			var first, binary []byte
			for i := 0; i < 3; i++ {
				t.Setenv("GOCACHE", filepath.Join(t.TempDir(), "cold"))
				opts := builderplugin.Options{}
				if i == 2 {
					goPath, err := exec.LookPath("go")
					if err != nil {
						t.Fatal(err)
					}
					t.Setenv("V04_GO", goPath)
					opts.GoBinary = filepath.Join(t.TempDir(), "go")
					if err := os.WriteFile(opts.GoBinary, []byte("#!/bin/sh\nexec \"$V04_GO\" \"$@\"\n"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				wasi := v04Compiler(t, opts)
				source := "package main\n//vm:view\nfunc Add(a,b int64)int64{return a+b}"
				if name != "add" {
					source = vector(t, name)
				}
				c, err := wasi.Compile(context.Background(), source)
				if err != nil {
					t.Fatal(err)
				}
				b, err := artifact.ReadValidated(context.Background(), c, 64<<20)
				if err != nil {
					t.Fatal(err)
				}
				m, err := json.Marshal(c.Manifest)
				if err != nil {
					t.Fatal(err)
				}
				if c.Manifest.CompilerProfileID == "" || c.Manifest.RuntimeProfileID == "" {
					t.Fatal("missing profiles")
				}
				t.Logf("VECTOR %s %d %s %s %s %s %s %s", name, i, c.ManifestSHA256, c.Manifest.ABISHA256, c.Manifest.GasProfileSHA256, c.Manifest.BinarySHA256, c.Manifest.CompilerProfileID, c.Manifest.RuntimeProfileID)
				if !bytes.HasPrefix(b, []byte("\x00asm")) || c.GasProfile == nil || c.ABI == nil {
					t.Fatal("missing output")
				}
				if i > 0 && (!bytes.Equal(first, m) || !bytes.Equal(binary, b)) {
					t.Fatal("cold builds differ")
				}
				first, binary = m, b
			}
		})
	}
}
func vector(t *testing.T, name string) string {
	b, err := os.ReadFile("../../abi/testdata/v05/" + name + ".contract")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func v04Compiler(t *testing.T, opts builderplugin.Options) cc.ContractCompiler {
	reviewer, _ := security.New(security.Config{})
	sourcePolicy, _ := policy.New(policy.Config{EnableSecurity: true, Deterministic: true}, policy.Deps{Reviewer: reviewer})
	generator, _ := abi.New(abi.Config{})
	injector, _ := gas.NewInjector(gas.Config{})
	profiler, _ := gas.NewProfiler(gas.Config{})
	f := testFrontend(t, testDependencies{Policy: sourcePolicy, ABI: generator, Injector: injector, Profiler: profiler})
	deps := Deps{Frontend: f, Builder: builderplugin.NewBackend(opts)}
	cfg := Config{BuildTimeout: "3m", OutputDir: t.TempDir(), RequireDeterminism: true}
	wasi, err := NewWASI(cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	return wasi
}
func TestV04Failures(t *testing.T) {
	c := v04Compiler(t, builderplugin.Options{GoBinary: filepath.Join(t.TempDir(), "missing")})
	for source, want := range map[string]cc.Code{
		"package main\nfunc (":                        cc.SourceSyntax,
		"package main\nfunc Bad()int64{return false}": cc.SourceType,
		"package main\nvar state int64":               cc.SourcePolicy,
		vector(t, "rejected"):                         cc.SourcePolicy,
		"package main\nfunc Good()int64{return 1}":    cc.LocalFailure,
	} {
		_, err := c.Compile(context.Background(), source)
		if got := cc.Classify(err); got != want {
			t.Errorf("got %s want %s: %v", got, want, err)
		}
	}
	for _, err := range []error{context.DeadlineExceeded, context.Canceled, errors.New("SOURCE_TYPE"), os.ErrPermission} {
		if cc.Classify(err) != cc.LocalFailure {
			t.Fatal(err)
		}
	}
}
