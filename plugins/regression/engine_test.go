package regression

import (
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"

	"context"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lengzhao/vm/abi"
)

func TestCompile(t *testing.T) {
	dir := t.TempDir()
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	}

	engine := testEngine(t, config)

	sourceCode := `
package main

func Hello() string {
	return "Hello, World!"
}
`
	compiledContract, err := engine.Compile(context.Background(), sourceCode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if compiledContract == nil {
		t.Fatal("Expected Artifact to be created")
	}
	if compiledContract.ExecutablePath == "" {
		t.Fatal("Expected executable path to be generated")
	}
	if _, err := os.Stat(compiledContract.ExecutablePath); err != nil {
		t.Fatalf("Expected executable file to exist: %v", err)
	}

	_, err = engine.Compile(context.Background(), "")
	if err == nil {
		t.Error("Expected error for empty source code, got nil")
	}

	unsafeCode := `
package main

import "unsafe"

func Hello() string {
	return "Hello, World!"
}
`
	_, err = engine.Compile(context.Background(), unsafeCode)
	if err == nil {
		t.Error("Expected error for unsafe import, got nil")
	}
}

func TestGenerateABI(t *testing.T) {
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
	}

	engine := testEngine(t, config)

	sourceCode := `package main

func Add(a, b int64) int64 {
	return a + b
}

func GetBalance() int64 {
	return 1000
}
`

	contractABI, err := engine.GenerateABI(context.Background(), sourceCode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if contractABI == nil {
		t.Fatal("Expected ABI to be generated")
	}
	if len(contractABI.Functions) != 2 {
		t.Errorf("Expected 2 functions, got %d", len(contractABI.Functions))
	}

	_, err = engine.GenerateABI(context.Background(), "")
	if err == nil {
		t.Error("Expected error for empty source code, got nil")
	}

	unsafeCode := `
package main

import "unsafe"

func Hello() {}
`
	_, err = engine.GenerateABI(context.Background(), unsafeCode)
	if err == nil {
		t.Error("Expected error for unsafe import, got nil")
	}
}

func TestDeploy(t *testing.T) {
	dir := t.TempDir()
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	}

	engine := testEngine(t, config)

	execPath := filepath.Join(dir, "test_exec")
	if err := os.WriteFile(execPath, []byte("#!/bin/sh\necho test"), 0755); err != nil {
		t.Fatalf("failed to write exec: %v", err)
	}

	placeholderABI := abiPlaceholder()
	contract := &Artifact{ProtocolVersion: ProtocolVersion,
		ExecutablePath: execPath,
		ABI:            placeholderABI,
		SourceHash:     "test_hash",
	}

	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: sealedTestArtifact(t, contract), Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if address == "" {
		t.Error("Expected contract address to be generated")
	}

	_, err = engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: nil, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err == nil {
		t.Error("Expected error for nil contract, got nil")
	}

	_, err = engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: &Artifact{ProtocolVersion: ProtocolVersion, ExecutablePath: ""}, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err == nil {
		t.Error("Expected error for empty executable path, got nil")
	}
}

func TestExecuteEndToEnd(t *testing.T) {
	dir := t.TempDir()
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	}

	engine := testEngine(t, config)

	sourceCode := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	compiled, err := engine.Compile(context.Background(), sourceCode)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	result, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Add", Args: []any{int64(10), int64(20)}})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if string(result.Data) !=
		encoded(t, int64(30)) {
		t.Fatalf("expected result 30, got %s", string(result.Data))
	}

	if result.GasConsumed < 10 {
		t.Fatalf("expected gas consumed >= 10, got %d", result.GasConsumed)
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: "", Function: "Add", Args: []any{int64(1), int64(2)}})
	if err == nil {
		t.Error("Expected error for empty contract address, got nil")
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "", Args: []any{int64(1), int64(2)}})
	if err == nil {
		t.Error("Expected error for empty function name, got nil")
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: "missing", Function: "Add", Args: []any{int64(1), int64(2)}})
	if err == nil {
		t.Error("Expected error for missing contract, got nil")
	}
}

func TestContractManagement(t *testing.T) {
	dir := t.TempDir()
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	}

	engine := testEngine(t, config)

	sourceCode := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	compiledContract, err := engine.Compile(context.Background(), sourceCode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiledContract, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	retrievedContract, err := engine.Get(context.Background(), address)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if retrievedContract.Address != address {
		t.Errorf("Expected contract address %s, got %s", address, retrievedContract.Address)
	}

	retrievedABI := retrievedContract.ABI
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(retrievedABI.Functions) != 1 {
		t.Errorf("Expected 1 function, got %d", len(retrievedABI.Functions))
	}
}

func TestSecurityReview(t *testing.T) {
	dir := t.TempDir()
	config := VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	}

	engine := testEngine(t, config)

	validCode := `package main

import "fmt"

func Hello() {
	fmt.Println("Hello, World!")
}

func Add(a, b int64) int64 {
	return a + b
}
`

	_, err := engine.Compile(context.Background(), validCode)
	if err != nil {
		t.Fatalf("Expected no error for valid code, got %v", err)
	}

	unsafeCode := `
package main

import "unsafe"

func Hello() {}
`
	_, err = engine.Compile(context.Background(), unsafeCode)
	if err == nil {
		t.Error("Expected error for unsafe import, got nil")
	}

	disallowedCode := `
package main

import "os"

func Hello() {}
`
	_, err = engine.Compile(context.Background(), disallowedCode)
	if err == nil {
		t.Error("Expected error for disallowed import, got nil")
	}

	withMain := `package main

func main() {}

func Add(a, b int64) int64 { return a + b }
`

	_, err = engine.Compile(context.Background(), withMain)
	if err == nil || !strings.Contains(err.Error(), "main function") {
		t.Fatalf("Expected main function error, got %v", err)
	}
}

func TestExecuteGasLimitExceeded(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          25,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 10,
		ContractStorageDir:   dir,
	})

	source := `package main

func Loop() int64 {
	sum := 0
	for i := 0; i < 1000; i++ {
		sum = sum + i
	}
	return int64(sum)
}
`

	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Loop"})
	if err == nil {
		t.Fatal("expected gas limit exceeded")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "gas") {
		t.Fatalf("expected gas error, got %v", err)
	}
}

func TestExecuteTimeout(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     200 * time.Millisecond,
		ContractStorageDir:   dir,
	})

	source := `
package main

import "time"

func Hang() {
	time.Sleep(5 * time.Second)
}
`
	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Hang"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestExecuteUnknownFunctionAndBadArgs(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 10,
		ContractStorageDir:   dir,
	})

	source := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "NoSuch"})
	if err == nil || !strings.Contains(err.Error(), "unknown function") {
		t.Fatalf("expected unknown function error, got %v", err)
	}

	_, err = engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Add", Args: []any{"not-int", int64(2)}})
	if err == nil {
		t.Fatal("expected invalid arg error")
	}
}

func TestExecuteMultipleReturnValues(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 10,
		ContractStorageDir:   dir,
	})

	source := `package main

func GetUserDetails(id int64) GetUserDetailsResult {
	return GetUserDetailsResult{"User", id * 100, true}
}

type GetUserDetailsResult struct {
	Out0 string
	Out1 int64
	Out2 bool
}
`
	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	result, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "GetUserDetails", Args: []any{int64(7)}})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if string(result.Data) != encoded(t, struct {
		Out0 string
		Out1 int64
		Out2 bool
	}{"User", 700, true}) {
		t.Fatalf("unexpected result: %s", string(result.Data))
	}
}

func TestExecuteWithHostContext(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	})

	source := `package main

import "github.com/lengzhao/vm/contractapi"

func Info() InfoResult {
	contractapi.Log("InfoCalled", "sender", contractapi.Sender())
	return InfoResult{contractapi.BlockHeight(), contractapi.Sender(), contractapi.ContractAddress()}
}

type InfoResult struct {
	Out0 uint64
	Out1 string
	Out2 string
}
`
	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	host := &MemoryHost{
		Height:   0, // 零值也应注入
		Time:     1700000001,
		From:     "alice",
		Contract: Address(address),
	}
	result, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Info", CallContext: &CallContext{Host: host}})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if !strings.Contains(string(result.Data), "0") || !strings.Contains(string(result.Data), "alice") {
		t.Fatalf("unexpected data: %s", string(result.Data))
	}
	if len(result.Events) != 1 || result.Events[0].Name != "InfoCalled" {
		t.Fatalf("unexpected events: %+v", result.Events)
	}
	// 事件以 ExecuteResult 为准，不再回放到 Host.Log，避免重复
	if len(host.Events) != 0 {
		t.Fatalf("expected no host.Log replay, got %d", len(host.Events))
	}
}

func TestEstimateGasStaticAndDryRun(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   dir,
	})

	source := `package main

import "github.com/lengzhao/vm/contractapi"

func Info() InfoResult {
	contractapi.Log("InfoCalled", "sender", contractapi.Sender())
	return InfoResult{contractapi.BlockHeight(), contractapi.Sender(), contractapi.ContractAddress()}
}

type InfoResult struct {
	Out0 uint64
	Out1 string
	Out2 string
}
`
	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	if _, err := engine.EstimateGas(context.Background(), address, "Info", nil); err == nil || !strings.Contains(err.Error(), "dry_run") {
		t.Fatalf("dynamic codec estimated statically: %v", err)
	}

	host := &MemoryHost{
		Height:   42,
		Time:     1700000001,
		From:     "alice",
		Contract: Address(address),
	}
	dry, err := engine.EstimateGas(context.Background(), address, "Info", &EstimateOptions{
		DryRun:  true,
		CallCtx: &CallContext{Host: host},
	})
	if err != nil {
		t.Fatalf("dry-run EstimateGas: %v", err)
	}
	if dry.Mode != "dry_run" {
		t.Fatalf("dry Mode=%q want dry_run", dry.Mode)
	}
	if dry.Estimated == 0 {
		t.Fatal("dry Estimated want > 0")
	}

	_, err = engine.EstimateGas(context.Background(), address, "NoSuch", nil)
	if err == nil {
		t.Fatal("expected error for unknown function")
	}
}

func TestEstimateGasMissingProfile(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 10,
		ContractStorageDir:   dir,
	})

	_, err := engine.EstimateGas(context.Background(), "deadbeef", "Info", nil)
	if err == nil {
		t.Fatal("expected error for missing gas profile")
	}
}

func TestCompileUsesCache(t *testing.T) {
	dir := t.TempDir()
	compiler := testCompiler(dir, true)
	source := `package main

func Add(a, b int64) int64 { return a + b }
`
	first, err := compiler.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("first compile: %v", err)
	}
	info1, err := os.Stat(first.ExecutablePath)
	if err != nil {
		t.Fatal(err)
	}

	second, err := compiler.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("second compile: %v", err)
	}
	if first.ExecutablePath != second.ExecutablePath {
		t.Fatalf("expected cached path, got %s vs %s", first.ExecutablePath, second.ExecutablePath)
	}
	info2, err := os.Stat(second.ExecutablePath)
	if err != nil {
		t.Fatal(err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatal("expected executable mtime unchanged on cache hit")
	}
}

func abiPlaceholder() *abi.ABI {
	return &abi.ABI{Version: abi.SchemaVersion,
		PackageName: "test",
		Functions: []abi.Function{
			{View: new(bool), Name: "TestFunc"},
		},
	}
}
