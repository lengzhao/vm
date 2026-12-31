package objects

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/lengzhao/vm/cap/host"
)

// Audit validates the complete set of reserved records for one object.
// The maintenance caller supplies ordered keys from a single consistent view.
type Audit struct {
	id      string
	records map[string][]byte
}

// SplitKey decodes a reserved state key. Ordinary UTF-8 fields have no object ID.
func SplitKey(key string) (id, suffix string, err error) {
	if utf8.ValidString(key) {
		return "", "", nil
	}
	raw, ok := strings.CutPrefix(key, keyPrefix)
	if !ok || len(raw) < 2 {
		return "", "", fmt.Errorf("invalid reserved object key")
	}
	n := int(raw[0])
	if n == 0 || n > 128 || len(raw) < n+2 || !utf8.ValidString(raw[1:n+1]) {
		return "", "", fmt.Errorf("invalid object ID encoding")
	}
	return raw[1 : n+1], raw[n+1:], nil
}

// Add borrows data only for the duration of the current read transaction.
func (a *Audit) Add(id, suffix string, data []byte) error {
	if a.records == nil {
		a.id = id
		a.records = make(map[string][]byte)
	}
	if id != a.id || len(a.records) >= 2+3*MaxFields || len(suffix) > 1+host.MaxObjectKeyBytes || len(data) > host.MaxObjectValueBytes {
		return fmt.Errorf("invalid object record bounds")
	}
	if _, found := a.records[suffix]; found {
		return fmt.Errorf("duplicate record")
	}
	a.records[suffix] = data
	return nil
}

// Check validates both directions by accounting for every record, including
// unexpected slots, orphan values, and leftovers behind a tombstone.
func (a *Audit) Check() error {
	m, ok := a.records["M"]
	if !ok {
		return fmt.Errorf("missing metadata")
	}
	_, live, e := decodeMetadata(m, true)
	if e != nil {
		return e
	}
	if !live {
		if len(a.records) != 1 {
			return fmt.Errorf("tombstone has residual records")
		}
		return nil
	}
	b, ok := a.records["Q"]
	q, e := decodeQuota(b, ok)
	if e != nil {
		return e
	}
	for i := byte(0); i < MaxFields; i++ {
		if !q.has(i) {
			continue
		}
		raw, found := a.records[slotKey(i)]
		if !found || len(raw) > host.MaxObjectKeyBytes || !utf8.Valid(raw) {
			return fmt.Errorf("invalid slot %d", i)
		}
		name := string(raw)
		h, _, err := decodeHeader(a.records["H"+name])
		if err != nil || h.slot != i {
			return fmt.Errorf("missing or inconsistent header at slot %d", i)
		}
		value, found := a.records["V"+name]
		if !found || len(value) != h.size {
			return fmt.Errorf("missing or inconsistent value at slot %d", i)
		}
		q.names -= len(name)
		q.values -= h.size
	}
	if q.names != 0 || q.values != 0 {
		return fmt.Errorf("quota totals do not match fields")
	}
	if len(a.records) != 2+3*q.count() {
		return fmt.Errorf("orphan or unknown object record")
	}
	return nil
}
