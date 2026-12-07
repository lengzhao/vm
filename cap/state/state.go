package state

import (
	"context"
	"errors"

	caphost "github.com/lengzhao/vm/cap/host"
)

var (
	ErrStateUnavailable     = errors.New("state store unavailable")
	ErrStateCommitUncertain = errors.New("durable state commit outcome uncertain; reopen and reconcile")
	ErrStateClosed          = errors.New("state transaction closed")
	ErrStateConflict        = errors.New("state transaction conflicts with committed state")
)

// StateKey isolates opaque keys by contract. Empty keys and addresses are valid
// storage keys; authorization and address validation belong to the caller.
type StateKey struct {
	Contract caphost.Address
	Key      string
}

// StateWrite describes the final operation on a key. Deleted distinguishes a
// deletion from storing an empty value.
type StateWrite struct {
	Key     StateKey
	Value   []byte
	Deleted bool
}

// StateStore begins a consistent snapshot. The Begin context bounds the entire
// transaction; each operation may impose a shorter context of its own.
type StateStore interface {
	Begin(context.Context) (StateTransaction, error)
}

// StateTransaction provides isolated reads and local writes until atomic Commit.
// Byte slices and access sets are caller-owned copies. Sets are unique and sorted
// by contract then key, and remain inspectable after completion. ReadSet includes
// missing keys and reads of local writes; WriteSet contains final operations.
// Failed commits publish nothing and leave the transaction open for Rollback,
// except ErrStateCommitUncertain: durable I/O failed at the commit boundary and
// publication may have occurred. Rollback cannot undo that outcome; reopen and
// reconcile before retrying. The affected backend must reject further operations.
// Successful commits close the transaction. Rollback is context-free and
// idempotent, including after commit. Implementations support concurrent methods.
type StateTransaction interface {
	ReadWriter
	ReadSet() []StateKey
	WriteSet() []StateWrite
	Commit(context.Context) error
	Rollback() error
}

// ReadWriter is the execution authority: no transaction completion or administration.
type ReadWriter interface {
	Get(context.Context, StateKey) ([]byte, bool, error)
	Set(context.Context, StateKey, []byte) error
	Delete(context.Context, StateKey) error
}

// Restrict hides additional methods even when the supplied value is a full transaction.
func Restrict(rw ReadWriter) ReadWriter { return scopedView{rw} }

type scopedView struct{ ReadWriter }
