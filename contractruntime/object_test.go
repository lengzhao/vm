package contractruntime

import (
	"bytes"
	"encoding/json"
	"github.com/lengzhao/vm/cap/protocol"
	"strings"
	"testing"
)

func TestDefaultObjectRPCAndGas(t *testing.T) {
	initGas(0)
	initGas(100)
	replies := `{"version":5,"ok":true,"exists":true,"value":"dmFsdWU=","extraGas":1}` + "\n" + `{"version":5,"ok":true,"exists":false,"value":null,"extraGas":0}` + "\n" + `{"version":5,"ok":true,"exists":false,"value":null,"extraGas":0}` + "\n"
	var output bytes.Buffer
	initObjectIO(strings.NewReader(replies), &output)
	object := OpenObject("")
	value, exists, err := object.Get("field")
	if err != nil || !exists || string(value) != "value" {
		t.Fatalf("Get=%q %v %v", value, exists, err)
	}
	if err := object.Set("field", []byte("next")); err != nil {
		t.Fatal(err)
	}
	if err := object.Delete("field"); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for _, op := range []string{"get", "set", "delete"} {
		var req protocol.ObjectRequest
		if err := decoder.Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Version != protocol.ProtocolVersion || req.Type != "object" || req.Op != op || req.Key != "field" {
			t.Fatalf("request=%+v", req)
		}
	}
	if usedGas() != 26 {
		t.Fatal(usedGas())
	}
}
func TestObjectRejectsMalformedRepliesAndLimits(t *testing.T) {
	for _, reply := range []string{`{}`, `{"version":1,"ok":true}`, `{"version":5,"ok":false,"error":"failed"}`, `{"version":5,"ok":true,"exists":true,"value":"!"}`, `{"version":5,"ok":true,"exists":true,"value":"eA==","extra":1}`} {
		var output bytes.Buffer
		initObjectIO(strings.NewReader(reply+"\n"), &output)
		initGas(0)
		if _, _, err := OpenObject("").Get("field"); err == nil {
			t.Fatalf("accepted %s", reply)
		}
	}
	var output bytes.Buffer
	initObjectIO(strings.NewReader(""), &output)
	initGas(0)
	if err := OpenObject("").Set("field", make([]byte, protocol.MaxObjectValueBytes+1)); err == nil {
		t.Fatal("large value accepted")
	}
	if _, _, err := OpenObject("").Get(strings.Repeat("x", protocol.MaxObjectKeyBytes+1)); err == nil {
		t.Fatal("large key accepted")
	}
	if _, _, err := OpenObject("").Get(string([]byte{255})); err == nil {
		t.Fatal("invalid utf8 key accepted")
	}
	if output.Len() != 0 {
		t.Fatal("invalid input sent to host")
	}
}

func TestObjectResponseExtraGasRequired(t *testing.T) {
	for _, extra := range []string{"", `,"extraGas":0`, `,"extraGas":2`, `,"extraGas":18446744073709551615`} {
		initGas(0)
		initObjectIO(strings.NewReader(`{"version":5,"ok":true,"exists":true,"value":"YQ=="`+extra+"}\n"), &bytes.Buffer{})
		if _, _, err := OpenObject("").Get("k"); err == nil {
			t.Fatal("invalid surcharge accepted", extra)
		}
	}
}

func TestObjectProtocolFailureIsSticky(t *testing.T) {
	for _, reply := range []string{"", "bad json\n", `{"version":5,"ok":true,"exists":false}` + "\n", `{"version":5,"ok":true,"exists":false,"extraGas":99}` + "\n"} {
		initGas(0)
		var wire bytes.Buffer
		initObjectIO(strings.NewReader(reply), &wire)
		err := OpenObject("").Set("k", nil)
		if err == nil || CallFailure() != err {
			t.Fatalf("reply=%q err=%v latched=%v", reply, err, CallFailure())
		}
		n := wire.Len()
		if _, e := OpenObject("").Exists(); e != err || wire.Len() != n {
			t.Fatal("continued after wire failure")
		}
	}
}
