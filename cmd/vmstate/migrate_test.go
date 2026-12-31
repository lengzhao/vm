package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/state"
	plugin "github.com/lengzhao/vm/plugins/objects"
	backend "github.com/lengzhao/vm/plugins/state"
	"github.com/lengzhao/vm/statefile"
	bolt "go.etcd.io/bbolt"
)

func TestOfflineObjectMigration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	in, out, mapping := filepath.Join(dir, "source"), filepath.Join(dir, "dest"), filepath.Join(dir, "addresses")
	if err := os.WriteFile(mapping, []byte(`{"old":"new"}`), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := bolt.Open(in, 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "\xffvm/objects/v1/"
	err = db.Update(func(tx *bolt.Tx) error {
		root, e := tx.CreateBucket([]byte(statefile.RootBucket))
		if e != nil {
			return e
		}
		if e = root.Put([]byte(statefile.SchemaKey), []byte{1}); e != nil {
			return e
		}
		values, e := root.CreateBucket([]byte(statefile.ValuesBucket))
		if e != nil {
			return e
		}
		for k, v := range map[string]string{"default": "hello", prefix + "x": `{"version":1,"owner":"old","fields":{"":null,"b":"dg=="}}`, prefix + "gone": `{"version":1,"owner":"a","deleted":true}`} {
			key := append(binary.BigEndian.AppendUint64(nil, 3), "old"+k...)
			if e = values.Put(key, []byte(v)); e != nil {
				return e
			}
		}
		return root.Put([]byte("pending-batch-v1"), []byte("pending"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	args := []string{"migrate-objects", "-db", in, "-out", out, "-addresses", mapping}
	if run(ctx, args, io.Discard) == nil {
		t.Fatal("pending migration accepted")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("partial output", e)
	}
	db, err = bolt.Open(in, 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(statefile.RootBucket)).Delete([]byte("pending-batch-v1"))
	}); e != nil {
		t.Fatal(e)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, e := inspectSnapshot(ctx, in, 64); e == nil {
		t.Fatal("runtime accepted v1")
	}
	if e := run(ctx, args, io.Discard); e != nil {
		t.Fatal(e)
	}
	if e := run(ctx, args, io.Discard); e == nil {
		t.Fatal("overwrote destination")
	}
	check := []string{"check-objects", "-db", out}
	var report bytes.Buffer
	if e := run(ctx, check, &report); e != nil || report.String() != "{\"checked_objects\":2}\n" {
		t.Fatal(report.String(), e)
	}
	if run(ctx, append(check, "-out", out), io.Discard) == nil {
		t.Fatal("accepted output path")
	}
	original, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	for _, suffix := range []string{"M", "Q", "Hb", "S\x00", "Vb", "extra"} {
		path := filepath.Join(dir, "bad")
		if e = os.WriteFile(path, original, 0600); e != nil {
			t.Fatal(e)
		}
		corrupt, e := bolt.Open(path, 0600, nil)
		if e != nil {
			t.Fatal(e)
		}
		e = corrupt.Update(func(tx *bolt.Tx) error {
			bucket := tx.Bucket([]byte(statefile.RootBucket)).Bucket([]byte(statefile.ValuesBucket))
			key := append(binary.BigEndian.AppendUint64(nil, 3), "new\xffvm/objects/v2/\x01x"+suffix...)
			if suffix == "extra" {
				return bucket.Put(key, []byte("x"))
			}
			if bucket.Get(key) == nil {
				return os.ErrNotExist
			}
			return bucket.Delete(key)
		})
		if closeErr := corrupt.Close(); e != nil || closeErr != nil {
			t.Fatal(suffix, e, closeErr)
		}
		before, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = run(ctx, []string{"check-objects", "-db", path}, io.Discard); e == nil {
			t.Fatal("accepted corruption", suffix)
		}
		after, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(before, after) {
			t.Fatal("changed file", e)
		}
	}
	b, e := backend.NewBolt(backend.BoltConfig{Path: out})
	if e != nil {
		t.Fatal(e)
	}
	if e = b.Prepare(ctx); e != nil {
		t.Fatal(e)
	}
	defer b.Close(ctx)
	tx, e := b.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if v, ok, e := tx.Get(ctx, state.StateKey{Contract: "new", Key: "default"}); e != nil || !ok || string(v) != "hello" {
		t.Fatal(v, e)
	}
	s := plugin.NewService(plugin.OwnerPolicy{}).Bind(tx, objects.ObjectScope{Contract: "new", Sender: "new"})
	defer s.Close()
	if r, e := s.Apply(ctx, objects.ObjectCommand{ID: "x", Op: "owner"}); e != nil || r.Owner != "new" {
		t.Fatal(r, e)
	}
	for name, want := range map[string]string{"": "", "b": "v"} {
		if r, e := s.Apply(ctx, objects.ObjectCommand{ID: "x", Op: "get", Key: name}); e != nil || !r.Exists || string(r.Value) != want {
			t.Fatal(r, e)
		}
	}
	if _, e := s.Apply(ctx, objects.ObjectCommand{ID: "gone", Op: "create"}); e == nil {
		t.Fatal("lost tombstone")
	}
}

func TestMigrationAddressCollisions(t *testing.T) {
	for _, bad := range []string{`{"a":"b","a":"c"}`, `{"a":"c","b":"c"}`, `{"a":"c"}{}`, `{"a":""}`, `{"a":3}`} {
		if _, e := parseAddresses([]byte(bad)); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	m, e := parseAddresses([]byte(`{"a":"c"}`))
	if e != nil {
		t.Fatal(e)
	}
	if e = importObject(context.Background(), nil, "c", "x", []byte(`{"version":1,"owner":"c"}`), m); e == nil {
		t.Fatal("unmapped account became contract owner")
	}
}
