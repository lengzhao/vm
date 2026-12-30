package batch

import (
	binary "github.com/lengzhao/binary"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"

	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/lengzhao/vm/artifact/artifacttest"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capbatch "github.com/lengzhao/vm/cap/batch"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/deployment"
	"github.com/lengzhao/vm/plugins/state"
)

type resolverFunc func(context.Context, string) (*capcontract.Contract, error)

func (f resolverFunc) Resolve(ctx context.Context, a string) (*capcontract.Contract, error) {
	return f(ctx, a)
}
func TestRecoverableFreezesInputsAndRestoresResults(t *testing.T) {
	ctx := context.Background()
	s, e := state.NewBoltStore(state.BoltOptions{Path: filepath.Join(t.TempDir(), "state.db")})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Prepare(ctx); e != nil {
		t.Fatal(e)
	}
	defer s.Close(ctx)
	var calls atomic.Int32
	exec := executorFunc(func(ctx context.Context, r capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		calls.Add(1)
		if _, ok := tx.(interface{ Commit(context.Context) error }); ok {
			return nil, errors.New("recoverable executor received commit authority")
		}
		if _, ok := tx.(interface{ Rollback() error }); ok {
			return nil, errors.New("recoverable executor received rollback authority")
		}
		tx.Set(ctx, capstate.StateKey{Key: r.Function}, []byte("yes"))
		if r.Function == "fail" {
			return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeContractError, Message: "business"}
		}
		return &capexecution.ExecuteResult{Data: []byte{255, 255, 255, 255, 255, 255, 255, 255}, Type: binary.Schema{Kind: "uint64"}, GasConsumed: 12, Events: []caphost.Event{{Name: "n", Fields: map[string]any{"v": uint64(18446744073709551615)}}}}, nil
	})
	// This test reader pins a trusted, immutable deployment identity.
	code := artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, Guarantees: capartifact.PolicyGuarantees{Deterministic: true}})
	c := &capcontract.Contract{Artifact: code}
	input := capdeployment.DeploymentInput{ChainID: "test", Sender: "test"}
	c.Address, _ = deployment.DeriveAddress(input, c.ManifestSHA256)
	c.Deployment = &capdeployment.DeploymentRecord{Version: capdeployment.DeploymentVersion, Input: input, ArtifactSHA256: c.ManifestSHA256}
	reader := resolverFunc(func(context.Context, string) (*capcontract.Contract, error) { return c, nil })
	b, e := NewRecoverable(RecoverableConfig{Workers: 2, ExecutionID: "test-v1"}, RecoverableDeps{State: s, Executor: exec, Contracts: reader})
	if e != nil {
		t.Fatal(e)
	}
	request := capbatch.RecoverableBatchRequest{ID: "batch", Calls: []capexecution.ExecutionRequest{{Address: c.Address, Function: "ok"}, {Address: c.Address, Function: "fail"}}}
	got, e := b.ExecuteRecoverableBatch(ctx, request)
	if e != nil || len(got) != 2 || got[1].Err == nil {
		t.Fatal(got, e)
	}
	if got[0].Result.Events[0].Fields["v"] != json.Number("18446744073709551615") {
		t.Fatal("fresh result must match receipt numeric representation", got[0].Result)
	}
	count := calls.Load()
	got, e = b.ExecuteRecoverableBatch(ctx, request)
	if e != nil || len(got) != 2 || calls.Load() != count {
		t.Fatal("duplicate execution", got, e, calls.Load())
	}
	if got[0].Result.Events[0].Fields["v"] != json.Number("18446744073709551615") {
		t.Fatal(got[0].Result)
	}
	changed := request
	changed.Calls = append([]capexecution.ExecutionRequest{}, request.Calls...)
	changed.Calls[0].Function = "different"
	if _, e := b.ExecuteRecoverableBatch(ctx, changed); !errors.Is(e, capbatch.ErrBatchIdentityConflict) {
		t.Fatal(e)
	}
}

func TestRecoverableRejectsHostAndCustomArgumentsBeforeExecution(t *testing.T) {
	s, _ := state.NewBoltStore(state.BoltOptions{Path: filepath.Join(t.TempDir(), "state.db")})
	s.Prepare(context.Background())
	defer s.Close(context.Background())
	exec := executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		t.Fatal("invalid request executed")
		return nil, nil
	})
	reader := resolverFunc(func(context.Context, string) (*capcontract.Contract, error) {
		t.Fatal("invalid input reached artifact lookup")
		return nil, nil
	})
	b, e := NewRecoverable(RecoverableConfig{ExecutionID: "v1"}, RecoverableDeps{State: s, Executor: exec, Contracts: reader})
	if e != nil {
		t.Fatal(e)
	}
	for _, call := range []capexecution.ExecutionRequest{{CallContext: &caphost.CallContext{Host: &caphost.MemoryHost{}}}, {Args: []any{map[string]any{"x": 1}}}} {
		if _, e := b.ExecuteRecoverableBatch(context.Background(), capbatch.RecoverableBatchRequest{ID: "bad", Calls: []capexecution.ExecutionRequest{call}}); e == nil {
			t.Fatal("invalid input accepted")
		}
	}
	for _, o := range []RecoverableConfig{{}, {ExecutionID: "v1", Workers: 65}, {ExecutionID: "v1", MaxBatch: 65537}} {
		if _, e := NewRecoverable(o, RecoverableDeps{State: s, Executor: exec, Contracts: reader}); e == nil {
			t.Fatal(o)
		}
	}
}

func TestRecoverableCopiesContextAndBindsExecutionIdentity(t *testing.T) {
	ctx := context.Background()
	s, _ := state.NewBoltStore(state.BoltOptions{Path: filepath.Join(t.TempDir(), "state.db")})
	if e := s.Prepare(ctx); e != nil {
		t.Fatal(e)
	}
	defer s.Close(ctx)
	code := artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, Guarantees: capartifact.PolicyGuarantees{Deterministic: true}})
	c := &capcontract.Contract{Artifact: code}
	input := capdeployment.DeploymentInput{ChainID: "copy", Sender: "test"}
	c.Address, _ = deployment.DeriveAddress(input, c.ManifestSHA256)
	c.Deployment = &capdeployment.DeploymentRecord{Version: capdeployment.DeploymentVersion, Input: input, ArtifactSHA256: c.ManifestSHA256}
	sender := caphost.Address("alice")
	height := uint64(7)
	args := []any{uint64(18446744073709551615)}
	request := capbatch.RecoverableBatchRequest{ID: "copy", Calls: []capexecution.ExecutionRequest{{Address: c.Address, Function: "F", Args: args, CallContext: &caphost.CallContext{Sender: &sender, BlockHeight: &height}}}}
	exec := executorFunc(func(_ context.Context, r capexecution.ExecutionRequest, _ capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		sender = "changed"
		height = 9
		args[0] = uint64(0)
		request.Calls[0].Function = "changed"
		if r.Function != "F" || *r.CallContext.Sender != "alice" || *r.CallContext.BlockHeight != 7 || r.Args[0].(capprotocol.Value).Type.Kind != "uint64" {
			t.Error("caller mutation changed frozen request", r)
		}
		return &capexecution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}}, nil
	})
	deps := RecoverableDeps{State: s, Executor: exec, Contracts: resolverFunc(func(context.Context, string) (*capcontract.Contract, error) { return c, nil })}
	b, e := NewRecoverable(RecoverableConfig{ExecutionID: "v1"}, deps)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := b.ExecuteRecoverableBatch(ctx, request); e != nil {
		t.Fatal(e)
	}
	sender = "alice"
	height = 7
	args[0] = uint64(18446744073709551615)
	request.Calls[0].Function = "F"
	different, e := NewRecoverable(RecoverableConfig{ExecutionID: "v2"}, deps)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := different.ExecuteRecoverableBatch(ctx, request); !errors.Is(e, capbatch.ErrBatchIdentityConflict) {
		t.Fatal(e)
	}
}

type unusedRecoveryStore struct{ capbatch.RecoverableBatchStore }

func TestRecoverableRejectsEmptyContractResolverResult(t *testing.T) {
	for _, empty := range []*capcontract.Contract{nil, {Address: "a"}} {
		reader := resolverFunc(func(context.Context, string) (*capcontract.Contract, error) { return empty, nil })
		b, err := NewRecoverable(RecoverableConfig{ExecutionID: "rules-v1"}, RecoverableDeps{State: &unusedRecoveryStore{}, Executor: executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
			panic("invalid contract reached execution")
		}), Contracts: reader})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.ExecuteRecoverableBatch(context.Background(), capbatch.RecoverableBatchRequest{ID: "batch", Calls: []capexecution.ExecutionRequest{{Address: "a", Function: "F"}}}); err == nil {
			t.Fatal("empty contract accepted")
		}
	}
}
