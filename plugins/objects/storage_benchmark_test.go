package objects

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	obj "github.com/lengzhao/vm/cap/objects"
	st "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/state"
)

// Measure the hot transaction path separately from disk commit latency.
func BenchmarkObjectStorage(b *testing.B) {
	ctx := context.Background()
	for _, backend := range []string{"memory", "mvcc", "bbolt"} {
		b.Run(backend, func(b *testing.B) {
			var db st.StateStore
			switch backend {
			case "memory":
				db = state.NewMemory()
			case "mvcc":
				db = state.NewMVCCStore()
			case "bbolt":
				bolt, e := state.NewBolt(state.BoltConfig{Path: filepath.Join(b.TempDir(), "bench.db")})
				if e != nil {
					b.Fatal(e)
				}
				if e = bolt.Prepare(ctx); e != nil {
					b.Fatal(e)
				}
				defer bolt.Close(ctx)
				db = bolt
			}
			for _, size := range []struct{ fields, bytes int }{{0, 0}, {1, 0}, {1, 32}, {16, 256}, {16, 4096}, {1, 65536}, {128, 8189}} {
				b.Run(fmt.Sprintf("n%d_bytes%d", size.fields, size.bytes), func(b *testing.B) {
					tx, e := db.Begin(ctx)
					if e != nil {
						b.Fatal(e)
					}
					defer tx.Rollback()
					svc := NewService(OwnerPolicy{})
					scope := obj.ObjectScope{Contract: "c", Sender: "a"}
					s := svc.Bind(tx, scope)
					id := b.Name()
					if _, e = s.Apply(ctx, obj.ObjectCommand{Op: "create", ID: id}); e != nil {
						b.Fatal(e)
					}
					value := make([]byte, size.bytes)
					for i := 0; i < size.fields; i++ {
						if _, e = s.Apply(ctx, obj.ObjectCommand{Op: "set", ID: id, Key: fmt.Sprint(i), Value: value}); e != nil {
							b.Fatal(e)
						}
					}
					if e = tx.Commit(ctx); e != nil {
						b.Fatal(e)
					}
					for _, op := range []string{"exists", "owner", "get", "set", "destroy"} {
						b.Run(op, func(b *testing.B) {
							cmd := obj.ObjectCommand{Op: op, ID: id}
							if op == "get" || op == "set" {
								cmd.Key = "0"
							}
							if op == "set" {
								cmd.Value = value
							}
							b.ReportAllocs()
							for b.Loop() {
								snapshot, e := db.Begin(ctx)
								if e != nil {
									b.Fatal(e)
								}
								session := svc.Bind(snapshot, scope)
								_, e = session.Apply(ctx, cmd)
								session.Close()
								snapshot.Rollback()
								if e != nil {
									b.Fatal(e)
								}
							}
						})
					}
				})
			}
		})
	}
}
