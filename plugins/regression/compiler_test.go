package regression

import (
	"context"

	"os"
	"strings"
	"testing"
)

func TestNewContractCompiler(t *testing.T) {
	compiler := testCompiler(t.TempDir(), true)
	if compiler == nil {
		t.Error("Expected ContractCompiler to be created, got nil")
	}
}

func TestCompilerCompile(t *testing.T) {
	dir := t.TempDir()
	compiler := testCompiler(dir, true)

	validCode := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	compiledContract, err := compiler.Compile(context.Background(), validCode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if compiledContract == nil {
		t.Fatal("Expected Artifact to be created, got nil")
	}
	if compiledContract.ABI == nil {
		t.Error("Expected ABI to be generated")
	}
	if compiledContract.CompileTime.IsZero() {
		t.Error("Expected CompileTime to be set")
	}
	if compiledContract.ExecutablePath == "" {
		t.Fatal("Expected ExecutablePath to be set")
	}
	if _, err := os.Stat(compiledContract.ExecutablePath); err != nil {
		t.Fatalf("Expected executable to exist: %v", err)
	}

	invalidCode := `package main

import "unsafe"

func Add(a, b int64) int64 {
	return a + b
}
`

	_, err = compiler.Compile(context.Background(), invalidCode)
	if err == nil {
		t.Error("Expected error for invalid code, got nil")
	}
}

func TestCompilerCompileExportedFunctions(t *testing.T) {
	dir := t.TempDir()
	compiler := testCompiler(dir, true)

	validCode := `package main

import "fmt"

func Add(a, b int64) int64 {
	return a + b
}

func GetBalance() int64 {
	return 1000
}

func Hello() {
	fmt.Println("hi")
}
`

	compiledContract, err := compiler.Compile(context.Background(), validCode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(compiledContract.ABI.Functions) != 3 {
		t.Errorf("Expected 3 functions in ABI, got %d", len(compiledContract.ABI.Functions))
	}

	names := make(map[string]bool)
	for _, fn := range compiledContract.ABI.Functions {
		names[fn.Name] = true
	}
	for _, want := range []string{"Add", "GetBalance", "Hello"} {
		if !names[want] {
			t.Errorf("Expected %s function in ABI", want)
		}
	}
}

func TestCompilerCompileWithMain(t *testing.T) {
	compiler := testCompiler(t.TempDir(), true)

	invalidContractCode := `package main

import "fmt"

func main() {
	fmt.Println("This should not be here")
}

func Add(a, b int64) int64 {
	return a + b
}
`

	_, err := compiler.Compile(context.Background(), invalidContractCode)
	if err == nil {
		t.Fatal("Expected error for contract with main function, got nil")
	}
	if !strings.Contains(err.Error(), "main function") {
		t.Errorf("Expected error message about main function, got %v", err)
	}
}
