package objects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/defaultobject"
	"github.com/lengzhao/vm/plugins/state"
)

func TestOwnershipLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	svc := NewService(OwnerPolicy{})
	apply := func(contract, sender string, cmd capobjects.ObjectCommand, wantErr bool) capobjects.ObjectReply {
		t.Helper()
		tx, _ := db.Begin(ctx)
		defer tx.Rollback()
		s := svc.Bind(tx, capobjects.ObjectScope{Contract: caphost.Address(contract), Sender: caphost.Address(sender)})
		r, e := s.Apply(ctx, cmd)
		if (e != nil) != wantErr {
			t.Fatalf("%+v: %v", cmd, e)
		}
		if wantErr {
			if s.Err() == nil {
				t.Fatal("failure not latched")
			}
			return r
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		return r
	}
	apply("a", "alice", capobjects.ObjectCommand{ID: "x", Op: "create"}, false)
	apply("a", "alice", capobjects.ObjectCommand{ID: "x", Op: "set", Key: "k", Value: []byte("v")}, false)
	if r := apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "get", Key: "k"}, false); !r.Exists || string(r.Value) != "v" {
		t.Fatal(r)
	}
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "set", Key: "k"}, true)
	apply("b", "alice", capobjects.ObjectCommand{ID: "x", Op: "get", Key: "k"}, true)
	apply("a", "alice", capobjects.ObjectCommand{ID: "x", Op: "transfer", Owner: "bob"}, false)
	apply("a", "alice", capobjects.ObjectCommand{ID: "x", Op: "delete", Key: "k"}, true)
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "delete", Key: "k"}, false)
	if r := apply("a", "alice", capobjects.ObjectCommand{ID: "x", Op: "owner"}, false); r.Owner != "bob" {
		t.Fatal(r)
	}
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "transfer", Owner: "a"}, false)
	apply("a", "charlie", capobjects.ObjectCommand{ID: "x", Op: "set", Key: "k"}, false)
	apply("a", "charlie", capobjects.ObjectCommand{ID: "x", Op: "transfer", Owner: "bob"}, false)
	apply("a", "charlie", capobjects.ObjectCommand{ID: "x", Op: "destroy"}, true)
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "destroy"}, false)
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "create"}, true)
	apply("a", "bob", capobjects.ObjectCommand{ID: "x", Op: "owner"}, true)
}

func TestObjectConflictRollbackAndDefaultNamespace(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	svc := NewService(OwnerPolicy{})
	scope := capobjects.ObjectScope{Contract: "a", Sender: "alice"}
	tx, _ := db.Begin(ctx)
	s := svc.Bind(tx, scope)
	if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); e != nil {
		t.Fatal(e)
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	a, _ := db.Begin(ctx)
	b, _ := db.Begin(ctx)
	defer a.Rollback()
	defer b.Rollback()
	for _, tx := range []capstate.StateTransaction{a, b} {
		if _, e := svc.Bind(tx, scope).Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "transfer", Owner: "bob"}); e != nil {
			t.Fatal(e)
		}
	}
	if e := a.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e := b.Commit(ctx); !errors.Is(e, capstate.ErrStateConflict) {
		t.Fatal(e)
	}
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	s = svc.Bind(tx, capobjects.ObjectScope{Contract: "a", Sender: "bob"})
	if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "set", Key: "", Value: []byte("secret")}); e != nil {
		t.Fatal(e)
	}
	for _, w := range tx.WriteSet() {
		if _, e := defaultobject.Bind(tx, "a", nil).Apply(ctx, capobjects.ObjectCommand{Op: "set", Key: w.Key.Key, Value: []byte("overwrite")}); e == nil {
			t.Fatal("default object reached reserved key")
		}
	}
	tx.Rollback()
	tx, _ = db.Begin(ctx)
	defer tx.Rollback()
	r, e := svc.Bind(tx, scope).Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "get", Key: ""})
	if e != nil || r.Exists {
		t.Fatal(r, e)
	}
}

func TestObjectValidationCancellationAndCopies(t *testing.T) {
	ctx := context.Background()
	db := state.NewMVCCStore()
	svc := NewService(OwnerPolicy{})
	scope := capobjects.ObjectScope{Contract: "a", Sender: "alice"}
	for _, cmd := range []capobjects.ObjectCommand{{ID: "", Op: "create"}, {ID: strings.Repeat("x", 129), Op: "create"}, {ID: "x", Op: "create", Owner: "other"}, {ID: "x", Op: "unknown"}} {
		tx, _ := db.Begin(ctx)
		s := svc.Bind(tx, scope)
		if _, e := s.Apply(ctx, cmd); e == nil {
			t.Fatal(cmd)
		}
		tx.Rollback()
	}
	tx, _ := db.Begin(ctx)
	defer tx.Rollback()
	s := svc.Bind(tx, scope)
	if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); e != nil {
		t.Fatal(e)
	}
	v := []byte("value")
	if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "set", Value: v}); e != nil {
		t.Fatal(e)
	}
	v[0] = 'X'
	r, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "get"})
	if e != nil || string(r.Value) != "value" {
		t.Fatal(r, e)
	}
	r.Value[0] = 'X'
	r, e = s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "get"})
	if e != nil || string(r.Value) != "value" {
		t.Fatal(r, e)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.Apply(canceled, capobjects.ObjectCommand{ID: "x", Op: "owner"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e = s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "owner"}); !errors.Is(e, context.Canceled) {
		t.Fatal("unlatched cancel", e)
	}
}

func TestObjectLimitsCloseAndCorruption(t *testing.T) {
	ctx := context.Background()
	svc := NewService(OwnerPolicy{})
	scope := capobjects.ObjectScope{Contract: "a", Sender: "alice"}
	t.Run("fields", func(t *testing.T) {
		db := state.NewMVCCStore()
		tx, _ := db.Begin(ctx)
		defer tx.Rollback()
		s := svc.Bind(tx, scope)
		s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"})
		for i := 0; i < MaxFields; i++ {
			if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "set", Key: fmt.Sprint(i)}); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "set", Key: "overflow"}); e == nil {
			t.Fatal("field quota ignored")
		}
	})
	t.Run("bytes", func(t *testing.T) {
		db := state.NewMVCCStore()
		tx, _ := db.Begin(ctx)
		defer tx.Rollback()
		s := svc.Bind(tx, scope)
		s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"})
		hit := false
		for i := 0; i < MaxFields; i++ {
			if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "set", Key: fmt.Sprint(i), Value: make([]byte, caphost.MaxObjectValueBytes)}); e != nil {
				hit = true
				break
			}
		}
		if !hit {
			t.Fatal("record quota ignored")
		}
	})
	t.Run("closed", func(t *testing.T) {
		tx, _ := state.NewMVCCStore().Begin(ctx)
		defer tx.Rollback()
		s := svc.Bind(tx, scope)
		s.Close()
		if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); e == nil {
			t.Fatal("closed frame retained authority")
		}
	})
	t.Run("corruption", func(t *testing.T) {
		tx, _ := state.NewMVCCStore().Begin(ctx)
		defer tx.Rollback()
		tx.Set(ctx, capstate.StateKey{Contract: "a", Key: objectPrefix("x") + "M"}, []byte(`{"version":99}`))
		s := svc.Bind(tx, scope)
		_, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "get"})
		var business *capprotocol.ExecutionError
		if e == nil || errors.As(e, &business) {
			t.Fatal("corruption must be infrastructure failure", e)
		}
	})
	t.Run("missing-sender", func(t *testing.T) {
		tx, _ := state.NewMVCCStore().Begin(ctx)
		defer tx.Rollback()
		s := svc.Bind(tx, capobjects.ObjectScope{Contract: "a"})
		if _, e := s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); e == nil {
			t.Fatal("anonymous creator")
		}
	})
}

func TestFrameSessionExistsFailure(t *testing.T) {
	ctx := context.Background()
	tx, _ := state.NewMemory().Begin(ctx)
	defer tx.Rollback()
	scope := capobjects.ObjectScope{Contract: "a", Sender: "alice"}
	svc := NewService(OwnerPolicy{})
	named := svc.Bind(tx, scope)
	frame := defaultobject.Bind(tx, scope.Contract, named)
	check := capobjects.ObjectCommand{ID: "x", Op: "exists"}
	if r, err := frame.Apply(ctx, check); err != nil || r.Exists {
		t.Fatal(r, err)
	}
	if _, err := frame.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); err != nil {
		t.Fatal(err)
	}
	if r, err := frame.Apply(ctx, check); err != nil || !r.Exists {
		t.Fatal(r, err)
	}
	frame.Close()
	if err := tx.Set(ctx, capstate.StateKey{Contract: "a", Key: objectPrefix("x") + "M"}, []byte("malformed")); err != nil {
		t.Fatal(err)
	}
	frame = defaultobject.Bind(tx, scope.Contract, svc.Bind(tx, scope))
	defer frame.Close()
	if _, err := frame.Apply(ctx, check); err == nil || frame.Err() == nil {
		t.Fatal("invalid record treated as missing")
	}
	if _, err := frame.Apply(ctx, capobjects.ObjectCommand{Op: "exists"}); err == nil {
		t.Fatal("error not latched across object types")
	}
}

func TestFrameCloseRevokesEachObjectPath(t *testing.T) {
	for _, path := range []string{"default", "named", "underlying"} {
		t.Run(path, func(t *testing.T) {
			ctx := context.Background()
			tx, _ := state.NewMemory().Begin(ctx)
			defer tx.Rollback()
			scope := capobjects.ObjectScope{Contract: "a", Sender: "alice"}
			named := NewService(OwnerPolicy{}).Bind(tx, scope)
			frame := defaultobject.Bind(tx, scope.Contract, named)
			target := frame
			cmd := capobjects.ObjectCommand{Op: "exists"}
			if path != "default" {
				cmd.ID = "x"
			}
			if path == "underlying" {
				target = named
			}
			if _, err := target.Apply(ctx, cmd); err != nil {
				t.Fatal(err)
			}
			frame.Close()
			if target.Err() != nil {
				t.Fatal("unexpected error before first post-close operation", target.Err())
			}
			if _, err := target.Apply(ctx, cmd); err == nil {
				t.Fatal("closed session accepted operation")
			}
		})
	}
}
