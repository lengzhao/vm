package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/lengzhao/vm/cap/host"
	obj "github.com/lengzhao/vm/cap/objects"
	st "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/objects"
	"github.com/lengzhao/vm/plugins/state"
	"github.com/lengzhao/vm/statefile"
	bolt "go.etcd.io/bbolt"
)

// This decoder is offline only. Accept exactly the canonical v1 representation
// emitted by the previous VM, including the distinction between nil and empty.
type oldRecord struct {
	Version int               `json:"version"`
	Owner   host.Address      `json:"owner"`
	Deleted bool              `json:"deleted,omitempty"`
	Fields  map[string][]byte `json:"fields,omitempty"`
}

type addressMap struct {
	targets map[host.Address]host.Address
	used    map[host.Address]bool
}

// A map unmarshal would silently prefer the last duplicate source address.
func parseAddresses(data []byte) (addressMap, error) {
	m := addressMap{targets: map[host.Address]host.Address{}, used: map[host.Address]bool{}}
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, e := dec.Token(); !utf8.Valid(data) || e != nil || token != json.Delim('{') {
		return m, fmt.Errorf("expected a JSON object of address mappings")
	}
	for dec.More() {
		key, e := dec.Token()
		if e != nil {
			return m, e
		}
		name, ok := key.(string)
		from := host.Address(name)
		var to host.Address
		if !ok || from == "" || m.targets[from] != "" || dec.Decode(&to) != nil || to == "" || len(to) > 256 || m.used[to] {
			return m, fmt.Errorf("invalid or duplicate mapping at %q", from)
		}
		m.targets[from] = to
		m.used[to] = true
	}
	if t, e := dec.Token(); e != nil || t != json.Delim('}') {
		return m, fmt.Errorf("incomplete address mapping")
	}
	if _, e := dec.Token(); e != io.EOF {
		return m, fmt.Errorf("trailing address data")
	}
	return m, nil
}

func migrateObjects(ctx context.Context, source *bolt.DB, mapping, dest string, limit int) (err error) {
	data, err := os.ReadFile(mapping)
	if err != nil {
		return err
	}
	addresses, err := parseAddresses(data)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".object-migration-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	db, err := state.NewBolt(state.BoltConfig{Path: filepath.Join(dir, "new.db"), MaxBatchReceiptMB: limit})
	if err != nil {
		return err
	}
	if err = db.Prepare(ctx); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close(context.Background())) }()
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = source.View(func(old *bolt.Tx) error {
		root := old.Bucket([]byte(statefile.RootBucket))
		if root == nil || !bytes.Equal(root.Get([]byte(statefile.SchemaKey)), []byte{1}) || root.Bucket([]byte(statefile.ValuesBucket)) == nil {
			return fmt.Errorf("expected schema 1 source")
		}
		if root.Get([]byte("pending-batch-v1")) != nil {
			return fmt.Errorf("complete pending batch before migration")
		}
		return root.Bucket([]byte(statefile.ValuesBucket)).ForEach(func(k, v []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if v == nil || len(k) < 8 || binary.BigEndian.Uint64(k) > uint64(len(k)-8) {
				return fmt.Errorf("invalid source key")
			}
			end := 8 + int(binary.BigEndian.Uint64(k))
			from := host.Address(k[8:end])
			contract, ok := addresses.targets[from]
			if !ok {
				return fmt.Errorf("missing address mapping for %q", from)
			}
			key := string(k[end:])
			if utf8.ValidString(key) {
				return tx.Set(ctx, st.StateKey{Contract: contract, Key: key}, v)
			}
			const prefix = "\xffvm/objects/v1/"
			if !strings.HasPrefix(key, prefix) {
				return fmt.Errorf("unexpected reserved namespace")
			}
			return importObject(ctx, tx, contract, strings.TrimPrefix(key, prefix), v, addresses)
		})
	})
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return writeSnapshot(ctx, db, dest, limit)
}

func importObject(ctx context.Context, tx st.ReadWriter, contract host.Address, id string, v []byte, addresses addressMap) error {
	var r oldRecord
	if len(v) > 1<<20 || json.Unmarshal(v, &r) != nil || r.Version != 1 || r.Owner == "" || len(r.Owner) > 256 || r.Deleted && len(r.Fields) != 0 {
		return fmt.Errorf("invalid v1 record %q", id)
	}
	canonical, err := json.Marshal(r)
	if err != nil || !bytes.Equal(v, canonical) {
		return fmt.Errorf("noncanonical v1 record %q", id)
	}
	if to, ok := addresses.targets[r.Owner]; ok {
		r.Owner = to
	} else if addresses.used[r.Owner] && !r.Deleted {
		return fmt.Errorf("unmapped owner %q collides with new contract address", r.Owner)
	}
	s := objects.NewService(objects.OwnerPolicy{}).Bind(tx, obj.ObjectScope{Contract: contract, Sender: r.Owner})
	defer s.Close()
	apply := func(op, key string, value []byte) (obj.ObjectReply, error) {
		return s.Apply(ctx, obj.ObjectCommand{Op: op, ID: id, Key: key, Value: value})
	}
	if _, err = apply("create", "", nil); err != nil {
		return err
	}
	if r.Deleted {
		_, err = apply("destroy", "", nil)
		return err
	}
	names := make([]string, 0, len(r.Fields))
	for name := range r.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, err = apply("set", name, r.Fields[name]); err != nil {
			return err
		}
		got, e := apply("get", name, nil)
		if e != nil {
			return e
		}
		if !got.Exists || !bytes.Equal(r.Fields[name], got.Value) {
			return fmt.Errorf("field verification failed for %q", id)
		}
	}
	return nil
}
