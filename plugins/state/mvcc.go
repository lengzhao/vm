package state

import (
	"container/list"
	"context"
	"sync"

	capstate "github.com/lengzhao/vm/cap/state"
)

// MVCC snapshots share immutable values and validate against recent writes.
type MVCC struct {
	mu      sync.Mutex
	values  *stateTable[[]byte]
	history history
}

var _ capstate.StateStore = (*MVCC)(nil)
var _ capstate.SnapshotStore = (*MVCC)(nil)

func NewMVCCStore() *MVCC {
	return &MVCC{values: newStateTable[[]byte]()}
}
func (s *MVCC) Begin(ctx context.Context) (capstate.StateTransaction, error) {
	return s.BeginSnapshot(ctx)
}
func (s *MVCC) BeginSnapshot(ctx context.Context) (capstate.SnapshotTransaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &mvccTransaction{transaction: &transaction{parent: ctx, snapshot: s.values, reads: make(map[capstate.StateKey]struct{}), writes: make(map[capstate.StateKey]capstate.StateWrite)}, owner: s, reader: s.history.readers.PushBack(s.history.epoch)}, nil
}

type mvccTransaction struct {
	*transaction
	owner  *MVCC
	reader *list.Element
}

func (t *mvccTransaction) validate(ctx context.Context) error {
	if err := t.check(ctx); err != nil {
		return err
	}
	for k := range t.reads {
		if err := t.check(ctx); err != nil {
			return err
		}
		if t.owner.history.changedAfter(k, t.reader) {
			return capstate.ErrStateConflict
		}
	}
	for k := range t.writes {
		if err := t.check(ctx); err != nil {
			return err
		}
		if t.owner.history.changedAfter(k, t.reader) {
			return capstate.ErrStateConflict
		}
	}
	return nil
}
func (t *mvccTransaction) Validate(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.owner.mu.Lock()
	defer t.owner.mu.Unlock()
	return t.validate(ctx)
}
func (t *mvccTransaction) Commit(ctx context.Context) error { return t.commit(ctx, nil) }

// commit prepares everything before the optional durable publication boundary.
// After persist succeeds, publication must not fail, even if cancellation races.
func (t *mvccTransaction) commit(ctx context.Context, persist func(map[capstate.StateKey]capstate.StateWrite) error) error {
	return t.finalize(ctx, true, func(w map[capstate.StateKey]capstate.StateWrite) error {
		if persist != nil && len(w) > 0 {
			return persist(w)
		}
		return nil
	})
}

// finalize may discard guest writes while atomically recording a failure receipt.
// All allocations/checks precede durable publication, including read-only receipts.
func (t *mvccTransaction) finalize(ctx context.Context, apply bool, persist func(map[capstate.StateKey]capstate.StateWrite) error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.owner.mu.Lock()
	defer t.owner.mu.Unlock()
	if err := t.validate(ctx); err != nil {
		return err
	}
	writes := t.writes
	if !apply {
		writes = nil
	}
	values := t.owner.values
	h := &t.owner.history
	if len(writes) > 0 {
		check := func() error { return t.check(ctx) }
		var err error
		values, err = values.apply(check, writes, stateValue)
		if err != nil {
			return err
		}
		if err = h.reserve(ctx, writes); err != nil {
			h.abort()
			return err
		}
	}
	if err := t.check(ctx); err != nil {
		h.abort()
		return err
	}
	if persist != nil {
		if err := persist(writes); err != nil {
			h.abort()
			return err
		}
	}
	t.owner.values = values
	h.publish(writes)
	t.release()
	return nil
}

// release requires both transaction and store locks, in that order.
func (t *mvccTransaction) release() {
	t.owner.history.release(t.reader)
	t.reader = nil
	t.closed = true
	t.snapshot = nil
}
func (t *mvccTransaction) Rollback() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.owner.mu.Lock()
	defer t.owner.mu.Unlock()
	t.release()
	return nil
}
