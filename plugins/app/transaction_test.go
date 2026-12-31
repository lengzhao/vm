package app

import (
	binary "github.com/lengzhao/binary"
	capcontract "github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/objects"

	"context"
	"errors"
	"testing"

	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/state"
)

func TestExecuteTransactionLeavesOwnershipWithCaller(t *testing.T) {
	ctx := context.Background()
	store := state.NewMVCCStore()
	tx, _ := store.BeginSnapshot(ctx)
	defer tx.Rollback()
	d := &depsStub{run: func(ctx context.Context) (*caprunner.CallResult, error) {
		o, ok := objects.ObjectsFromContext(ctx)
		if !ok {
			t.Fatal("no object")
		}
		if _, e := o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("value")}); e != nil {
			t.Fatal(e)
		}
		return &caprunner.CallResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, GasConsumed: 12, Events: []caphost.Event{{Name: "event"}}}, nil
	}}
	e := testEngine(t, d)
	r, err := e.kernel.ExecuteTransaction(ctx, capexecution.ExecutionRequest{Address: "a", Function: "F"}, tx)
	if err != nil || string(r.Data) !=
		encoded(t, int64(1)) {
		t.Fatal(r, err)
	}
	outside, _ := store.BeginSnapshot(ctx)
	defer outside.Rollback()
	if _, ok, _ := outside.Get(ctx, capstate.StateKey{Contract: "a", Key: "x"}); ok {
		t.Fatal("committed before caller")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	check, _ := store.Begin(ctx)
	defer check.Rollback()
	v, _, _ := check.Get(ctx, capstate.StateKey{Contract: "a", Key: "x"})
	if string(v) != "value" {
		t.Fatal(string(v))
	}
}
func TestExecuteTransactionFailureAndCancellation(t *testing.T) {
	ctx := context.Background()
	tx, _ := state.NewMVCCStore().BeginSnapshot(ctx)
	defer tx.Rollback()
	boom := errors.New("business")
	d := &depsStub{run: func(ctx context.Context) (*caprunner.CallResult, error) {
		o, _ := objects.ObjectsFromContext(ctx)
		o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("bad")})
		return &caprunner.CallResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, Events: []caphost.Event{{Name: "bad"}}, GasConsumed: 12}, boom
	}}
	e := testEngine(t, d)
	r, err := e.kernel.ExecuteTransaction(ctx, capexecution.ExecutionRequest{Address: "a", Function: "F"}, tx)
	if !errors.Is(err, boom) || r == nil || r.Data != nil || r.Events != nil || r.GasConsumed != 12 {
		t.Fatal(r, err)
	}
	if err := tx.Validate(ctx); err != nil {
		t.Fatal("callee closed transaction", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.kernel.ExecuteTransaction(canceled, capexecution.ExecutionRequest{Address: "a", Function: "F"}, tx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := e.kernel.ExecuteTransaction(ctx, capexecution.ExecutionRequest{Address: "a", Function: "F"}, nil); err == nil {
		t.Fatal("nil transaction")
	}
}

type failedReader struct{ err error }

func (r failedReader) Get(context.Context, string) (*capcontract.Contract, error) {
	return nil, r.err
}
func TestTransactionExecutionMatchesLoadError(t *testing.T) {
	e := testEngine(t, &depsStub{})
	d := e.deps
	d.Contracts = failedReader{err: errors.New("storage unavailable")}
	e, _ = composeTestApp(e.options, d)
	ctx := context.Background()
	tx, _ := state.NewMVCCStore().Begin(ctx)
	defer tx.Rollback()
	_, serial := e.Execute(ctx, capexecution.ExecutionRequest{Address: "a", Function: "F"})
	_, scheduled := e.kernel.ExecuteTransaction(ctx, capexecution.ExecutionRequest{Address: "a", Function: "F"}, tx)
	if serial == nil || scheduled == nil || serial.Error() != scheduled.Error() {
		t.Fatal(serial, scheduled)
	}
}

func TestExecutionRequestShapeHasStableCode(t *testing.T) {
	ctx := context.Background()
	e := testEngine(t, &depsStub{})
	tx, _ := state.NewMVCCStore().Begin(ctx)
	defer tx.Rollback()
	for _, req := range []capexecution.ExecutionRequest{{Address: "a"}, {Function: "F"}} {
		_, serial := e.Execute(ctx, req)
		_, scheduled := e.kernel.ExecuteTransaction(ctx, req, tx)
		for _, err := range []error{serial, scheduled} {
			var ee *capprotocol.ExecutionError
			if !errors.As(err, &ee) || ee.Code != capprotocol.CodeInvalidRequest {
				t.Fatalf("unclassified request: %v", err)
			}
		}
	}
}
