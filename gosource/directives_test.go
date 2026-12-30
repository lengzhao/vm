package gosource

import (
	"encoding/json"
	"strings"
	"testing"

	wire "github.com/lengzhao/vm/cap/abi"
)

func TestViewWire(t *testing.T) {
	a, err := ExtractCallableABI([]byte(`package c
// Count 返回计数。
//vm:view
func Count()(int64,error){return 1,nil}
func Reset()error{return nil}
func helper(){}
`))
	if err != nil {
		t.Fatal(err)
	}
	f := a.Functions[0]
	if a.Version != 3 || len(a.Functions) != 2 || !f.View || a.Functions[1].View || f.Description != "Count 返回计数。" {
		t.Fatal(a)
	}
	b, err := json.Marshal(a)
	if err != nil || strings.Contains(string(b), `"type":"error"`) || !strings.Contains(string(b), `"view":false`) || !strings.Contains(string(b), `"inputs":[],"outputs":[],"returns_error":true`) {
		t.Fatal(string(b), err)
	}
	var decoded wire.ABI
	if err = json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if err = wire.ValidateCallable(&decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Functions[0].ReturnsError || !decoded.Functions[1].ReturnsError || len(decoded.Functions[0].Outputs) != 1 || len(decoded.Functions[1].Outputs) != 0 {
		t.Fatal(decoded)
	}
	again, err := json.Marshal(decoded)
	if err != nil || string(again) != string(b) {
		t.Fatal(string(again), err)
	}
}

func TestBadView(t *testing.T) {
	for _, src := range []string{
		"//vm:view\n\nfunc F(){}", "//vm:view\nfunc f(){}", "//vm:view\ntype T int", "//vm:view\nfunc (t T) F(){}", "//vm:view\n//vm:view\nfunc F(){}", "//vm:write\nfunc F(){}", "//vm:view extra\nfunc F(){}", "func F(){} //vm:view", "func F(){\n//vm:view\n}",
	} {
		_, err := ExtractABI([]byte("package c\n" + src))
		if err == nil || !strings.Contains(err.Error(), ":1:") && !strings.Contains(err.Error(), "adjacent") {
			t.Errorf("%q: %v", src, err)
		}
	}
	for _, src := range []string{"func F()(error,int){panic(0)}", "func F()(error,error){panic(0)}", "func F(e error){}"} {
		if _, err := ExtractCallableABI([]byte("package c\n" + src)); err == nil {
			t.Error(src)
		}
	}
}

func TestRejectOtherVersions(t *testing.T) {
	for _, v := range []int{1, 2, 4} {
		if wire.ValidateCallable(&wire.ABI{Version: v}) == nil {
			t.Fatal(v)
		}
	}
}

func TestPhysicalDiagnosticAndOrdinaryText(t *testing.T) {
	a, err := ExtractCallableABI([]byte("package c\n// Example: //vm:view\nfunc F(){_ = \"//vm:view\"}"))
	if err != nil || a.Functions[0].View {
		t.Fatal(a, err)
	}
	_, err = ExtractABI([]byte("package c\n//line other.go:100\n//vm:view\n//vm:view\nfunc F(){}"))
	if err == nil || !strings.HasPrefix(err.Error(), "4:1: duplicate") {
		t.Fatal(err)
	}
	if wire.ValidateCallable(&wire.ABI{Version: wire.SchemaVersion, Functions: []wire.Function{{Name: "F", Outputs: []wire.Parameter{{Type: "error"}}}}}) == nil {
		t.Fatal("error in business outputs")
	}
}
