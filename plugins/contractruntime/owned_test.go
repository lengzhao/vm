package contractruntime

import (
	"bytes"
	"encoding/json"
	"github.com/lengzhao/vm/cap/protocol"
	"strings"
	"testing"
)

func TestOwnedObjectWireAndGas(t *testing.T) {
	initGas(0)
	var wire bytes.Buffer
	replies := strings.Repeat("{\"version\":4,\"ok\":true,\"exists\":false,\"value\":null,\"owner\":\"alice\"}\n", 5)
	initObjectIO(strings.NewReader(replies), &wire)
	o, e := CreateObject("x")
	if e != nil {
		t.Fatal(e)
	}
	if e = o.Set("k", []byte("v")); e != nil {
		t.Fatal(e)
	}
	if owner, e := o.Owner(); e != nil || owner != "alice" {
		t.Fatal(owner, e)
	}
	if e = o.Transfer("bob"); e != nil {
		t.Fatal(e)
	}
	if e = o.Destroy(); e != nil {
		t.Fatal(e)
	}
	dec := json.NewDecoder(&wire)
	for _, op := range []string{"create", "set", "owner", "transfer", "destroy"} {
		var r protocol.ObjectRequest
		if e = dec.Decode(&r); e != nil || r.Op != op || r.ID != "x" {
			t.Fatal(r, e)
		}
	}
	if usedGas() != protocol.GasObjectCreate+protocol.GasObjectSet+protocol.GasObjectGet+protocol.GasObjectTransfer+protocol.GasObjectDestroy {
		t.Fatal(usedGas())
	}
}

func TestOwnedIDEncodingAndDefaultSeparation(t *testing.T) {
	initGas(0)
	var wire bytes.Buffer
	initObjectIO(strings.NewReader(`{"version":4,"ok":true,"exists":false,"value":null,"owner":"alice"}`+"\n"), &wire)
	if _, _, e := OpenObject("").Get("k"); e == nil || wire.Len() != 0 {
		t.Fatal("empty ID reached default object", e)
	}
	if _, e := CreateObject("\x00"); e != nil {
		t.Fatal("valid UTF-8 ID rejected", e)
	}
}
