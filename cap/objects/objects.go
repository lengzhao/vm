package objects

import (
	"context"

	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
)

// CodeObjectFailure identifies an object business rejection, not a storage fault.
const CodeObjectFailure capprotocol.ErrorCode = "OBJECT_FAILURE"

// ObjectScope is bound by the host; the embedding application authenticates root Sender.
type ObjectScope struct{ Contract, Sender caphost.Address }

type ObjectCommand struct {
	ID, Op, Key string
	Value       []byte
	Owner       caphost.Address
}

type ObjectReply struct {
	Exists bool
	Value  []byte
	Owner  caphost.Address
}

// ObjectAuthorizer supplies one coherent access policy. Implementations are trusted.
type ObjectAuthorizer interface {
	Authorize(context.Context, ObjectScope, caphost.Address, string) error
}

// ObjectService binds an execution frame to its existing transaction and identity.
type ObjectService interface {
	Bind(capstate.ReadWriter, ObjectScope) ObjectSession
}

// ObjectSession errors are latched: a caller cannot ignore failed operations.
// Close revokes the frame capability; it does not complete the transaction.
type ObjectSession interface {
	Apply(context.Context, ObjectCommand) (ObjectReply, error)
	Err() error
	Close()
}

type objectsContextKey struct{}

func WithObjects(ctx context.Context, s ObjectSession) context.Context {
	return context.WithValue(ctx, objectsContextKey{}, s)
}

func ObjectsFromContext(ctx context.Context) (ObjectSession, bool) {
	s, ok := ctx.Value(objectsContextKey{}).(ObjectSession)
	return s, ok && s != nil
}
