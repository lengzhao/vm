package gosource

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	binary "github.com/lengzhao/binary"
)

func TestNamedTypeDepthMatchesRuntimeSchema(t *testing.T) {
	var source strings.Builder
	source.WriteString("package main;type D0 int64;")
	typ := reflect.TypeOf(int64(0))
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&source, "type D%d struct{F D%d};", i, i-1)
		typ = reflect.StructOf([]reflect.StructField{{Name: "F", Type: typ}})
	}
	source.WriteString("func Echo(v D30)D30{return v}")
	a, e := ExtractCallableABI([]byte(source.String()))
	if e != nil {
		t.Fatal(e)
	}
	want, e := binary.NewCodec(nil).Schema(typ)
	if e != nil {
		t.Fatal(e)
	}
	if !binary.EqualSchema(*a.Functions[0].Inputs[0].Schema, want) {
		t.Fatal("wire.ABI differs from runtime")
	}
}

func TestErrorAliasNormalizedAsStatus(t *testing.T) {
	a, e := ExtractCallableABI([]byte(`package main;type Status=error;func F()(int64,Status){return 1,nil}`))
	if e != nil {
		t.Fatal(e)
	}
	if len(a.Functions[0].Outputs) != 1 || !a.Functions[0].ReturnsError {
		t.Fatal(a.Functions[0])
	}
}

func TestSDKObjectInInternalHelperSignature(t *testing.T) {
	_, e := ExtractCallableABI([]byte(`package main;import api "github.com/lengzhao/vm/contractapi";func object()api.Object{return api.DefaultObject()};func F()int64{return 1}`))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ExtractCallableABI([]byte(`package main;import api "github.com/lengzhao/vm/contractapi";func F(v api.Object){}`)); e == nil {
		t.Fatal("opaque SDK object exposed in ABI")
	}
}
