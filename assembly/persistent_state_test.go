package assembly_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
)

func TestPersistentStateRealTransactionsBatchAndReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := parallelConfig(t, 3)
	cfg.Plugins["state"] = map[string]any{"use": "state/bbolt", "config": map[string]any{"path": filepath.Join(dir, "state.db")}}
	rt, err := openGraph[capbatch.BatchExecutor](ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { rt.Stop(ctx) }()
	c, err := rt.VM.Compile(ctx, batchContract)
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.VM.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "persist", Sender: "test"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := rt.VM.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "persist", Sender: "test", Nonce: 1}})
	if err != nil {
		t.Fatal(err)
	}
	batch := rt.Batch
	items, err := batch.ExecuteBatch(ctx, []capexecution.ExecutionRequest{{Address: a, Function: "Inc"}, {Address: a, Function: "Inc"}, {Address: a, Function: "Child", Args: []any{b}}, {Address: a, Function: "ChildFail", Args: []any{b}}, {Address: a, Function: "OOG", CallContext: &caphost.CallContext{GasLimit: caphost.Uint64Ptr(40)}}, {Address: a, Function: "Fail"}})
	if err != nil || len(items) != 6 {
		t.Fatal(items, err)
	}
	for i := 0; i < 3; i++ {
		if items[i].Err != nil {
			t.Fatal(items[i].Err)
		}
	}
	for i := 3; i < 6; i++ {
		if items[i].Err == nil || items[i].Result != nil && (items[i].Result.Data != nil || items[i].Result.Events != nil) {
			t.Fatal(items[i])
		}
	}
	if _, err := rt.VM.EstimateGas(ctx, a, "Inc", &capexecution.EstimateOptions{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	rt, err = openGraph[capbatch.BatchExecutor](ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]string{a: encoded(t, "2"), b: encoded(t, "1")} {
		r, e := rt.VM.Execute(ctx, capexecution.ExecutionRequest{Address: addr, Function: "Read"})
		if e != nil || string(r.Data) != want {
			t.Fatal(r, e)
		}
	}
}
func TestPersistentStateStartupFailureDoesNotLeakLock(t *testing.T) {
	ctx := context.Background()
	cfg := parallelConfig(t, 2)
	path := filepath.Join(t.TempDir(), "state.db")
	cfg.Plugins["state"] = map[string]any{"use": "state/bbolt", "config": map[string]any{"path": path}}
	first, err := openGraph[capbatch.BatchExecutor](ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Stop(ctx)
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := openGraph[capbatch.BatchExecutor](cancelCtx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	cfg.Plugins["state"].(map[string]any)["config"].(map[string]any)["lockTimeout"] = "100ms"
	if second, err := openGraph[capbatch.BatchExecutor](ctx, cfg); err == nil {
		second.Stop(ctx)
		t.Fatal("second store opened same file")
	}
	if err := first.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := openGraph[capbatch.BatchExecutor](ctx, cfg)
	if err != nil {
		t.Fatal("lock leaked", err)
	}
	again.Stop(ctx)
}

func TestPersistentPresetLifecycle(t *testing.T) {
	raw, e := os.ReadFile("../presets/persistent.yaml")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	text := strings.ReplaceAll(string(raw), "./contracts", filepath.Join(dir, "contracts"))
	text = strings.ReplaceAll(text, "./state.db", filepath.Join(dir, "state.db"))
	rt, e := loadGraph[capbatch.BatchExecutor](context.Background(), strings.NewReader(text))
	if e != nil {
		t.Fatal(e)
	}
	if rt.Batch == nil {
		t.Fatal("batch capability missing")
	}
	if e = rt.Stop(context.Background()); e != nil {
		t.Fatal(e)
	}
	rt, e = loadGraph[capbatch.BatchExecutor](context.Background(), strings.NewReader(text))
	if e != nil {
		t.Fatal("database lock leaked", e)
	}
	rt.Stop(context.Background())
}
