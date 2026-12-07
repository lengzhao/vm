package state

import (
	"fmt"
	"testing"

	capstate "github.com/lengzhao/vm/cap/state"
)

func TestManyKeySnapshotIsolation(t *testing.T) {
	for _, f := range []struct {
		name string
		new  func() capstate.StateStore
	}{
		{"memory", func() capstate.StateStore { return NewMemory() }},
		{"mvcc", func() capstate.StateStore { return NewMVCCStore() }},
	} {
		t.Run(f.name, func(t *testing.T) {
			s := f.new()
			tx := begin(t, s)
			for i := range 2048 {
				set(t, tx, capstate.StateKey{Contract: "contract", Key: fmt.Sprint(i)}, []byte("old"))
			}
			commit(t, tx)
			old := begin(t, s)
			tx = begin(t, s)
			for i := range 2048 {
				k := capstate.StateKey{Contract: "contract", Key: fmt.Sprint(i)}
				if i%2 == 0 {
					if err := tx.Delete(bg, k); err != nil {
						t.Fatal(err)
					}
				} else {
					set(t, tx, k, []byte("new"))
				}
			}
			commit(t, tx)
			current := begin(t, s)
			for i := range 2048 {
				k := capstate.StateKey{Contract: "contract", Key: fmt.Sprint(i)}
				get(t, old, k, "old", true)
				if i%2 == 0 {
					get(t, current, k, "", false)
				} else {
					get(t, current, k, "new", true)
				}
			}
		})
	}
}
