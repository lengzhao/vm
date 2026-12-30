package assembly_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/lengzhao/vm/cap/policy"

	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm"
	"github.com/lengzhao/vm/assembly"
	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

const typedCodecContract = `package contract
import "github.com/lengzhao/vm/contractapi"
type Profile struct { Balance int64; Name string; Scores []int64 }
func object()contractapi.Object{return contractapi.DefaultObject()}
func Put(p Profile) error { return contractapi.SetAs(object(),"profile",p) }
func Read() (Profile,error) { p,_,e:=contractapi.GetAs[Profile](contractapi.DefaultObject(),"profile");return p,e }
func Echo(p Profile)(Profile,error){if e:=Put(p);e!=nil{return Profile{},e};return p,nil}
func Relay(a string,p Profile)(Profile,error){return contractapi.CallAs[Profile](a,"Echo",p)}
func Wrong(a string) (int64,error) {contractapi.DefaultObject().Set("probe",[]byte("bad"));v,_:=contractapi.CallAs[int64](a,"Echo",Profile{});return v,nil}
func Poison() error {contractapi.DefaultObject().Set("probe",[]byte("bad"));contractapi.Decode[string]([]byte{5,0,0,0,1});return nil}
func PoisonReturn()error{contractapi.DefaultObject().Set("probe",[]byte("bad"));_,e:=contractapi.Decode[string]([]byte{5,0,0,0,1});return e}
func Probe() string {b,_,_:=contractapi.DefaultObject().Get("probe");return string(b)}
func Balance() int64{return -9223372036854775808}
func RelayBalance(a string)(int64,error){return contractapi.CallAs[int64](a,"Balance")}
func WrongSigned(a string)(uint64,error){contractapi.DefaultObject().Set("probe",[]byte("bad"));v,_:=contractapi.CallAs[uint64](a,"Balance");return v,nil}
type Other struct{Balance int64;Label string;Scores []int64}
func WrongShape(a string)(Other,error){contractapi.DefaultObject().Set("probe",[]byte("bad"));v,_:=contractapi.CallAs[Other](a,"Echo",Profile{});return v,nil}
func Corrupt()error{contractapi.DefaultObject().Set("profile",[]byte{255});contractapi.GetAs[Profile](contractapi.DefaultObject(),"profile");return nil}
func CodecOOG()error{contractapi.DefaultObject().Set("probe",[]byte("bad"));contractapi.Encode(string(make([]byte,50000)));return nil}
func TooLarge()error{contractapi.DefaultObject().Set("probe",[]byte("bad"));contractapi.Encode(string(make([]byte,65537)));return nil}
func Unsupported()error{type Private struct{hidden int64};contractapi.DefaultObject().Set("probe",[]byte("bad"));contractapi.Encode(Private{});return nil}
func SlowEcho(p Profile)(Profile,error){for i:=0;i<10;i++{};return Echo(p)}
func RelaySlow(a string,p Profile)(Profile,error){return contractapi.CallAs[Profile](a,"SlowEcho",p)}
`

func TestTypedCodecEndToEnd(t *testing.T) {
	type Profile struct {
		Balance int64
		Name    string
		Scores  []int64
	}
	v := Profile{-9223372036854775808, "你好", []int64{-1, 0, 9223372036854775807}}
	want, e := binary.NewCodec(nil).Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var referenceGas uint64
	for _, wasi := range []bool{false, true} {
		name := "native"
		if wasi {
			name = "wasi"
		}
		t.Run(name, func(t *testing.T) {
			cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir(), RequireDeterminism: true, EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 1000000, ExecutionTimeout: 90 * time.Second})
			if wasi {
				cfg = wasiConfig(t)
				cfg.Plugins["policy"].(map[string]any)["config"] = map[string]any{"enableSecurity": true, "deterministic": true, "intBits": codecIntegerBits()}
				cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["acceptedPolicies"] = []string{policy.SourceID(true, codecIntegerBits())}
			}
			ctx := context.Background()
			rt, e := vm.Open(ctx, cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer rt.Stop(ctx)
			art, e := rt.App().Compile(ctx, typedCodecContract)
			if e != nil {
				t.Fatal(e)
			}
			deploy := func(n uint64) string {
				a, e := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: art, Input: capdeployment.DeploymentInput{ChainID: "codec", Sender: "test", Nonce: n}})
				if e != nil {
					t.Fatal(e)
				}
				return a
			}
			a, b := deploy(1), deploy(2)
			call := func(addr, fn string, args ...any) (*capexecution.ExecuteResult, error) {
				return rt.App().Execute(ctx, capexecution.ExecutionRequest{Address: addr, Function: fn, Args: args})
			}
			r, e := call(a, "Relay", b, v)
			if e != nil || !bytes.Equal(r.Data, want) {
				t.Fatalf("relay %v %v", r, e)
			}
			if referenceGas == 0 {
				referenceGas = r.GasConsumed
			} else if referenceGas != r.GasConsumed {
				t.Fatalf("native/WASI Gas differs: %d %d", referenceGas, r.GasConsumed)
			}
			scalar, e := call(a, "RelayBalance", b)
			if e != nil {
				t.Fatal(e)
			}
			var balance int64
			if e = binary.NewCodec(nil).Unmarshal(scalar.Data, &balance); e != nil || balance != -9223372036854775808 {
				t.Fatal(balance, e)
			}
			r, e = call(b, "Read")
			if e != nil || !bytes.Equal(r.Data, want) {
				t.Fatalf("read %v %v", r, e)
			}
			for _, fn := range []string{"Wrong", "WrongSigned", "WrongShape", "Poison", "PoisonReturn", "TooLarge", "Unsupported"} {
				args := []any{}
				if fn == "Wrong" || fn == "WrongSigned" || fn == "WrongShape" {
					args = []any{b}
				}
				_, e = call(a, fn, args...)
				wantCode := capprotocol.ErrorCode("INVALID_RESULT")
				switch fn {
				case "Poison", "PoisonReturn":
					wantCode = "INVALID_ENCODING"
				case "TooLarge":
					wantCode = "CODEC_LIMIT_EXCEEDED"
				case "Unsupported":
					wantCode = "UNSUPPORTED_TYPE"
				}
				var failure *capprotocol.ExecutionError
				if !errors.As(e, &failure) || failure.Code != wantCode {
					t.Fatalf("%s: want %s got %v", fn, wantCode, e)
				}
				r, e = call(a, "Probe")
				if e != nil {
					t.Fatal(e)
				}
				var probe string
				if e = binary.NewCodec(nil).Unmarshal(r.Data, &probe); e != nil || probe != "" {
					t.Fatalf("rollback %s %v", probe, e)
				}
			}
			if _, e = call(b, "Corrupt"); e == nil {
				t.Fatal("ignored GetAs decode failure committed")
			}
			r, e = call(b, "Read")
			if e != nil || !bytes.Equal(r.Data, want) {
				t.Fatal("corrupt write escaped rollback", r, e)
			}
			_, e = rt.App().Execute(ctx, capexecution.ExecutionRequest{Address: a, Function: "CodecOOG", CallContext: &caphost.CallContext{GasLimit: caphost.Uint64Ptr(1000)}})
			var ee *capprotocol.ExecutionError
			if !errors.As(e, &ee) || ee.Code != capprotocol.CodeGasLimitExceeded {
				t.Fatalf("codec OOG: %v", e)
			}
			r, e = call(a, "Probe")
			if e != nil || string(r.Data) != encoded(t, "") {
				t.Fatal("OOG write committed", r, e)
			}
			direct, e := call(b, "Echo", v)
			if e != nil {
				t.Fatal(e)
			}
			slow, e := call(b, "SlowEcho", v)
			if e != nil {
				t.Fatal(e)
			}
			cheapParent, e := call(a, "Relay", b, v)
			if e != nil {
				t.Fatal(e)
			}
			slowParent, e := call(a, "RelaySlow", b, v)
			if e != nil {
				t.Fatal(e)
			}
			if slow.GasConsumed <= direct.GasConsumed || slowParent.GasConsumed-cheapParent.GasConsumed != slow.GasConsumed-direct.GasConsumed {
				t.Fatal("child Gas charged incorrectly", direct.GasConsumed, slow.GasConsumed, cheapParent.GasConsumed, slowParent.GasConsumed)
			}
		})
	}
}

func TestTypedCodecPersistentRecovery(t *testing.T) {
	type Profile struct {
		Balance int64
		Name    string
		Scores  []int64
	}
	v := Profile{9223372036854775807, "persistent", []int64{-1, 7}}
	ctx := context.Background()
	cfg := recoveryConfig(t)
	if os.Getenv("VM_TEST_TINYGO") != "" {
		cfg.Plugins["policy"].(map[string]any)["config"].(map[string]any)["intBits"] = 32
	}
	if os.Getenv("VM_TEST_TINYGO") != "" {
		wasi := wasiConfig(t)
		for _, name := range []string{"compiler", "builder", "runner", "validator"} {
			cfg.Plugins[name] = wasi.Plugins[name]
		}
		cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["acceptedPolicies"] = []string{policy.SourceID(true, 32)}
	}
	rt, e := openGraph[capbatch.RecoverableBatchExecutor](ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { rt.Stop(ctx) }()
	art, e := rt.VM.Compile(ctx, typedCodecContract)
	if e != nil {
		t.Fatal(e)
	}
	address, e := rt.VM.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: art, Input: capdeployment.DeploymentInput{ChainID: "typed-recover", Sender: "test"}})
	if e != nil {
		t.Fatal(e)
	}
	request := capbatch.RecoverableBatchRequest{ID: "typed-values", Calls: []capexecution.ExecutionRequest{{Address: address, Function: "Echo", Args: []any{v}}, {Address: address, Function: "Poison"}, {Address: address, Function: "Read"}}}
	first, e := rt.Batch.ExecuteRecoverableBatch(ctx, request)
	if e != nil || len(first) != 3 || first[0].Err != nil || first[1].Err == nil || first[2].Err != nil {
		t.Fatal(first, e)
	}
	want := encoded(t, v)
	if string(first[2].Result.Data) != want {
		t.Fatal(first)
	}
	if e = rt.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	rt, e = openGraph[capbatch.RecoverableBatchExecutor](ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := rt.Batch.ExecuteRecoverableBatch(ctx, request)
	if e != nil || len(replay) != 3 || replay[1].Err == nil || replay[2].Err != nil || string(replay[2].Result.Data) != want {
		t.Fatal(replay, e)
	}
	r, e := rt.VM.Execute(ctx, capexecution.ExecutionRequest{Address: address, Function: "Read"})
	if e != nil || string(r.Data) != want {
		t.Fatal(r, e)
	}
}

func codecIntegerBits() int {
	if os.Getenv("VM_TEST_TINYGO") != "" {
		return 32
	}
	return 64
}
