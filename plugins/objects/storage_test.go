package objects

import (
	"context"
	"errors"
	"testing"

	obj "github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
	st "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/state"
)

func TestSeparateFieldsMVCC(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	begin := func() st.StateTransaction {
		tx, e := db.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { tx.Rollback() })
		return tx
	}
	apply := func(tx st.StateTransaction, op, key, value string) {
		t.Helper()
		s := NewService(OwnerPolicy{}).Bind(tx, obj.ObjectScope{Contract: "c", Sender: "a"})
		defer s.Close()
		_, e := s.Apply(ctx, obj.ObjectCommand{ID: "x", Op: op, Key: key, Value: []byte(value)})
		if e != nil {
			t.Fatal(e)
		}
	}
	tx := begin()
	apply(tx, "create", "", "")
	apply(tx, "set", "", "a")
	apply(tx, "set", "\x00", "b")
	if len(tx.WriteSet()) != 8 {
		t.Fatalf("expected M,Q and two H/S/V triples, got %d keys", len(tx.WriteSet()))
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"owner", "exists"} {
		tx = begin()
		apply(tx, op, "", "")
		if keys := tx.ReadSet(); len(keys) != 1 || keys[0].Key[len(keys[0].Key)-1] != 'M' {
			t.Fatal(keys)
		}
	}
	a, b := begin(), begin()
	apply(a, "set", "", "c")
	apply(b, "set", "\x00", "d")
	for _, x := range []st.StateTransaction{a, b} {
		if len(x.WriteSet()) != 1 {
			t.Fatal(x.WriteSet())
		}
		if e := x.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	a, b = begin(), begin()
	apply(a, "set", "", "cc")
	apply(b, "set", "\x00", "dd")
	if e := a.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e := b.Commit(ctx); !errors.Is(e, st.ErrStateConflict) {
		t.Fatal(e)
	}
}

func TestObjectGasSequenceAndCleanup(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	tx, _ := db.Begin(ctx)
	defer tx.Rollback()
	svc := NewService(OwnerPolicy{})
	scope := obj.ObjectScope{Contract: "c", Sender: "a"}
	s := svc.Bind(tx, scope)
	const id = "x\x00H"
	run := func(op, key string, size int, want uint64) obj.ObjectReply {
		t.Helper()
		c := obj.ObjectCommand{ID: id, Op: op, Key: key, Value: make([]byte, size)}
		gas, _ := protocol.ObjectRequestGas(op, key, c.Value)
		c.ChargeExtra = func(n uint64) error { gas += n; return nil }
		r, e := s.Apply(ctx, c)
		if e != nil || gas != want {
			t.Fatalf("%s: gas=%d want %d err=%v", op, gas, want, e)
		}
		return r
	}
	run("create", "", 0, 20)
	run("set", "balance", 32, 29)
	run("set", "balance", 32, 13)
	run("get", "balance", 0, 7)
	run("set", "balance", 1024, 25)
	run("get", "balance", 0, 10)
	run("delete", "balance", 0, 18)
	run("delete", "balance", 0, 6)
	run("set", "", 0, 26)
	if !run("get", "", 0, 5).Exists {
		t.Fatal("empty field lost")
	}
	run("set", "balance", 1024, 35)
	run("set", "0123456789abcd", 1025, 37)
	s.Close()
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	s = svc.Bind(tx, scope)
	denied := errors.New("out of gas")
	if _, e := s.Apply(ctx, obj.ObjectCommand{Op: "destroy", ID: id, ChargeExtra: func(n uint64) error { return denied }}); !errors.Is(e, denied) || len(tx.WriteSet()) != 0 || len(tx.ReadSet()) != 2 {
		t.Fatal(e, tx.ReadSet())
	}
	tx.Rollback()
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	s = svc.Bind(tx, scope)
	run("destroy", "", 0, 50)
	if len(tx.ReadSet()) != 8 || len(tx.WriteSet()) != 11 {
		t.Fatal(tx.ReadSet(), tx.WriteSet())
	}
	for _, w := range tx.WriteSet() {
		if !w.Deleted && (w.Key.Key != objectPrefix(id)+"M" || string(w.Value) != "\x02") {
			t.Fatal(w)
		}
	}
	if run("exists", "", 0, 5).Exists {
		t.Fatal("live tombstone")
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
}

func TestLogicalQuotaAndTransferConflict(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	svc := NewService(OwnerPolicy{})
	scope := obj.ObjectScope{Contract: "c", Sender: "a"}
	tx, _ := db.Begin(ctx)
	defer tx.Rollback()
	s := svc.Bind(tx, scope)
	if _, e := s.Apply(ctx, obj.ObjectCommand{Op: "create", ID: "x"}); e != nil {
		t.Fatal(e)
	}
	c := obj.ObjectCommand{ID: "x", Op: "set", Value: make([]byte, 65535)}
	for i := 0; i < 16; i++ {
		c.Key = string(rune('a' + i))
		if _, e := s.Apply(ctx, c); e != nil {
			t.Fatal(e)
		}
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	c.Value = make([]byte, 65536)
	if _, e := svc.Bind(tx, scope).Apply(ctx, c); e == nil || len(tx.WriteSet()) != 0 {
		t.Fatal("accepted quota + 1")
	}
	a, _ := db.Begin(ctx)
	defer a.Rollback()
	b, _ := db.Begin(ctx)
	defer b.Rollback()
	c.Value = c.Value[:65535]
	if _, e := svc.Bind(a, scope).Apply(ctx, c); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Bind(b, scope).Apply(ctx, obj.ObjectCommand{ID: "x", Op: "transfer", Owner: "bob"}); e != nil || len(b.ReadSet()) != 1 || len(b.WriteSet()) != 1 {
		t.Fatal(e)
	}
	if e := b.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e := a.Commit(ctx); !errors.Is(e, st.ErrStateConflict) {
		t.Fatal(e)
	}
}

type failFieldWrite struct{ st.ReadWriter }

func (f failFieldWrite) Set(ctx context.Context, k st.StateKey, v []byte) error {
	if k.Key == objectPrefix("x")+"Vk" {
		return context.Canceled
	}
	return f.ReadWriter.Set(ctx, k, v)
}

func TestPartialFieldFailureLatchesAndRollsBack(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	svc := NewService(OwnerPolicy{})
	scope := obj.ObjectScope{Contract: "c", Sender: "a"}
	seed, _ := db.Begin(ctx)
	if _, e := svc.Bind(seed, scope).Apply(ctx, obj.ObjectCommand{ID: "x", Op: "create"}); e != nil {
		t.Fatal(e)
	}
	if e := seed.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	tx, _ := db.Begin(ctx)
	s := svc.Bind(failFieldWrite{tx}, scope)
	_, e := s.Apply(ctx, obj.ObjectCommand{ID: "x", Op: "set", Key: "k", Value: []byte("v")})
	if !errors.Is(e, context.Canceled) || !errors.Is(s.Err(), context.Canceled) || len(tx.WriteSet()) != 2 {
		t.Fatal(e, s.Err(), tx.WriteSet())
	}
	s.Close()
	tx.Rollback()
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	if r, e := svc.Bind(tx, scope).Apply(ctx, obj.ObjectCommand{ID: "x", Op: "get", Key: "k"}); e != nil || r.Exists {
		t.Fatal(r, e)
	}
}

func TestDamagedStorageIsNotMissing(t *testing.T) {
	ctx := context.Background()
	svc := NewService(OwnerPolicy{})
	scope := obj.ObjectScope{Contract: "c", Sender: "a"}
	for _, tc := range []struct {
		key, op string
		bad     []byte
	}{
		{"M", "exists", []byte{1, 0, 1}}, {"Q", "destroy", []byte{1}}, {"Hk", "get", []byte{255, 0, 0, 0, 1}}, {"Vk", "get", nil}, {slotKey(0), "destroy", []byte("wrong")},
	} {
		t.Run(tc.op+tc.key[:1], func(t *testing.T) {
			tx, _ := state.NewMemory().Begin(ctx)
			defer tx.Rollback()
			s := svc.Bind(tx, scope)
			defer s.Close()
			for _, c := range []obj.ObjectCommand{{ID: "x", Op: "create"}, {ID: "x", Op: "set", Key: "k", Value: []byte("v")}} {
				if _, e := s.Apply(ctx, c); e != nil {
					t.Fatal(e)
				}
			}
			if e := tx.Set(ctx, st.StateKey{Contract: "c", Key: objectPrefix("x") + tc.key}, tc.bad); e != nil {
				t.Fatal(e)
			}
			cmd := obj.ObjectCommand{ID: "x", Op: tc.op}
			if tc.op == "get" {
				cmd.Key = "k"
			}
			_, e := s.Apply(ctx, cmd)
			var business *protocol.ExecutionError
			if e == nil || errors.As(e, &business) || s.Err() == nil {
				t.Fatalf("corrupt record: %v", e)
			}
		})
	}
}

func TestMissingHeaderCannotDuplicateSlot(t *testing.T) {
	ctx := context.Background()
	tx, _ := state.NewMemory().Begin(ctx)
	defer tx.Rollback()
	s := NewService(OwnerPolicy{}).Bind(tx, obj.ObjectScope{Contract: "c", Sender: "a"})
	defer s.Close()
	set := obj.ObjectCommand{ID: "x", Op: "set", Key: "k", Value: []byte("old")}
	for _, cmd := range []obj.ObjectCommand{{ID: "x", Op: "create"}, set} {
		if _, e := s.Apply(ctx, cmd); e != nil {
			t.Fatal(e)
		}
	}
	if e := tx.Delete(ctx, st.StateKey{Contract: "c", Key: objectPrefix("x") + "Hk"}); e != nil {
		t.Fatal(e)
	}
	before := len(tx.WriteSet())
	if _, e := s.Apply(ctx, set); e == nil || s.Err() == nil || len(tx.WriteSet()) != before {
		t.Fatal("allocated another slot for an orphan value", e)
	}
}
