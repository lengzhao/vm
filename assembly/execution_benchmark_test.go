package assembly_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lengzhao/vm"

	"github.com/lengzhao/vm/assembly"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
)

// BenchmarkExecutionWorkingSet uses distinct compiled artifacts, not several
// deployment addresses for one binary. Each operation executes one fresh guest.
func BenchmarkExecutionWorkingSet(b *testing.B) {
	for _, backend := range []string{"process", "wazero"} {
		for _, payload := range []int{0, 256 << 10, 768 << 10} {
			b.Run(fmt.Sprintf("%s/payload=%d", backend, payload), func(b *testing.B) {
				ctx := context.Background()
				cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: b.TempDir(), EnableSecurityChecks: true, RequireDeterminism: true, EnableGasMetering: true, MaxGasLimit: 1000000})
				if backend == "wazero" {
					cfg.Plugins["compiler"].(map[string]any)["use"] = "compiler/wasip1"
					cfg.Plugins["runner"] = map[string]any{"use": "runner/wazero", "config": map[string]any{"engine": "compiler", "memoryMB": 256}}
					cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["targetOS"] = "wasip1"
					cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["targetArch"] = "wasm"
				}
				rt, err := vm.Open(ctx, cfg)
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() {
					if err := rt.Stop(ctx); err != nil {
						b.Error(err)
					}
				})
				var requests []capexecution.ExecutionRequest
				var artifactBytes int64
				for i := range 4 {
					// The exported Payload keeps the literal in the binary even though
					// the measured calls return only a small scalar.
					source := fmt.Sprintf("package main\nfunc Value() int { return %d }\nfunc Payload() string { return %q }\n", i+10, strings.Repeat("x", payload))
					c, err := rt.App().Compile(ctx, source)
					if err != nil {
						b.Fatal(err)
					}
					info, err := os.Stat(c.ExecutablePath)
					if err != nil {
						b.Fatal(err)
					}
					artifactBytes += info.Size()
					address, err := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "bench", Sender: "test", Nonce: uint64(i)}})
					if err != nil {
						b.Fatal(err)
					}
					requests = append(requests, capexecution.ExecutionRequest{Address: address, Function: "Value"})
				}
				for _, count := range []int{1, 2, 4} {
					b.Run(fmt.Sprintf("contracts=%d", count), func(b *testing.B) {
						call := func(i int) {
							result, err := rt.App().Execute(ctx, requests[i])
							if err != nil {
								b.Fatal(err)
							}
							if result == nil || string(result.Data) != fmt.Sprint(i+10) {
								b.Fatalf("wrong result for contract %d: %+v", i, result)
							}
						}
						for i := range count {
							call(i)
						}
						b.ReportAllocs()
						b.ResetTimer()
						for i := 0; i < b.N; i++ {
							call(i % count)
						}
						b.StopTimer()
						b.ReportMetric(float64(artifactBytes)/4, "artifact-bytes")
					})
				}
			})
		}
	}
}
