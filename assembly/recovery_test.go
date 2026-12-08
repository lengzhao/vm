package assembly_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/assembly"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/plugins/runner/process"
)

type recoveryFaultRunner struct {
	caprunner.Runner
	fail atomic.Bool
}

func (r *recoveryFaultRunner) Run(ctx context.Context, c *capartifact.Artifact, req caprunner.CallRequest) (*caprunner.CallResult, error) {
	if req.Function == "Read" && r.fail.CompareAndSwap(true, false) {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeProcessFailure, Message: "transient runner failure"}
	}
	return r.Runner.Run(ctx, c, req)
}
func init() {
	pluginkit.Register("test/recovery-runner", func(c struct {
		Fail bool `json:"fail"`
	}) (caprunner.Runner, error) {
		r := &recoveryFaultRunner{Runner: process.New(30 * time.Second)}
		r.fail.Store(c.Fail)
		return r, nil
	})
}

type receiptOnlyState struct{ capbatch.RecoverableBatchStore }

func init() {
	pluginkit.Register("test/receipt-only-state", func(_ struct{}, d struct {
		Store capbatch.RecoverableBatchStore `json:"store"`
	}) (capbatch.RecoverableBatchStore, error) {
		return &receiptOnlyState{RecoverableBatchStore: d.Store}, nil
	})
}
func recoveryConfig(t *testing.T) assembly.Config {
	cfg := parallelConfig(t, 2)
	cfg.Plugins["state"] = map[string]any{"use": "state/bbolt", "config": map[string]any{"path": filepath.Join(t.TempDir(), "state.db")}}
	cfg.Plugins["lease"] = map[string]any{"use": "test/receipt-only-state", "deps": map[string]any{"store": "state"}}
	cfg.Plugins["batch"] = map[string]any{"use": "batch/recoverable", "config": map[string]any{"workers": 2, "executionID": "strict-process-gas1m-v1"}, "deps": map[string]any{"state": "lease", "executor": "vm", "contracts": "vm"}}
	cfg.Plugins["app"] = map[string]any{"use": "app/recoverable", "deps": map[string]any{"app": "vm", "batch": "batch"}}
	return cfg
}
func TestRecoverableRealBatchResumesAndReplays(t *testing.T) {
	ctx := context.Background()
	cfg := recoveryConfig(t)
	cfg.Plugins["runner"] = map[string]any{"use": "test/recovery-runner", "config": map[string]any{"fail": true}}
	rt, e := assembly.Build(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { rt.Stop(ctx) }()
	c, e := rt.App().Compile(ctx, batchContract)
	if e != nil {
		t.Fatal(e)
	}
	deploy := func(n uint64) string {
		a, e := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "recover", Sender: "test", Nonce: n}})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a, b := deploy(0), deploy(1)
	request := capbatch.RecoverableBatchRequest{ID: "block-1", Calls: []capexecution.ExecutionRequest{{Address: a, Function: "Inc"}, {Address: a, Function: "Read"}, {Address: a, Function: "Inc"}, {Address: a, Function: "Fail"}, {Address: a, Function: "OOG", CallContext: &caphost.CallContext{GasLimit: caphost.Uint64Ptr(40)}}, {Address: a, Function: "Child", Args: []any{b}}, {Address: a, Function: "ChildFail", Args: []any{b}}, {Address: b, Function: "Read"}}}
	batch := rt.App().(capbatch.RecoverableBatchExecutor)
	prefix, e := batch.ExecuteRecoverableBatch(ctx, request)
	var ee *capprotocol.ExecutionError
	if !errors.As(e, &ee) || ee.Code != capprotocol.CodeProcessFailure || len(prefix) != 1 {
		t.Fatal(prefix, e)
	}
	limited, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, e := rt.App().Execute(limited, capexecution.ExecutionRequest{Address: a, Function: "Read"}); !errors.Is(e, capbatch.ErrBatchPending) {
		t.Fatal("ordinary Execute bypassed durable fence", e)
	}
	if e := rt.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	cfg.Plugins["runner"].(map[string]any)["config"].(map[string]any)["fail"] = false
	rt, e = assembly.Build(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	batch = rt.App().(capbatch.RecoverableBatchExecutor)
	got, e := batch.ExecuteRecoverableBatch(ctx, request)
	if e != nil || len(got) != len(request.Calls) {
		t.Fatal(got, e)
	}
	expected := normalize(t, got)
	again, e := batch.ExecuteRecoverableBatch(ctx, request)
	if e != nil || !reflect.DeepEqual(expected, normalize(t, again)) {
		t.Fatal("replay differs", again, e)
	}
	for addr, want := range map[string]string{a: encoded(t, "2"), b: encoded(t, "1")} {
		r, e := rt.App().Execute(ctx, capexecution.ExecutionRequest{Address: addr, Function: "Read"})
		if e != nil || string(r.Data) != want {
			t.Fatal(r, e)
		}
	}
	changed := request
	changed.Calls = append([]capexecution.ExecutionRequest(nil), request.Calls...)
	changed.Calls[0].Function = "Read"
	if _, e := batch.ExecuteRecoverableBatch(ctx, changed); !errors.Is(e, capbatch.ErrBatchIdentityConflict) {
		t.Fatal(e)
	}
}

func TestRecoverablePresetAndMinimalCapabilities(t *testing.T) {
	raw, e := os.ReadFile("../presets/recoverable.yaml")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	data := strings.ReplaceAll(string(raw), "./contracts", filepath.Join(dir, "contracts"))
	data = strings.ReplaceAll(data, "./state.db", filepath.Join(dir, "state.db"))
	rt, e := assembly.Load(context.Background(), strings.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	defer rt.Stop(context.Background())
	recovery, ok := rt.App().(capbatch.RecoverableBatchExecutor)
	if !ok {
		t.Fatal("missing recoverable capability")
	}
	items, e := recovery.ExecuteRecoverableBatch(context.Background(), capbatch.RecoverableBatchRequest{ID: "empty"})
	if e != nil || len(items) != 0 {
		t.Fatal(items, e)
	}
	// Recoverable factory rejects a backend lacking the session/receipt contract.
	cfg := recoveryConfig(t)
	cfg.Plugins["state"] = map[string]any{"use": "state/mvcc"}
	if _, e := assembly.Build(context.Background(), cfg); e == nil {
		t.Fatal("non-durable backend accepted")
	}
}
