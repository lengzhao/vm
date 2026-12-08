package contractruntime

import (
	"bytes"
	"encoding/json"
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/protocol"
	"strings"
	"testing"
)

func TestCrossCallWireGasAndEventPrefix(t *testing.T) {
	resetEvents()
	initGas(0)
	consumeGas(11)
	Log("before")
	var output bytes.Buffer
	initObjectIO(strings.NewReader(`{"version":4,"ok":true,"result":{"type":{"kind":"int64"},"data":"BwAAAAAAAAA="},"gas":15}`+"\n"), &output)
	value, err := Call("child", "F", uint64(18446744073709551615))
	if err != nil || !bytes.Equal(value, []byte{7, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("call=%s %v", value, err)
	}
	var req protocol.CrossCallRequest
	dec := json.NewDecoder(&output)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		t.Fatal(err)
	}
	if req.Version != protocol.ProtocolVersion || req.Type != "call" || req.Address != "child" || len(req.Events) != 1 || req.Events[0].Name != "before" {
		t.Fatalf("req=%+v", req)
	}
	var encodeGas, decodeGas uint64
	protocol.EncodeValues([]any{uint64(18446744073709551615)}, func(n uint64) { encodeGas += n })
	binary.NewCodec(func(n uint64) { decodeGas += n }).Validate(binary.Schema{Kind: "int64"}, value)
	if *req.Gas != 23+encodeGas || usedGas() != 38+encodeGas+decodeGas || len(drainEvents()) != 0 {
		t.Fatalf("gas=%d", usedGas())
	}
}
func TestCrossCallLocalFailureCannotBeIgnored(t *testing.T) {
	var output bytes.Buffer
	initObjectIO(strings.NewReader(""), &output)
	initGas(0)
	if _, err := Call("child", "F", make(chan int)); err == nil {
		t.Fatal("invalid argument accepted")
	}
	if callFailure() == nil {
		t.Fatal("ignored call failure not latched")
	}
}
