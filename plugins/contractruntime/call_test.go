package contractruntime

import (
	"bytes"
	"encoding/json"
	"github.com/lengzhao/vm/cap/protocol"
	"strings"
	"testing"
)

func TestCrossCallWireGasAndEventPrefix(t *testing.T) {
	resetEvents()
	initGas(100)
	consumeGas(11)
	Log("before")
	var output bytes.Buffer
	initObjectIO(strings.NewReader(`{"version":3,"ok":true,"result":"Nw==","gas":15}`+"\n"), &output)
	value, err := Call("child", "F", uint64(18446744073709551615))
	if err != nil || string(value) != "7" {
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
	if *req.Gas != 23 || usedGas() != 38 || len(drainEvents()) != 0 {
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
