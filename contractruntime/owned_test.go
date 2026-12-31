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
	o := OpenObject("")
	if _, e := CreateObject(""); e == nil || o.Transfer("bob") == nil || o.Destroy() == nil || wire.Len() != 0 || usedGas() != 0 {
		t.Fatal("default object lifecycle must be fixed")
	}
	if _, e := CreateObject("\x00"); e != nil {
		t.Fatal("valid UTF-8 ID rejected", e)
	}
}

func TestInvalidHandlesCannotAccessDefaultObject(t *testing.T) {
	for _, tc := range []struct{ name, id string }{
		{"zero", ""}, {"empty-create", ""}, {"invalid-id", strings.Repeat("x", 129)}, {"host-rejection", "named"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initGas(0)
			var wire bytes.Buffer
			initObjectIO(strings.NewReader(`{"version":4,"ok":false,"exists":false,"error":"rejected"}`+"\n"), &wire)
			var o Object
			if tc.name != "zero" {
				var err error
				o, err = CreateObject(tc.id)
				if err == nil {
					t.Fatal("creation should fail")
				}
			}
			wire.Reset()
			initObjectIO(strings.NewReader(strings.Repeat(`{"version":4,"ok":true,"exists":true}`+"\n", 7)), &wire)
			before := usedGas()
			_, _, getErr := o.Get("k")
			_, ownerErr := o.Owner()
			_, existsErr := o.Exists()
			for _, err := range []error{getErr, ownerErr, existsErr, o.Set("k", nil), o.Delete("k"), o.Transfer("bob"), o.Destroy()} {
				if err == nil {
					t.Fatal("invalid handle accepted")
				}
			}
			if wire.Len() != 0 || usedGas() != before {
				t.Fatalf("invalid handle reached host or consumed object gas: %s", wire.String())
			}
			if o != (Object{}) || o == OpenObject("") {
				t.Fatal("invalid handle must be distinct from default")
			}
		})
	}
}
