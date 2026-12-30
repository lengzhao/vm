package assembly_test

import (
	"context"
	"github.com/lengzhao/vm/cap/policy"
	"os"
	"strings"
	"testing"

	"github.com/lengzhao/vm"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
)

func TestTinyGoIntegerModel(t *testing.T) {
	if os.Getenv("VM_TEST_TINYGO") == "" {
		t.Skip("real TinyGo toolchain not configured")
	}
	ctx := context.Background()
	const source = `package contract
func Value() int64 { var n int = 2147483647; n++; return int64(n) }`
	cfg := wasiConfig(t)
	cfg.Plugins["policy"].(map[string]any)["config"] = map[string]any{"deterministic": true, "intBits": 64}
	cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["acceptedPolicies"] = []string{policy.SourceID(true, 64)}
	rt, e := vm.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer rt.Stop(ctx)
	if _, e = rt.App().Compile(ctx, source); e == nil || !strings.Contains(e.Error(), "integer model mismatch") {
		t.Fatalf("64-bit policy accepted wasm32: %v", e)
	}
	cfg.Plugins["policy"].(map[string]any)["config"] = map[string]any{"deterministic": true, "intBits": 32}
	cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["acceptedPolicies"] = []string{policy.SourceID(true, 32)}
	rt32, e := vm.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer rt32.Stop(ctx)
	art, e := rt32.App().Compile(ctx, source)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasSuffix(art.SourcePolicy, "-int32") || art.Manifest.Build.Toolchain.IntegerBits != 32 {
		t.Fatalf("integer model missing: %+v", art)
	}
	addr, e := rt32.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: art, Input: capdeployment.DeploymentInput{ChainID: "tinygo", Sender: "test"}})
	if e != nil {
		t.Fatal(e)
	}
	result, e := rt32.App().Execute(ctx, capexecution.ExecutionRequest{Address: addr, Function: "Value"})
	if e != nil || result == nil || string(result.Data) != encoded(t, int64(-2147483648)) {
		t.Fatalf("wasm32 semantics: %v %v", result, e)
	}
	if _, e = rt.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: art, Input: capdeployment.DeploymentInput{ChainID: "tinygo", Sender: "test"}}); e == nil {
		t.Fatal("64-bit validator accepted 32-bit policy")
	}
}
