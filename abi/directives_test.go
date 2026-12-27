package abi

import (
	"encoding/json"
	"strings"
	"testing"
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
	if a.Version != 3 || len(a.Functions) != 2 || !*f.View || *a.Functions[1].View || f.Description != "Count 返回计数。" || f.Position.Line != 4 || f.ViewPosition.Line != 3 || f.ViewPosition.Column != 1 {
		t.Fatal(a)
	}
	b, err := json.Marshal(a)
	if err != nil || strings.Contains(string(b), `"type":"error"`) || !strings.Contains(string(b), `"view":false`) || !strings.Contains(string(b), `"inputs":[],"outputs":[],"returns_error":true`) {
		t.Fatal(string(b), err)
	}
	var decoded ABI
	if err = json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if err = ValidateCallable(&decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Functions[0].Outputs[1].Type != "error" || decoded.Functions[1].Outputs[0].Type != "error" {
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

func TestLegacyViewUnknown(t *testing.T) {
	const old = `{"version":2,"functions":[{"name":"F","outputs":[{"type":"error"}]}]}`
	var a ABI
	if err := json.Unmarshal([]byte(old), &a); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(a)
	if err != nil || string(b) != old || a.Functions[0].View != nil || ValidateCallable(&a) != nil {
		t.Fatal(string(b), err)
	}
	for _, v := range []int{1, 3} {
		a.Version = v
		if ValidateCallable(&a) == nil {
			t.Fatal(v)
		}
	}
	a.Version = 2
	a.Functions[0].View = new(bool)
	if ValidateCallable(&a) == nil {
		t.Fatal("v2 cannot declare view")
	}
}

func TestPhysicalDiagnosticAndOrdinaryText(t *testing.T) {
	a, err := ExtractCallableABI([]byte("package c\n// Example: //vm:view\nfunc F(){_ = \"//vm:view\"}"))
	if err != nil || *a.Functions[0].View {
		t.Fatal(a, err)
	}
	_, err = ExtractABI([]byte("package c\n//line other.go:100\n//vm:view\n//vm:view\nfunc F(){}"))
	if err == nil || !strings.HasPrefix(err.Error(), "4:1: duplicate") {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"view":true,"outputs":[{"type":"error"}]}`, `{"returns_error":true}`} {
		var f Function
		if json.Unmarshal([]byte(raw), &f) == nil {
			t.Fatal(raw)
		}
	}
}
