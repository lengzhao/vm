package batch

import (
	"context"
	"errors"
	"fmt"
	binary "github.com/lengzhao/binary"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/state"
)

type executorFunc func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error)

func (f executorFunc) ExecuteTransaction(c context.Context, r capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
	return f(c, r, tx)
}
func makeBatch(t *testing.T, workers int, s capstate.SnapshotStore, e capexecution.TransactionExecutor) *Ordered {
	t.Helper()
	b, err := NewOrdered(Options{Workers: workers}, Dependencies{State: s, Executor: e})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestOrderedMatchesSerialAndReexecutesStaleFailure(t *testing.T) {
	for _, workers := range []int{1, 2, 4} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			s := state.NewMVCCStore()
			var calls atomic.Int32
			e := executorFunc(func(ctx context.Context, r capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
				calls.Add(1)
				k := capstate.StateKey{Contract: "a", Key: "counter"}
				v, _, err := tx.Get(ctx, k)
				if err != nil {
					return nil, err
				}
				n, _ := strconv.Atoi(string(v))
				if r.Function == "NeedValue" && n == 0 {
					return &capexecution.ExecuteResult{GasConsumed: 7}, &capprotocol.ExecutionError{Code: capprotocol.CodeContractError, Message: "missing"}
				}
				if r.Function == "Read" {
					return &capexecution.ExecuteResult{Data: []byte(strconv.Itoa(n)), GasConsumed: uint64(n + 1)}, nil
				}
				if err := tx.Set(ctx, k, []byte(strconv.Itoa(n+1))); err != nil {
					return nil, err
				}
				return &capexecution.ExecuteResult{Data: []byte(strconv.Itoa(n + 1)), Events: []caphost.Event{{Name: fmt.Sprint(n + 1)}}, GasConsumed: uint64(n + 10)}, nil
			})
			b := makeBatch(t, workers, s, e)
			requests := []capexecution.ExecutionRequest{{Function: "Write"}, {Function: "NeedValue"}, {Function: "Read"}, {Function: "Write"}}
			got, err := b.ExecuteBatch(context.Background(), requests)
			if err != nil || len(got) != 4 {
				t.Fatal(got, err)
			}
			for i, want := range []string{"1", "2", "2", "3"} {
				if got[i].Err != nil || got[i].Result == nil || string(got[i].Result.Data) != want {
					t.Fatalf("item %d: %+v", i, got[i])
				}
			}
			for i, want := range []uint64{10, 11, 3, 12} {
				if got[i].Result.GasConsumed != want {
					t.Fatal("speculative gas leaked", got)
				}
			}
			if workers > 1 && calls.Load() <= 4 {
				t.Fatal("did not retry stale observations")
			}
		})
	}
}
func TestOrderedIndependentWritesAndFailureDoNotPublish(t *testing.T) {
	s := state.NewMVCCStore()
	var calls atomic.Int32
	e := executorFunc(func(ctx context.Context, r capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		calls.Add(1)
		tx.Set(ctx, capstate.StateKey{Key: r.Function}, []byte("v"))
		result := &capexecution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, Events: []caphost.Event{{Name: "ok"}}, GasConsumed: 5}
		if r.Function == "fail" {
			return result, &capprotocol.ExecutionError{Code: capprotocol.CodeContractError, Message: "failure"}
		}
		return result, nil
	})
	got, err := makeBatch(t, 4, s, e).ExecuteBatch(context.Background(), []capexecution.ExecutionRequest{{Function: "a"}, {Function: "fail"}, {Function: "b"}})
	if err != nil || len(got) != 3 || got[1].Err == nil || calls.Load() != 3 {
		t.Fatal(got, err, calls.Load())
	}
	if got[1].Result.Data != nil || got[1].Result.Events != nil {
		t.Fatal("failed output leaked")
	}
	tx, _ := s.Begin(context.Background())
	defer tx.Rollback()
	if _, ok, _ := tx.Get(context.Background(), capstate.StateKey{Key: "fail"}); ok {
		t.Fatal("failed writes committed")
	}
}
func TestOrderedBoundedConcurrencyAndCancellation(t *testing.T) {
	var active, maxActive atomic.Int32
	entered := make(chan struct{}, 2)
	e := executorFunc(func(ctx context.Context, _ capexecution.ExecutionRequest, _ capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maxActive.Load(); n > old; old = maxActive.Load() {
			if maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	b := makeBatch(t, 2, state.NewMVCCStore(), e)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := b.ExecuteBatch(ctx, make([]capexecution.ExecutionRequest, 4)); done <- err }()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("workers did not start")
		}
	}
	// A second batch cannot enter while the first owns this scheduler.
	waiting, stop := context.WithCancel(context.Background())
	stop()
	if _, err := b.ExecuteBatch(waiting, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation stuck")
	}
	if maxActive.Load() != 2 || active.Load() != 0 {
		t.Fatal(maxActive.Load(), active.Load())
	}
}

type trackedStore struct {
	base           *state.MVCC
	mu             sync.Mutex
	opened, closed int
	rollbackErr    error
}
type trackedTx struct {
	capstate.SnapshotTransaction
	owner *trackedStore
	once  sync.Once
}

func (s *trackedStore) BeginSnapshot(ctx context.Context) (capstate.SnapshotTransaction, error) {
	tx, err := s.base.BeginSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.opened++
	s.mu.Unlock()
	return &trackedTx{SnapshotTransaction: tx, owner: s}, nil
}
func (t *trackedTx) Rollback() error {
	t.once.Do(func() { t.owner.mu.Lock(); t.owner.closed++; t.owner.mu.Unlock() })
	return errors.Join(t.SnapshotTransaction.Rollback(), t.owner.rollbackErr)
}
func TestOrderedRollbackFailureStopsAndCleansWindow(t *testing.T) {
	boom := errors.New("rollback failed")
	s := &trackedStore{base: state.NewMVCCStore(), rollbackErr: boom}
	e := executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		return nil, &capprotocol.ExecutionError{Code: capprotocol.CodeContractError, Message: "business"}
	})
	got, err := makeBatch(t, 3, s, e).ExecuteBatch(context.Background(), make([]capexecution.ExecutionRequest, 6))
	if !errors.Is(err, boom) || len(got) != 0 {
		t.Fatal(got, err)
	}
	if s.opened != 3 || s.closed != 3 {
		t.Fatal(s.opened, s.closed)
	}
}
func TestOrderedRejectsLimitsAndNilDependencies(t *testing.T) {
	for _, o := range []Options{{Workers: -1}, {Workers: 65}, {MaxBatch: -1}, {MaxBatch: 65537}} {
		if _, err := NewOrdered(o, Dependencies{}); err == nil {
			t.Fatal(o)
		}
	}
	if _, err := NewOrdered(Options{}, Dependencies{}); err == nil {
		t.Fatal("nil deps")
	}
	e := executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		t.Fatal("executed oversized batch")
		return nil, nil
	})
	b, err := NewOrdered(Options{MaxBatch: 1}, Dependencies{State: state.NewMVCCStore(), Executor: e})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ExecuteBatch(context.Background(), make([]capexecution.ExecutionRequest, 2)); err == nil {
		t.Fatal("batch limit ignored")
	}
}

func TestOrderedInfrastructureErrorStopsAtCommittedPrefix(t *testing.T) {
	business := &capprotocol.ExecutionError{Code: capprotocol.CodeContractError, Message: "business"}
	process := &capprotocol.ExecutionError{Code: capprotocol.CodeProcessFailure, Message: "cleanup failed"}
	for _, failure := range []error{process, errors.Join(business, process), &capprotocol.ExecutionError{Code: caphost.CodeStateFailure, Message: "state failed"}, context.Canceled, errors.New("unknown infrastructure")} {
		t.Run(failure.Error(), func(t *testing.T) {
			s := state.NewMVCCStore()
			e := executorFunc(func(ctx context.Context, r capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
				tx.Set(ctx, capstate.StateKey{Key: r.Function}, []byte("v"))
				if r.Function == "stop" {
					return nil, failure
				}
				return &capexecution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}}, nil
			})
			got, err := makeBatch(t, 3, s, e).ExecuteBatch(context.Background(), []capexecution.ExecutionRequest{{Function: "first"}, {Function: "stop"}, {Function: "later"}})
			if !errors.Is(err, failure) || len(got) != 1 {
				t.Fatalf("prefix=%d err=%v", len(got), err)
			}
			tx, _ := s.Begin(context.Background())
			defer tx.Rollback()
			for _, key := range []string{"first", "stop", "later"} {
				_, exists, _ := tx.Get(context.Background(), capstate.StateKey{Key: key})
				if exists != (key == "first") {
					t.Fatal("published wrong prefix", key)
				}
			}
		})
	}
}

type failingSnapshotStore struct {
	capstate.SnapshotStore
	begins int
	failAt int
	err    error
}

func (s *failingSnapshotStore) BeginSnapshot(ctx context.Context) (capstate.SnapshotTransaction, error) {
	s.begins++
	if s.begins == s.failAt {
		return nil, s.err
	}
	return s.SnapshotStore.BeginSnapshot(ctx)
}
func TestOrderedBeginFailureCleansUnexecutedSnapshots(t *testing.T) {
	tracked := &trackedStore{base: state.NewMVCCStore()}
	boom := errors.New("snapshot unavailable")
	s := &failingSnapshotStore{SnapshotStore: tracked, failAt: 2, err: boom}
	e := executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		t.Fatal("partial window executed")
		return nil, nil
	})
	got, err := makeBatch(t, 3, s, e).ExecuteBatch(context.Background(), make([]capexecution.ExecutionRequest, 3))
	if !errors.Is(err, boom) || len(got) != 0 || tracked.closed != 1 {
		t.Fatal(got, err, tracked.closed)
	}
}

type conflictingStore struct {
	capstate.SnapshotStore
	commits atomic.Int32
}
type conflictingTx struct {
	capstate.SnapshotTransaction
	owner *conflictingStore
}

func (s *conflictingStore) BeginSnapshot(ctx context.Context) (capstate.SnapshotTransaction, error) {
	tx, e := s.SnapshotStore.BeginSnapshot(ctx)
	if e != nil {
		return nil, e
	}
	return &conflictingTx{SnapshotTransaction: tx, owner: s}, nil
}
func (t *conflictingTx) Commit(context.Context) error {
	t.owner.commits.Add(1)
	return capstate.ErrStateConflict
}
func TestOrderedSecondConflictStopsWithoutInfiniteRetry(t *testing.T) {
	s := &conflictingStore{SnapshotStore: state.NewMVCCStore()}
	var calls atomic.Int32
	e := executorFunc(func(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		calls.Add(1)
		return &capexecution.ExecuteResult{}, nil
	})
	got, err := makeBatch(t, 1, s, e).ExecuteBatch(context.Background(), make([]capexecution.ExecutionRequest, 2))
	if !errors.Is(err, capstate.ErrStateConflict) || len(got) != 0 || calls.Load() != 2 || s.commits.Load() != 2 {
		t.Fatal(got, err, calls.Load(), s.commits.Load())
	}
}

func TestOrderedExecutorHasNoCompletionAuthority(t *testing.T) {
	e := executorFunc(func(_ context.Context, _ capexecution.ExecutionRequest, tx capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
		if _, ok := tx.(interface{ Commit(context.Context) error }); ok {
			return nil, fmt.Errorf("executor received commit authority")
		}
		if _, ok := tx.(interface{ Rollback() error }); ok {
			return nil, fmt.Errorf("executor received rollback authority")
		}
		return &capexecution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}}, nil
	})
	b := makeBatch(t, 1, state.NewMVCCStore(), e)
	out, err := b.ExecuteBatch(context.Background(), []capexecution.ExecutionRequest{{Function: "F"}})
	if err != nil || len(out) != 1 || out[0].Err != nil {
		t.Fatal(out, err)
	}
}

func TestCodecErrorsAreTransactionFailures(t *testing.T) {
	for _, code := range []capprotocol.ErrorCode{capprotocol.CodeUnsupportedType, capprotocol.CodeInvalidEncoding, capprotocol.CodeCodecLimitExceeded} {
		failure := &capprotocol.ExecutionError{Code: code, Message: "codec"}
		if !transactionFailure(failure) {
			t.Fatalf("codec %s stopped batch", code)
		}
		if transactionFailure(errors.Join(failure, errors.New("infrastructure failure"))) {
			t.Fatal("joined infrastructure failure was hidden")
		}
	}
}
