package executor_test

import (
	"context"
	"errors"
	binary "github.com/lengzhao/binary"
	"testing"

	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/executor"
	backend "github.com/lengzhao/vm/plugins/state"
)

type emptyKernel struct{}

func (emptyKernel) ExecuteTransaction(ctx context.Context, _ execution.ExecutionRequest, view state.ReadWriter) (*execution.ExecuteResult, error) {
	if _, ok := view.(interface{ Commit(context.Context) error }); ok {
		panic("kernel received commit authority")
	}
	if err := view.Set(ctx, state.StateKey{Contract: "a", Key: "x"}, []byte("bad")); err != nil {
		return nil, err
	}
	return nil, nil
}
func TestNilKernelResultCannotCommitWrites(t *testing.T) {
	store := backend.NewMemory()
	service, err := executor.New(executor.Config{}, executor.Deps{State: store, Kernel: emptyKernel{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Execute(context.Background(), execution.ExecutionRequest{Address: "a", Function: "F"}); err == nil {
		t.Fatal("nil kernel result accepted")
	}
	tx, _ := store.Begin(context.Background())
	defer tx.Rollback()
	if _, ok, _ := tx.Get(context.Background(), state.StateKey{Contract: "a", Key: "x"}); ok {
		t.Fatal("invalid execution committed")
	}
}

type canceledKernel struct{ cancel context.CancelFunc }

func (k canceledKernel) ExecuteTransaction(ctx context.Context, _ execution.ExecutionRequest, v state.ReadWriter) (*execution.ExecuteResult, error) {
	v.Set(ctx, state.StateKey{Key: "x"}, []byte("bad"))
	k.cancel()
	return &execution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, GasConsumed: 12}, nil
}
func TestDryRunObservesCancellationFromCustomKernel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := backend.NewMemory()
	e, _ := executor.New(executor.Config{}, executor.Deps{State: s, Kernel: canceledKernel{cancel}})
	out, err := e.DryRun(ctx, execution.ExecutionRequest{Address: "a", Function: "F"})
	if !errors.Is(err, context.Canceled) || out == nil || out.Data != nil || out.Events != nil || out.GasConsumed != 12 {
		t.Fatal(out, err)
	}
	tx, _ := s.Begin(context.Background())
	defer tx.Rollback()
	if _, ok, _ := tx.Get(context.Background(), state.StateKey{Key: "x"}); ok {
		t.Fatal("dry run committed")
	}
}
