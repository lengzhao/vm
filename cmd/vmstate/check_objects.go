package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/lengzhao/vm/plugins/objects"
	"github.com/lengzhao/vm/statefile"
	bolt "go.etcd.io/bbolt"
)

// Length-prefixed contract and ID bytes make each object contiguous in bbolt.
func checkObjects(ctx context.Context, db *bolt.DB, out io.Writer) error {
	count := 0
	err := db.View(func(tx *bolt.Tx) error {
		if e := statefile.ValidateSchema(tx); e != nil {
			return e
		}
		var current objects.Audit
		var contract, id string
		finish := func() error {
			if id == "" {
				return nil
			}
			if e := current.Check(); e != nil {
				return fmt.Errorf("contract %q object %q: %w", contract, id, e)
			}
			count++
			return nil
		}
		bucket := tx.Bucket([]byte(statefile.RootBucket)).Bucket([]byte(statefile.ValuesBucket))
		err := bucket.ForEach(func(k, v []byte) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if v == nil || len(k) < 8 || binary.BigEndian.Uint64(k) > uint64(len(k)-8) {
				return fmt.Errorf("invalid state key")
			}
			end := 8 + int(binary.BigEndian.Uint64(k))
			next := string(k[8:end])
			object, suffix, e := objects.SplitKey(string(k[end:]))
			if e != nil {
				return fmt.Errorf("contract %q: %w", next, e)
			}
			if object == "" {
				return nil
			}
			if next != contract || object != id {
				if e := finish(); e != nil {
					return e
				}
				current = objects.Audit{}
				contract, id = next, object
			}
			if e = current.Add(id, suffix, v); e != nil {
				return fmt.Errorf("contract %q object %q: %w", contract, id, e)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return finish()
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(map[string]int{"checked_objects": count})
}
