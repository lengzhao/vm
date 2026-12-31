package contractruntime

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/lengzhao/vm/cap/protocol"
	"io"
	"sync"
	"unicode/utf8"
)

// Object is a handle within the current contract. The host binds its namespace
// and checks authorization for each owned-object operation.
type Object struct {
	id          string
	initialized bool
}

var objectIO struct {
	sync.Mutex
	reader      *bufio.Reader
	writer      io.Writer
	calls       int
	callFailure error
}

// initObjectIO is reserved for generated entry code, never a contract API.
func initObjectIO(reader io.Reader, writer io.Writer) {
	objectIO.Lock()
	defer objectIO.Unlock()
	objectIO.reader = bufio.NewReader(io.LimitReader(reader, protocol.MaxObjectReplyBytes+1))
	objectIO.writer = writer
	objectIO.calls = 0
	objectIO.callFailure = nil
}
func (o Object) Get(key string) ([]byte, bool, error) {
	r, err := o.call("get", key, nil, "")
	if err != nil {
		return nil, false, err
	}
	return r.Value, *r.Exists, nil
}
func (o Object) Set(key string, value []byte) error {
	_, err := o.call("set", key, value, "")
	return err
}
func (o Object) Delete(key string) error {
	_, err := o.call("delete", key, nil, "")
	return err
}

// OpenObject selects an ID within the current contract; the host checks existence
// and permissions on every operation. The empty ID selects the contract’s permanent default object.
func OpenObject(id string) Object {
	return Object{id: id, initialized: true}
}
func CreateObject(id string) (Object, error) {
	o := OpenObject(id)
	if _, err := o.call("create", "", nil, ""); err != nil {
		return Object{}, err
	}
	return o, nil
}
func (o Object) ID() string { return o.id }
func (o Object) Exists() (bool, error) {
	r, err := o.call("exists", "", nil, "")
	if err != nil {
		return false, err
	}
	return *r.Exists, nil
}
func (o Object) Owner() (string, error) {
	r, e := o.call("owner", "", nil, "")
	return r.Owner, e
}
func (o Object) Transfer(owner string) error {
	_, e := o.call("transfer", "", nil, owner)
	return e
}
func (o Object) Destroy() error {
	_, e := o.call("destroy", "", nil, "")
	return e
}
func (o Object) call(op, key string, value []byte, owner string) (response protocol.ObjectResponse, err error) {
	objectIO.Lock()
	defer objectIO.Unlock()
	if objectIO.callFailure != nil {
		return response, objectIO.callFailure
	}
	if !o.initialized {
		return response, fmt.Errorf("invalid object handle")
	}
	if len(o.id) > 128 || !utf8.ValidString(o.id) {
		return response, fmt.Errorf("invalid object ID")
	}
	if (op == "create" || op == "transfer" || op == "destroy") && o.id == "" {
		return response, fmt.Errorf("non-empty object ID required")
	}
	if op == "transfer" && (owner == "" || len(owner) > 256 || !utf8.ValidString(string(owner))) {
		return response, fmt.Errorf("invalid owner")
	}
	if !utf8.ValidString(key) || len(key) > protocol.MaxObjectKeyBytes {
		return response, fmt.Errorf("invalid object field name")
	}
	if len(value) > protocol.MaxObjectValueBytes {
		return response, fmt.Errorf("object value exceeds 64 KiB")
	}
	cost, ok := protocol.ObjectRequestGas(op, key, value)
	if !ok {
		return response, fmt.Errorf("unknown object command")
	}
	// Local argument errors above are recoverable. Once a host operation
	// starts, a transport or protocol failure invalidates the entire call.
	defer func() {
		if err != nil && objectIO.callFailure == nil {
			objectIO.callFailure = err
		}
	}()
	consumeGas(cost)
	if objectIO.reader == nil || objectIO.writer == nil {
		return response, fmt.Errorf("object host unavailable")
	}
	objectIO.calls++
	if objectIO.calls > protocol.MaxObjectCalls {
		return response, fmt.Errorf("object call limit exceeded")
	}
	gas := usedGas()
	if err := json.NewEncoder(objectIO.writer).Encode(protocol.ObjectRequest{ID: o.id, Owner: owner, Version: protocol.ProtocolVersion, Type: "object", Op: op, Key: key, Value: value, Gas: &gas}); err != nil {
		return response, err
	}
	line, err := objectIO.reader.ReadBytes('\n')
	if err != nil {
		return response, fmt.Errorf("object host response: %w", err)
	}
	if len(line) > protocol.MaxObjectReplyBytes {
		return response, fmt.Errorf("object response limit exceeded")
	}
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return response, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return response, fmt.Errorf("multiple object responses")
	}
	if response.Version != protocol.ProtocolVersion || response.OK == nil || response.Exists == nil {
		return response, fmt.Errorf("invalid object response")
	}
	if !*response.OK {
		return response, fmt.Errorf("object host failed: %s", response.Error)
	}
	if response.Error != "" || len(response.Value) > protocol.MaxObjectValueBytes || (!*response.Exists && len(response.Value) > 0) {
		return response, fmt.Errorf("invalid object response fields")
	}
	if response.ExtraGas == nil || !protocol.ValidObjectExtra(op, o.id, response.Value, *response.ExtraGas) {
		return response, fmt.Errorf("invalid object gas response")
	}
	consumeGas(*response.ExtraGas)
	return response, nil
}
