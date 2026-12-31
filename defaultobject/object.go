// Package defaultobject binds one frame's default fields and optional named objects.
package defaultobject

import (
	"context"
	"fmt"
	"sync"
	"unicode/utf8"

	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
)

type session struct {
	tx      capstate.ReadWriter
	address caphost.Address
	named   capobjects.ObjectSession
	mu      sync.Mutex
	err     error
	closed  bool
}

// Bind owns the named session until Close. Neither session owns the transaction.
func Bind(tx capstate.ReadWriter, address caphost.Address, named capobjects.ObjectSession) capobjects.ObjectSession {
	return &session{tx: tx, address: address, named: named}
}
func (s *session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil && s.named != nil {
		return s.named.Err()
	}
	return s.err
}
func (s *session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.named != nil {
		s.named.Close()
	}
}
func (s *session) Apply(ctx context.Context, c capobjects.ObjectCommand) (r capobjects.ObjectReply, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if s.err == nil && err != nil {
			s.err = err
		}
	}()
	if s.err != nil {
		return r, s.err
	}
	if s.closed {
		return r, fmt.Errorf("object frame closed")
	}
	if err = ctx.Err(); err != nil {
		return
	}
	if c.ID != "" {
		if s.named == nil {
			return r, fmt.Errorf("named objects unavailable")
		}
		return s.named.Apply(ctx, c)
	}
	if !utf8.ValidString(c.Key) || len(c.Key) > caphost.MaxObjectKeyBytes {
		return r, fmt.Errorf("invalid object field name")
	}
	if c.Owner != "" || c.Op == "create" || c.Op == "transfer" || c.Op == "destroy" {
		return r, &capprotocol.ExecutionError{Code: capprotocol.CodeInvalidResponse, Message: "owned object ID required"}
	}
	if (c.Op != "set" && len(c.Value) > 0) || ((c.Op == "owner" || c.Op == "exists") && c.Key != "") {
		return r, fmt.Errorf("invalid default object arguments")
	}
	key := capstate.StateKey{Contract: s.address, Key: c.Key}
	switch c.Op {
	case "exists":
		r.Exists = true
	case "owner":
		r.Owner = s.address
	case "get":
		r.Value, r.Exists, err = s.tx.Get(ctx, key)
		if err == nil && len(r.Value) > caphost.MaxObjectValueBytes {
			return capobjects.ObjectReply{}, fmt.Errorf("object value exceeds 64 KiB")
		}
		if err == nil {
			err = c.Charge(capprotocol.ReadExtra(len(r.Value)))
		}
	case "set":
		if len(c.Value) > caphost.MaxObjectValueBytes {
			return r, fmt.Errorf("object value exceeds 64 KiB")
		}
		err = s.tx.Set(ctx, key, c.Value)
	case "delete":
		err = s.tx.Delete(ctx, key)
	default:
		return r, fmt.Errorf("invalid default object operation")
	}
	return
}
