package objects

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"unicode/utf8"

	"github.com/lengzhao/vm/cap/host"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/cap/state"
)

// Length framing keeps IDs containing NUL or tag bytes disjoint.
func objectPrefix(id string) string { return keyPrefix + string([]byte{byte(len(id))}) + id }

type objectKeys struct {
	tx       state.ReadWriter
	contract host.Address
	prefix   string
}

func (o objectKeys) key(s string) state.StateKey {
	return state.StateKey{Contract: o.contract, Key: o.prefix + s}
}
func (o objectKeys) read(ctx context.Context, k string) ([]byte, bool, error) {
	return o.tx.Get(ctx, o.key(k))
}
func (o objectKeys) write(ctx context.Context, k string, v []byte) error {
	return o.tx.Set(ctx, o.key(k), v)
}
func (o objectKeys) writeOwner(ctx context.Context, a host.Address) error {
	raw := binary.BigEndian.AppendUint16([]byte{1}, uint16(len(a)))
	return o.write(ctx, "M", append(raw, a...))
}
func slotKey(i byte) string { return string([]byte{'S', i}) }

// Q stores a little-bit-first occupancy bitmap and two big-endian totals.
type quota struct {
	used          [16]byte
	names, values int
}

func (q *quota) has(i byte) bool { return q.used[i/8]&(1<<(i%8)) != 0 }
func (q *quota) count() int {
	n := 0
	for _, b := range q.used {
		n += bits.OnesCount8(b)
	}
	return n
}
func (q *quota) allocate() (byte, error) {
	for i := byte(0); i < MaxFields; i++ {
		if !q.has(i) {
			q.used[i/8] |= 1 << (i % 8)
			return i, nil
		}
	}
	return 0, objectError("object field limit exceeded")
}
func (o objectKeys) quota(ctx context.Context) (q quota, err error) {
	b, ok, e := o.read(ctx, "Q")
	if e != nil {
		return q, e
	}
	return decodeQuota(b, ok)
}
func decodeQuota(b []byte, ok bool) (q quota, err error) {
	if !ok || len(b) != 24 {
		return q, fmt.Errorf("invalid object quota")
	}
	copy(q.used[:], b[:16])
	names, values := binary.BigEndian.Uint32(b[16:]), binary.BigEndian.Uint32(b[20:])
	n := uint32(q.count())
	if names > n*host.MaxObjectKeyBytes || values > n*host.MaxObjectValueBytes || names+values > MaxObjectBytes {
		return q, fmt.Errorf("invalid object totals")
	}
	q.names, q.values = int(names), int(values)
	return q, nil
}
func (o objectKeys) save(ctx context.Context, q quota) error {
	b := binary.BigEndian.AppendUint32(q.used[:], uint32(q.names))
	return o.write(ctx, "Q", binary.BigEndian.AppendUint32(b, uint32(q.values)))
}

type header struct {
	slot byte
	size int
}

func (o objectKeys) header(ctx context.Context, name string) (header, bool, error) {
	b, ok, e := o.read(ctx, "H"+name)
	if e != nil || !ok {
		return header{}, false, e
	}
	return decodeHeader(b)
}
func decodeHeader(b []byte) (header, bool, error) {
	if len(b) != 5 || b[0] >= MaxFields || binary.BigEndian.Uint32(b[1:]) > host.MaxObjectValueBytes {
		return header{}, false, fmt.Errorf("invalid field header")
	}
	return header{b[0], int(binary.BigEndian.Uint32(b[1:]))}, true, nil
}
func (o objectKeys) remove(ctx context.Context, name string, slot byte) error {
	for _, k := range []string{"H" + name, slotKey(slot), "V" + name} {
		if e := o.tx.Delete(ctx, o.key(k)); e != nil {
			return e
		}
	}
	return nil
}

func (o objectKeys) field(ctx context.Context, c objects.ObjectCommand) (r objects.ObjectReply, err error) {
	name := c.Key
	h, found, e := o.header(ctx, name)
	if e != nil {
		return r, e
	}
	if c.Op == "get" {
		if !found {
			return r, nil
		}
		if e = c.Charge(protocol.ReadExtra(h.size)); e != nil {
			return r, e
		}
		v, ok, e := o.read(ctx, "V"+name)
		if e != nil {
			return r, e
		}
		if !ok || len(v) != h.size {
			return r, fmt.Errorf("invalid field value")
		}
		return objects.ObjectReply{Value: v, Exists: true}, nil
	}
	if c.Op == "delete" && !found {
		return r, nil
	}
	// Equal-size overwrites never touch the shared quota.
	if c.Op == "set" && found && h.size == len(c.Value) {
		return r, o.write(ctx, "V"+name, c.Value)
	}
	q, e := o.quota(ctx)
	if e != nil {
		return r, e
	}
	if found && (!q.has(h.slot) || q.values < h.size || q.names < len(name)) {
		return r, fmt.Errorf("inconsistent field quota")
	}
	q.values -= h.size
	if c.Op == "delete" {
		b, ok, e := o.read(ctx, slotKey(h.slot))
		if e != nil {
			return r, e
		}
		if !ok || string(b) != name {
			return r, fmt.Errorf("inconsistent field slot")
		}
		if e = c.Charge(protocol.GasFieldRemove); e != nil {
			return r, e
		}
		q.names -= len(name)
		q.used[h.slot/8] &^= 1 << (h.slot % 8)
		if e = o.remove(ctx, name, h.slot); e != nil {
			return r, e
		}
		return r, o.save(ctx, q)
	}
	fee := protocol.GasFieldResize
	if !found {
		// A present V with no H is corruption, not an insertion. Checking
		// the candidate key keeps ordinary reads independent of field count.
		if _, exists, err := o.read(ctx, "V"+name); err != nil {
			return r, err
		} else if exists {
			return r, fmt.Errorf("field value has no header")
		}
		fee = protocol.GasFieldInsert
		h.slot, e = q.allocate()
		if e != nil {
			return r, e
		}
		if _, ok, e := o.read(ctx, slotKey(h.slot)); e != nil {
			return r, e
		} else if ok {
			return r, fmt.Errorf("occupied field slot")
		}
		q.names += len(name)
	}
	q.values += len(c.Value)
	if q.names+q.values > MaxObjectBytes {
		return r, objectError("object byte limit exceeded")
	}
	if e = c.Charge(fee); e != nil {
		return r, e
	}
	if !found {
		if e = o.write(ctx, slotKey(h.slot), []byte(name)); e != nil {
			return r, e
		}
	}
	if e = o.write(ctx, "H"+name, binary.BigEndian.AppendUint32([]byte{h.slot}, uint32(len(c.Value)))); e != nil {
		return r, e
	}
	if e = o.write(ctx, "V"+name, c.Value); e != nil {
		return r, e
	}
	return r, o.save(ctx, q)
}

func (o objectKeys) destroy(ctx context.Context, c objects.ObjectCommand) error {
	q, e := o.quota(ctx)
	if e != nil {
		return e
	}
	if e = c.Charge(protocol.DestroyExtra(q.count(), q.names, q.values)); e != nil {
		return e
	}
	var names [MaxFields]string
	for i := byte(0); i < MaxFields; i++ {
		if !q.has(i) {
			continue
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		b, ok, e := o.read(ctx, slotKey(i))
		if e != nil {
			return e
		}
		if !ok || len(b) > host.MaxObjectKeyBytes || !utf8.Valid(b) {
			return fmt.Errorf("invalid field slot")
		}
		names[i] = string(b)
		h, ok, e := o.header(ctx, names[i])
		if e != nil {
			return e
		}
		if !ok || h.slot != i {
			return fmt.Errorf("inconsistent field directory")
		}
		q.names -= len(b)
		q.values -= h.size
	}
	if q.names != 0 || q.values != 0 {
		return fmt.Errorf("inconsistent object totals")
	}
	for i, name := range names {
		if q.has(byte(i)) {
			if e = ctx.Err(); e != nil {
				return e
			}
			if e = o.remove(ctx, name, byte(i)); e != nil {
				return e
			}
		}
	}
	if e = o.tx.Delete(ctx, o.key("Q")); e != nil {
		return e
	}
	return o.write(ctx, "M", []byte{2})
}
