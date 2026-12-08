package regression

import (
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func requireCode(t *testing.T, err error, code ErrorCode) {
	t.Helper()
	var e *ExecutionError
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestCallableABIAndCompilerRejectSameTypes(t *testing.T) {
	e := testEngine(t, VMConfig{EnableSecurityChecks: false, ContractStorageDir: t.TempDir()})
	for _, src := range []string{`func F(v []int)int{return 1}`, `func F() []int{return nil}`, `func F()(error,int){return nil,1}`, `func F[T any]()int{return 1}`, `type int string;func F(a int)int{return a}`} {
		code := "package main;" + src
		_, err := e.GenerateABI(context.Background(), code)
		requireCode(t, err, CodeUnsupportedABI)
		_, err = e.Compile(context.Background(), code)
		requireCode(t, err, CodeUnsupportedABI)
	}
}

func TestProtocolScalarBoundariesAndNames(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main

func F(req int8, err uint64, result bool, _ string) FResult { return FResult{req, err, result} }

type FResult struct {
	Out0 int8
	Out1 uint64
	Out2 bool
}
`)
	r, err := NewProcessRunner(5*time.Second).Run(context.Background(), c, CallRequest{Function: "F", Args: []any{int8(-128),

		uint64(18446744073709551615), true, "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(r.Data) !=
		encoded(t, struct {
			Out0 int8
			Out1 uint64
			Out2 bool
		}{int8(-128), uint64(18446744073709551615), true}) {
		t.Fatal(string(r.Data))
	}
	for _, args := range [][]any{{128, uint64(1), true, "x"}, {nil, uint64(1), true, "x"}, {"1", uint64(1), true, "x"}, {1}, {1, 1, true, "x", 5}} {
		_, err := NewProcessRunner(5*time.Second).Run(context.Background(), c, CallRequest{Function: "F", Args: args})
		requireCode(t, err, CodeInvalidArguments)
	}
}

func TestProtocolReturnedErrorAndPanicCodes(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main

import "errors"

func Fail() (int64, error) { return 9, errors.New("rejected") }
func Good() (int64, error) { return 7, nil }
func Boom()                { panic("gas limit exceeded") }
func Loop() {
	for {
	}
}
`)
	runner := NewProcessRunner(5 * time.Second)
	_, err := runner.Run(context.Background(), c, CallRequest{Function: "Fail"})
	requireCode(t, err, CodeContractError)
	r, err := runner.Run(context.Background(), c, CallRequest{Function: "Good"})
	if err != nil || string(r.Data) !=
		encoded(t, int64(7)) {
		t.Fatalf("%+v %v", r, err)
	}
	_, err = runner.Run(context.Background(), c, CallRequest{Function: "Boom"})
	requireCode(t, err, CodeContractPanic)
	_, err = runner.Run(WithGasLimit(context.Background(), 15), c, CallRequest{Function: "Loop"})
	requireCode(t, err, CodeGasLimitExceeded)
	_, err = runner.Run(context.Background(), c, CallRequest{Function: "Missing"})
	requireCode(t, err, CodeUnknownFunction)
}

func TestProtocolRejectsUnknownRequestVersion(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main

func F() int64 { return 1 }
`)
	cmd := exec.Command(c.ExecutablePath)
	cmd.Stdin = strings.NewReader(`{"version":99,"function":"F","args":[]}`)
	out, _ := cmd.Output()
	var resp struct {
		Version int
		OK      bool
		Code    ErrorCode
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Version != ProtocolVersion || resp.OK || resp.Code != CodeUnsupportedVersion {
		t.Fatalf("%s", out)
	}
}

func TestProtocolRejectsUnversionedResponse(t *testing.T) {
	p := filepath.Join(t.TempDir(), "contract")
	os.WriteFile(p, []byte("#!/bin/sh\necho '{\"ok\":true,\"result\":{\"type\":{\"kind\":\"int64\"},\"data\":\"BwAAAAAAAAA=\"}}'\n"), 0755)
	_, err := NewProcessRunner(time.Second).Run(context.Background(), sealedTestArtifact(t, &Artifact{ExecutablePath: p, ProtocolVersion: ProtocolVersion}), CallRequest{Function: "F"})
	requireCode(t, err, CodeUnsupportedVersion)
}

func TestProtocolEmptyErrorAndUnsupportedFloat(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main;import "errors";func Empty()error{return errors.New("")}`)
	_, err := NewProcessRunner(5*time.Second).Run(context.Background(), c, CallRequest{Function: "Empty"})
	requireCode(t, err, CodeContractError)
	_, err = testCompiler(t.TempDir(), false).Compile(context.Background(), `package main;func Bad()float64{return 0.5}`)
	requireCode(t, err, CodeUnsupportedABI)
}

func TestProtocolInfrastructureCodes(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main;func F(){for{}}`)
	r := NewProcessRunner(50 * time.Millisecond)
	_, err := r.Run(context.Background(), c, CallRequest{Function: "F"})
	requireCode(t, err, CodeTimeout)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("deadline cause lost")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = r.Run(ctx, c, CallRequest{Function: "F"})
	requireCode(t, err, CodeCanceled)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation cause lost")
	}
}

func TestProtocolMetadataVersionsAreMandatory(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
	c := compileTestContract(t, t.TempDir(), `package main;func F(){}`)
	saved := c.ProtocolVersion
	c.ProtocolVersion = 0
	_, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	requireCode(t, err, CodeUnsupportedVersion)
	c.ProtocolVersion = saved
	c.ABI.Version = 0
	_, err = e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	requireCode(t, err, CodeUnsupportedABI)
}

func TestABIPredeclaredNamesCannotShadowEntry(t *testing.T) {
	e := testEngine(t, VMConfig{EnableSecurityChecks: false, ContractStorageDir: t.TempDir()})
	for _, src := range []string{`const true=false;func F()int{return 1}`, `type any=int;func F(v bool)bool{return v}`, `func len(v []int)int{return 0};func F(){}`, `var nil=1;func F(){}`} {
		_, err := e.GenerateABI(context.Background(), "package main;"+src)
		requireCode(t, err, CodeUnsupportedABI)
		_, err = e.Compile(context.Background(), "package main;"+src)
		requireCode(t, err, CodeUnsupportedABI)
	}
}

func TestProtocolRequiresResponseFields(t *testing.T) {
	// Validate response shape independently of process-startup scheduling.
	// Dedicated timeout/cancellation tests retain their short latency budgets.
	runner := NewProcessRunner(5 * time.Second)
	for _, payload := range []string{`{"version":4,"ok":true,"result":7}`, `{"version":4,"gas":11,"code":"CONTRACT_ERROR","error":"failed"}`, `{"version":4,"ok":false,"gas":11,"code":"CONTRACT_ERROR","error":"failed","result":7}`} {
		p := filepath.Join(t.TempDir(), "contract")
		os.WriteFile(p, []byte("#!/bin/sh\necho '"+payload+"'\n"), 0755)
		_, err := runner.Run(context.Background(), sealedTestArtifact(t, &Artifact{ProtocolVersion: ProtocolVersion, ExecutablePath: p}), CallRequest{Function: "F"})
		requireCode(t, err, CodeInvalidResponse)
	}
}

func TestEntryImportsDoNotReserveContractNames(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main

type json int64
type contractapi int64

func F() int64 { return 7 }
`)
	r, err := NewProcessRunner(5*time.Second).Run(context.Background(), c, CallRequest{Function: "F"})
	if err != nil {
		t.Fatal(err)
	}
	if string(r.Data) !=
		encoded(t, int64(7)) {
		t.Fatal(string(r.Data))
	}
}

func TestProtocolAllScalarTypesRoundTrip(t *testing.T) {
	cases := []struct {
		typ string
		arg any
	}{{"int8", int8(-128)}, {"int16", int16(-32768)}, {"int32", int32(-2147483648)}, {"int64", int64(-9223372036854775808)}, {"uint8", uint8(255)}, {"uint16", uint16(65535)}, {"uint32", uint32(4294967295)}, {"uint64", uint64(18446744073709551615)}, {"byte", byte(255)}, {"rune", rune(1000)}, {"string", "你好"}, {"bool", true}}
	source := "package main\n"
	for i, tc := range cases {
		source += fmt.Sprintf("func F%d(v %s)%s{return v}\n", i, tc.typ, tc.typ)
	}
	c := compileTestContract(t, t.TempDir(), source)
	runner := NewProcessRunner(5 * time.Second)
	for i, tc := range cases {
		r, e := runner.Run(context.Background(), c, CallRequest{Function: fmt.Sprintf("F%d", i), Args: []any{tc.arg}})
		if e != nil || string(r.Data) != encoded(t, tc.arg) {
			t.Fatalf("%s: %v %v", tc.typ, r, e)
		}
	}
}

func TestProtocolRejectsMalformedRequestEnvelopes(t *testing.T) {
	c := compileTestContract(t, t.TempDir(), `package main;func F(){}`)
	for _, payload := range []string{`{"version":4,"function":"F","args":null}`, `{"version":4,"function":"F","args":[],"extra":1}`, `{"version":4,"function":"F","args":[]} {}`, strings.Repeat(" ", (1<<20)+1)} {
		cmd := exec.Command(c.ExecutablePath)
		cmd.Stdin = strings.NewReader(payload)
		out, _ := cmd.Output()
		var response struct{ Code ErrorCode }
		if err := json.Unmarshal(out, &response); err != nil {
			t.Fatalf("%v", err)
		}
		if response.Code != CodeInvalidRequest {
			t.Fatalf("%s", out)
		}
	}
	_, err := NewProcessRunner(5*time.Second).Run(context.Background(), c, CallRequest{Function: "F", Args: []any{strings.Repeat("x", 1<<20)}})
	requireCode(t, err, CodeInvalidArguments)
}

func TestProtocolStoredVersionsAreValidatedOnLoad(t *testing.T) {
	dir := t.TempDir()
	e := testEngine(t, VMConfig{ContractStorageDir: dir})
	c := compileTestContract(t, t.TempDir(), `package main;func F(){}`)
	a, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".artifacts", c.ManifestSHA256, "code.json")
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor Artifact
	if err := json.Unmarshal(saved, &descriptor); err != nil {
		t.Fatal(err)
	}
	descriptor.ProtocolVersion = 0
	data, err := json.Marshal(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "F"})
	requireCode(t, err, CodeUnsupportedVersion)
	if err := json.Unmarshal(saved, &descriptor); err != nil {
		t.Fatal(err)
	}
	descriptor.ABI.Version = 99
	data, err = json.Marshal(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	_, err = e.Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "F"})
	requireCode(t, err, CodeUnsupportedABI)
}
