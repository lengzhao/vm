// Package objects implements transaction-bound, contract-scoped owned objects.
package objects

import (
	"context"
	"encoding/binary"
	"fmt"
	"sync"
	"unicode/utf8"

	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
)

const MaxObjectBytes = 1 << 20
const MaxFields = 128

// Reserved keys are unreachable through the default object's UTF-8 field API.
const keyPrefix = "\xffvm/objects/v2/"

func objectError(message string) error {
	return &capprotocol.ExecutionError{Code: capobjects.CodeObjectFailure, Message: message}
}

type OwnerPolicy struct{}

func (OwnerPolicy) Authorize(ctx context.Context, s capobjects.ObjectScope, owner caphost.Address, op string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if s.Contract == "" {
		return objectError("object contract required")
	}
	if op == "get" || op == "owner" || op == "exists" {
		return nil
	}
	if owner != s.Contract && (s.Sender == "" || s.Sender != owner) {
		return objectError("object owner authorization denied")
	}
	return nil
}

type Service struct{ policy capobjects.ObjectAuthorizer }

func NewService(p capobjects.ObjectAuthorizer) *Service { return &Service{policy: p} }
func (s *Service) Bind(tx capstate.ReadWriter, scope capobjects.ObjectScope) capobjects.ObjectSession {
	return &session{tx: tx, scope: scope, policy: s.policy}
}

type session struct {
	mu     sync.Mutex
	tx     capstate.ReadWriter
	scope  capobjects.ObjectScope
	policy capobjects.ObjectAuthorizer
	err    error
	closed bool
}

func (s *session) Err() error { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *session) Close()     { s.mu.Lock(); defer s.mu.Unlock(); s.closed = true }
func validAddress(a caphost.Address) bool {
	return len(a) > 0 && len(a) <= 256 && utf8.ValidString(string(a))
}
func (s *session) Apply(ctx context.Context, c capobjects.ObjectCommand) (out capobjects.ObjectReply, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if err != nil && s.err == nil {
			s.err = err
		}
	}()
	if s.err != nil {
		return out, s.err
	}
	if s.closed {
		return out, fmt.Errorf("object frame closed")
	}
	if err = ctx.Err(); err != nil {
		return
	}
	if s.tx == nil || s.policy == nil || s.scope.Contract == "" {
		return out, fmt.Errorf("object service dependencies required")
	}
	if len(c.ID) == 0 || len(c.ID) > 128 || !utf8.ValidString(c.ID) || !utf8.ValidString(c.Key) || len(c.Key) > caphost.MaxObjectKeyBytes || len(c.Value) > caphost.MaxObjectValueBytes {
		return out, objectError("invalid object input or resource limit")
	}
	switch c.Op {
	case "create", "owner", "exists", "transfer", "destroy":
		if c.Key != "" {
			return out, objectError("unexpected object key")
		}
	case "get", "set", "delete":
	default:
		return out, objectError("unknown object operation")
	}
	if c.Op != "set" && len(c.Value) > 0 {
		return out, objectError("unexpected object value")
	}
	if c.Op != "transfer" && c.Owner != "" {
		return out, objectError("unexpected object owner")
	}
	o := objectKeys{tx: s.tx, contract: s.scope.Contract, prefix: objectPrefix(c.ID)}
	raw, found, e := o.read(ctx, "M")
	if e != nil {
		return out, e
	}
	owner, live, e := decodeMetadata(raw, found)
	if e != nil {
		return out, e
	}
	switch c.Op {
	case "create":
		if found {
			return out, objectError("object ID already used")
		}
		owner = s.scope.Sender
		if !validAddress(owner) {
			return out, objectError("object creator required")
		}
	case "exists":
	// Missing IDs and tombstones are queryable.
	default:
		if !live {
			return out, objectError("object does not exist")
		}
	}
	if e = s.policy.Authorize(ctx, s.scope, owner, c.Op); e != nil {
		return out, e
	}
	switch c.Op {
	case "exists":
		out.Exists = live
	case "owner":
		out.Owner = owner
	case "create":
		if e = o.write(ctx, "Q", make([]byte, 24)); e != nil {
			return out, e
		}
		out.Owner = owner
		return out, o.writeOwner(ctx, owner)
	case "transfer":
		if !validAddress(c.Owner) {
			return out, objectError("new object owner required")
		}
		out.Owner = c.Owner
		return out, o.writeOwner(ctx, c.Owner)
	case "destroy":
		return out, o.destroy(ctx, c)
	default:
		return o.field(ctx, c)
	}
	return out, nil
}

var _ capobjects.ObjectService = (*Service)(nil)
var _ capobjects.ObjectAuthorizer = OwnerPolicy{}

func decodeMetadata(raw []byte, found bool) (caphost.Address, bool, error) {
	if !found || len(raw) == 1 && raw[0] == 2 {
		return "", false, nil
	}
	if len(raw) < 3 || raw[0] != 1 || int(binary.BigEndian.Uint16(raw[1:])) != len(raw)-3 || !validAddress(caphost.Address(raw[3:])) {
		return "", false, fmt.Errorf("invalid object metadata")
	}
	return caphost.Address(raw[3:]), true, nil
}
