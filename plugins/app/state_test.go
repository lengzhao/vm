package app

import (
	"context"
	"errors"
	"github.com/lengzhao/vm/cap/objects"
	"strings"
	"testing"

	binary "github.com/lengzhao/binary"

	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	caphost "github.com/lengzhao/vm/cap/host"
	caprunner "github.com/lengzhao/vm/cap/runner"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/gas"
	"github.com/lengzhao/vm/plugins/state"
)

func TestExecutionStateCommitAndRollback(t *testing.T) {
	for _, mode := range []string{"success", "error", "nil", "cancel", "dry_run"} {
		t.Run(mode, func(t *testing.T) {
			store := state.NewMemory()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			d := &depsStub{run: func(ctx context.Context) (*caprunner.CallResult, error) {
				object, ok := objects.ObjectsFromContext(ctx)
				if !ok {
					t.Fatal("runner lacks scoped object")
				}
				if _, err := object.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "field", Value: []byte("value")}); err != nil {
					t.Fatal(err)
				}
				result := &caprunner.CallResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, Events: []caphost.Event{{Name: "written"}}, GasConsumed: 20}
				switch mode {
				case "error":
					return result, errors.New("failed")
				case "nil":
					return nil, nil
				case "cancel":
					cancel()
				}
				return result, nil
			}}
			e, err := composeTestApp(testOptions{}, testDependencies{Policy: d, ABI: d, Compiler: d, Deployer: d, Contracts: d, Runner: d, Estimator: d, Validator: d, State: store})
			if err != nil {
				t.Fatal(err)
			}
			req := capexecution.ExecutionRequest{Address: "real", Function: "F"}
			var result *capexecution.ExecuteResult
			if mode == "dry_run" {
				_, err = e.EstimateGas(ctx, "real", "F", &capexecution.EstimateOptions{DryRun: true})
			} else {
				result, err = e.Execute(ctx, req)
			}
			if mode == "success" {
				if err != nil || len(result.Events) != 1 {
					t.Fatalf("result=%v err=%v", result, err)
				}
			} else if mode != "dry_run" {
				if err == nil {
					t.Fatal("expected failure")
				}
				if result != nil && (len(result.Events) > 0 || len(result.Data) > 0) {
					t.Fatal("failure published data/events")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			view, _ := store.Begin(context.Background())
			defer view.Rollback()
			_, exists, _ := view.Get(context.Background(), capstate.StateKey{Contract: "real", Key: "field"})
			if exists != (mode == "success") {
				t.Fatalf("state committed in %s: %v", mode, exists)
			}
			_, exists, _ = view.Get(context.Background(), capstate.StateKey{Contract: "spoofed", Key: "field"})
			if exists {
				t.Fatal("context address escaped storage scope")
			}
		})
	}
}

type faultStore struct {
	capstate.StateStore
	commitErr, rollbackErr error
	commits, rollbacks     int
}
type faultTransaction struct {
	capstate.StateTransaction
	owner *faultStore
}

func (s *faultStore) Begin(ctx context.Context) (capstate.StateTransaction, error) {
	tx, err := s.StateStore.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &faultTransaction{StateTransaction: tx, owner: s}, nil
}
func (tx *faultTransaction) Commit(ctx context.Context) error {
	tx.owner.commits++
	if tx.owner.commitErr != nil {
		return tx.owner.commitErr
	}
	return tx.StateTransaction.Commit(ctx)
}
func (tx *faultTransaction) Rollback() error {
	tx.owner.rollbacks++
	err := tx.StateTransaction.Rollback()
	return errors.Join(err, tx.owner.rollbackErr)
}

type lowMeterFactory struct{}

func (lowMeterFactory) NewMeter() capgas.GasMetering { m := gas.NewMeter(); m.SetGasLimit(1); return m }

func TestStateFailureAndGasRejectionRollback(t *testing.T) {
	for _, mode := range []string{"conflict", "backend", "ignored-object-error", "gas", "panic", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			base := state.NewMemory()
			sentinel := errors.New("storage failure")
			store := &faultStore{StateStore: base}
			if mode == "conflict" {
				store.commitErr = capstate.ErrStateConflict
			}
			if mode == "backend" {
				store.commitErr = sentinel
			}
			if mode == "rollback" {
				store.rollbackErr = sentinel
			}
			d := &depsStub{run: func(ctx context.Context) (*caprunner.CallResult, error) {
				o, _ := objects.ObjectsFromContext(ctx)
				if _, err := o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("pending")}); err != nil {
					t.Fatal(err)
				}
				if mode == "ignored-object-error" {
					_, _ = o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: strings.Repeat("x", caphost.MaxObjectKeyBytes+1)})
				}
				if mode == "panic" {
					panic("custom runner panic")
				}
				result := &caprunner.CallResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, Events: []caphost.Event{{Name: "pending"}}, GasConsumed: 20}
				if mode == "rollback" {
					return result, errors.New("runner failed")
				}
				return result, nil
			}}
			options := testOptions{}
			deps := testDependencies{State: store, Policy: d, ABI: d, Compiler: d, Deployer: d, Contracts: d, Runner: d, Estimator: d, Validator: d}
			if mode == "gas" {
				options.EnableGasMetering = true
				options.MaxGasLimit = 1
				deps.Meters = lowMeterFactory{}
			}
			e, err := composeTestApp(options, deps)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "panic" {
				func() {
					defer func() {
						if recover() == nil {
							t.Error("panic missing")
						}
					}()
					_, _ = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: "real", Function: "F"})
				}()
			} else {
				out, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: "real", Function: "F"})
				if err == nil {
					t.Fatal("expected error")
				}
				if out != nil && (len(out.Data) > 0 || len(out.Events) > 0) {
					t.Fatal("failure published result")
				}
				if mode == "conflict" && !errors.Is(err, capstate.ErrStateConflict) {
					t.Fatal(err)
				}
				if (mode == "backend" || mode == "rollback") && !errors.Is(err, sentinel) {
					t.Fatal(err)
				}
			}
			if store.rollbacks != 1 {
				t.Fatalf("rollbacks=%d", store.rollbacks)
			}
			view, _ := base.Begin(context.Background())
			defer view.Rollback()
			if _, exists, _ := view.Get(context.Background(), capstate.StateKey{Contract: "real", Key: "x"}); exists {
				t.Fatal("failure committed")
			}
		})
	}
}
