package gosource

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"
)

func TestEffectSurface(t *testing.T) {
	signatures := func(path string, src any) map[string]string {
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, d := range file.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := f.Name.Name
			if f.Recv != nil {
				name = f.Recv.List[0].Type.(*ast.Ident).Name + "." + name
			}
			if _, ok := sdkEffects[name]; !ok {
				t.Error(name)
			}
			f.Body = nil
			var b strings.Builder
			if err := format.Node(&b, fs, f); err != nil {
				t.Fatal(err)
			}
			out[name] = b.String()
		}
		return out
	}
	surface := signatures("../contractruntime/sdk.go.tmpl", nil)
	if len(surface) != len(sdkEffects) {
		t.Fatal("stale SDK effect classification")
	}
	if !reflect.DeepEqual(signatures("", sdkDecls), surface) {
		t.Fatal("SDK signature drift")
	}
}

func TestViewEffects(t *testing.T) {
	for _, tc := range []struct{ name, body, helpers, want string }{
		{"balances", `s.BalanceOf("a");o:=s.OpenObject("x");o.Balance();o.ExpireHeight()`, "", ""},
		{"deposit", `s.OpenObject("x").Deposit("10")`, "", "Object.Deposit"},
		{"withdraw", `s.OpenObject("x").Withdraw("a","1")`, "", "Object.Withdraw"},
		{"renew", `s.OpenObject("x").Renew(1)`, "", "Object.Renew"},
		{"collect", `s.Collect("10")`, "", "Collect"},
		{"send", `s.Transfer("bob","1")`, "", "Transfer"},
		{"direct", `s.Log("x")`, "", "Log (event)"},
		{"indirect", "a()", `func a(){b()};func b(){s.OpenObject("").Set("k",nil)}`, "a@5:10 -> b@5:24 -> Object.Set"},
		{"branch", `if false{s.OpenObject("").Delete("k")}`, "", "Object.Delete"},
		{"cycle", "a()", `func a(){b();s.Log("x")};func b(){a()}`, "a@5:14 -> Log"},
		{"mutual", "b()", `func a(){b();s.Log("x")};func b(){a()}`, " -> a@5:14 -> Log"},
		{"function", `f:=s.Log;f("x")`, "", "dynamic call"},
		{"interface", `var o interface{Destroy()error}=s.OpenObject("");o.Destroy()`, "", "unknown effect"},
		{"deferred", `defer s.OpenObject("").Transfer("x")`, "", "asset transfer"},
		{"generic", `s.SetAs[int](s.OpenObject(""),"x",1)`, "", "SetAs"},
		{"call", `s.Call("a","f")`, "", "writable call"},
		{"iterator", "for range iter{}", `func iter(yield func()bool){s.Log("x")}`, "dynamic iterator"},
		{"read", `o:=s.OpenObject("");o.ID();o.Exists();o.Get("x");s.GetAs[int](o,"k");_ = len(s.Sender());a()`, `func a(){b()};func b(){a()};func Write(){s.Log("x")}`, ""},
		{"shadow", `var s local;s.Log()`, "type local struct{};func(local)Log(){}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "package c\nimport s \"" + sdkPath + "\"\n//vm:view\nfunc Read(){" + tc.body + "}\n" + tc.helpers
			_, err := ExtractCallableABI([]byte(src))
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "Read@4:") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestViewInitializer(t *testing.T) {
	_, err := ExtractCallableABI([]byte(`package c
import s "github.com/lengzhao/vm/contractapi"
var x = setup()
func setup()int{s.Log("x");return 1}
//vm:view
func Read(){}
`))
	if err == nil || !strings.Contains(err.Error(), "package init@3:9 -> setup@4:17 -> Log") {
		t.Fatal(err)
	}
}
