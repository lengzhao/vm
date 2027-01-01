package assembly_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lengzhao/vm"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/assembly"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

const ownedContract = `package main

import (
	"errors"
	"github.com/lengzhao/vm/contractapi"
)

func Exists(id string) (bool, error) {
	o := contractapi.OpenObject(id)
	if o.ID() != id { return false, errors.New("wrong ID") }
	return o.Exists()
}
//vm:view
func Funds(id string)(string,error){return contractapi.OpenObject(id).Balance()}
func Buy(id string)error{return contractapi.OpenObject(id).Deposit("10")}
func Create(id string) error     { _, e := contractapi.CreateObject(id); return e }
func Put(id, value string) error { return contractapi.OpenObject(id).Set("k", []byte(value)) }
func Read(id string) (string, error) {
	v, _, e := contractapi.OpenObject(id).Get("k")
	return string(v), e
}
func Transfer(id, to string) error { return contractapi.OpenObject(id).Transfer(to) }
func Destroy(id string) error      { return contractapi.OpenObject(id).Destroy() }
func Fail(id string) error {
	if e := contractapi.OpenObject(id).Set("k", []byte("bad")); e != nil {
		return e
	}
	return errors.New("rollback")
}
func Ignore(id string) string { contractapi.OpenObject(id).Set("k", []byte("bad")); return "ignored" }
func ChildFail(target, id string) error {
	_, e := contractapi.Call(target, "Put", id, "bad-child")
	if e != nil {
		return e
	}
	return errors.New("parent rollback")
}
func OOG(id string) int64 {
	contractapi.OpenObject(id).Set("k", []byte("oog"))
	for i := 0; i < 100; i++ {
	}
	return 1
}
func Child(target, id string) error { _, e := contractapi.Call(target, "Put", id, "child"); return e }
`

func objectsConfig(t *testing.T) assembly.Config {
	cfg := recoveryConfig(t)
	cfg.Plugins["auth"] = map[string]any{"use": "objects/owner"}
	cfg.Plugins["objects"] = map[string]any{"use": "objects/transactional", "deps": map[string]any{"authorizer": "auth"}}
	cfg.Plugins["kernel"].(map[string]any)["deps"].(map[string]any)["objects"] = "objects"
	cfg.Plugins["batch"].(map[string]any)["config"].(map[string]any)["executionID"] = "owned-v1"
	return cfg
}
func TestOwnedObjectsRealExecutionRecoveryAndAuthorization(t *testing.T) {
	ctx := context.Background()
	cfg := objectsConfig(t)
	cfg.Plugins["runner"] = map[string]any{"use": "test/recovery-runner", "config": map[string]any{"fail": false}}
	rt, e := openGraph[capbatch.RecoverableBatchExecutor](ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { rt.Stop(ctx) }()
	c, e := rt.VM.Compile(ctx, ownedContract)
	if e != nil {
		t.Fatal(e)
	}
	deploy := func(n uint64) string {
		a, e := rt.VM.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "owned", Sender: "test", Nonce: n}})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a, b := deploy(0), deploy(1)
	req := func(addr, sender, fn string, args ...any) capexecution.ExecutionRequest {
		s := caphost.Address(sender)
		return capexecution.ExecutionRequest{Address: addr, Function: fn, Args: args, CallContext: &caphost.CallContext{Sender: &s}}
	}
	run := func(r capexecution.ExecutionRequest, fail bool) *capexecution.ExecuteResult {
		t.Helper()
		v, e := rt.VM.Execute(ctx, r)
		if (e != nil) != fail {
			t.Fatalf("%s: %v", r.Function, e)
		}
		return v
	}
	check := func(id string, want bool) {
		t.Helper()
		if v := run(req(a, "bob", "Exists", id), false); string(v.Data) != encoded(t, want) {
			t.Fatalf("Exists(%q) want %v got %v", id, want, v.Data)
		}
	}
	check("", true)
	check("temp", false)
	run(req(a, "alice", "Create", "temp"), false)
	check("temp", true)
	// A storage-only object provider cannot authorize funds operations.
	run(req(a, "alice", "Funds", "temp"), true)
	run(req(a, "alice", "Buy", "temp"), true)
	check("temp", true)
	run(req(a, "alice", "Destroy", "temp"), false)
	check("temp", false)
	run(req(a, "alice", "Create", "temp"), true)
	run(req(a, "alice", "Create", "x"), false)
	put := req(a, "alice", "Put", "x", "good")
	estimate, err := rt.VM.EstimateGas(ctx, a, "Put", &capexecution.EstimateOptions{DryRun: true, Args: put.Args, CallCtx: put.CallContext})
	if err != nil {
		t.Fatal(err)
	}
	inserted := run(put, false)
	replaced := run(put, false)
	if inserted.GasConsumed != estimate.Estimated || inserted.GasConsumed != replaced.GasConsumed+capprotocol.GasFieldInsert {
		t.Fatalf("dry run %d, insert %d, equal length update %d", estimate.Estimated, inserted.GasConsumed, replaced.GasConsumed)
	}
	run(req(a, "bob", "Ignore", "x"), true)
	run(req(a, "alice", "Fail", "x"), true)
	if v := run(req(a, "bob", "Read", "x"), false); string(v.Data) !=
		encoded(t, "good") {
		t.Fatal(string(v.Data))
	}
	run(req(b, "alice", "Read", "x"), true)
	run(req(b, "alice", "Create", "x"), false)
	run(req(a, "alice", "Child", b, "x"), true) // child Sender is a, not alice
	run(req(b, "alice", "Transfer", "x", a), false)
	run(req(a, "alice", "Child", b, "x"), false)
	run(req(a, "alice", "ChildFail", b, "x"), true)
	if v := run(req(b, "alice", "Read", "x"), false); string(v.Data) !=
		encoded(t, "child") {
		t.Fatal("child rollback", string(v.Data))
	}
	low := req(a, "alice", "OOG", "x")
	low.CallContext.GasLimit = caphost.Uint64Ptr(40)
	run(low, true)
	batchReq := capbatch.RecoverableBatchRequest{ID: "owned-batch", Calls: []capexecution.ExecutionRequest{req(a, "alice", "Transfer", "x", "bob"), req(a, "alice", "Put", "x", "denied"), req(a, "bob", "Put", "x", "final"), req(a, "alice", "Read", "x")}}
	// Inject an infrastructure interruption after the ownership changes commit.
	for _, inst := range rt.Result.Instances {
		if inst.ID == "runner" {
			inst.Value.(*recoveryFaultRunner).fail.Store(true)
		}
	}
	batch := rt.Batch
	items, e := batch.ExecuteRecoverableBatch(ctx, batchReq)
	if e == nil || len(items) != 3 {
		t.Fatal(items, e)
	}
	if items[1].Err == nil {
		t.Fatal("old owner wrote")
	}
	if e = rt.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	rt, e = openGraph[capbatch.RecoverableBatchExecutor](ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	again, e := rt.Batch.ExecuteRecoverableBatch(ctx, batchReq)
	if e != nil || len(again) != 4 || !reflect.DeepEqual(normalize(t, items), normalize(t, again[:3])) {
		t.Fatal("replay differs", again, e)
	}
	if v := run(req(a, "alice", "Read", "x"), false); string(v.Data) !=
		encoded(t, "final") {
		t.Fatal(string(v.Data))
	}
	replay, e := rt.Batch.ExecuteRecoverableBatch(ctx, batchReq)
	if e != nil || !reflect.DeepEqual(normalize(t, again), normalize(t, replay)) {
		t.Fatal("completed replay", e)
	}
	// EstimateGas DryRun uses the same scoped service, with caller-supplied context.
	_, e = rt.VM.EstimateGas(ctx, a, "Put", &capexecution.EstimateOptions{DryRun: true, Args: []any{"x", "dry"}, CallCtx: req(a, "bob", "Put").CallContext})
	if e != nil {
		t.Fatal(e)
	}
	if v := run(req(a, "bob", "Read", "x"), false); string(v.Data) !=
		encoded(t, "final") {
		t.Fatal("DryRun committed", string(v.Data))
	}
	run(req(a, "bob", "Destroy", "x"), false)
	run(req(a, "bob", "Create", "x"), true)
}

// The object factory consumes only the core capability; an extension may wrap it
// without exposing implementation details or lifecycle methods.
type minimalObjectService struct{ capobjects.ObjectService }

func init() {
	pluginkit.Register("test/minimal-objects", func(_ struct{}, d struct {
		Service capobjects.ObjectService `json:"service"`
	}) (capobjects.ObjectService, error) {
		return minimalObjectService{d.Service}, nil
	})
}
func TestOwnedPresetMinimalCapabilitiesAndDisabledDefault(t *testing.T) {
	ctx := context.Background()
	cfg := objectsConfig(t)
	cfg.Plugins["minimal"] = map[string]any{"use": "test/minimal-objects", "deps": map[string]any{"service": "objects"}}
	cfg.Plugins["kernel"].(map[string]any)["deps"].(map[string]any)["objects"] = "minimal"
	rt, e := openGraph[capbatch.RecoverableBatchExecutor](ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	rt.Stop(ctx)
	raw, e := os.ReadFile("../presets/objects.yaml")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	config := strings.ReplaceAll(string(raw), "./contracts", filepath.Join(dir, "contracts"))
	config = strings.ReplaceAll(config, "./state.db", filepath.Join(dir, "state.db"))
	rt, e = loadGraph[capbatch.RecoverableBatchExecutor](ctx, strings.NewReader(config))
	if e != nil {
		t.Fatal(e)
	}
	rt.Stop(ctx)
	cfg = parallelConfig(t, 1)
	cfg.Root = "vm"
	cfg.Roots = nil
	single, e := vm.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer single.Stop(ctx)
	c, e := single.App().Compile(ctx, ownedContract)
	if e != nil {
		t.Fatal(e)
	}
	a, e := single.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "disabled", Sender: "test"}})
	if e != nil {
		t.Fatal(e)
	}
	sender := caphost.Address("alice")
	_, e = single.App().Execute(ctx, capexecution.ExecutionRequest{Address: a, Function: "Create", Args: []any{"x"}, CallContext: &caphost.CallContext{Sender: &sender}})
	var ee *capprotocol.ExecutionError
	if !errors.As(e, &ee) || ee.Code != caphost.CodeStateFailure {
		t.Fatal("disabled service accepted", e)
	}
}
