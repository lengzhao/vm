package abi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/lengzhao/vm/abi"
	"github.com/lengzhao/vm/contractapi"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestV05(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		b, e := os.ReadFile("testdata/v05/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var sums strings.Builder
	for _, n := range []string{"batch", "complex", "counter", "history"} {
		raw := read(n + ".json")
		fmt.Fprintf(&sums, "%x  %s.json\n", sha256.Sum256(raw), n)
		if n == "batch" {
			continue
		}
		var a abi.ABI
		if e := json.Unmarshal(raw, &a); e != nil {
			t.Fatal(e)
		}
		if e := abi.ValidateCallable(&a); e != nil {
			t.Fatal(e)
		}
		if n == "history" {
			if a.Functions[0].View != nil {
				t.Fatal("legacy permission")
			}
		} else {
			got, e := abi.ExtractCallableABI(read(n + ".contract"))
			if e != nil {
				t.Fatal(e)
			}
			a = *got
		}
		b, e := json.Marshal(a)
		if e != nil || !bytes.Equal(raw, b) {
			t.Fatalf("%s %s %v", n, b, e)
		}
	}
	if sums.String() != string(read("SHA256SUMS")) {
		t.Fatal(sums.String())
	}
	_, e := abi.ExtractCallableABI(read("rejected.contract"))
	if e == nil || e.Error() != string(read("rejected.txt")) {
		t.Fatal(e)
	}
	type Item struct {
		Amount uint64 `json:",string"`
		Data   []byte
	}
	type Batch struct {
		Items []Item
		Delta int64 `json:",string"`
	}
	var v Batch
	if e = json.Unmarshal(read("batch.json"), &v); e != nil {
		t.Fatal(e)
	}
	b, e := contractapi.Encode(v)
	if e != nil || fmt.Sprintf("%x\n", b) != string(read("batch.hex")) {
		t.Fatalf("%x %v", b, e)
	}
	out, e := contractapi.Decode[Batch](b)
	if e != nil || !reflect.DeepEqual(out, v) {
		t.Fatal(out, e)
	}
}
