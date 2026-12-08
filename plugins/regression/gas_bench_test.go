package regression

import (
	"context"

	capapp "github.com/lengzhao/vm/cap/app"

	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"

	"testing"
	"time"
)

func benchEngine(b *testing.B) capapp.App {
	b.Helper()
	return testEngine(b, VMConfig{
		MaxGasLimit:          1000000,
		EnableSecurityChecks: true,
		EnableGasMetering:    true,
		ExecutionTimeout:     time.Second * 30,
		ContractStorageDir:   b.TempDir(),
	})
}

func BenchmarkExecuteAdd(b *testing.B) {
	engine := benchEngine(b)
	source := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		b.Fatalf("compile: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",

		Sender: "test"}},
	)
	if err != nil {
		b.Fatalf("deploy: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Add", Args: []any{int64(10), int64(20)}}); err != nil {
			b.Fatalf("execute: %v", err)
		}
	}
}

func BenchmarkExecuteLoop(b *testing.B) {
	engine := benchEngine(b)
	source := `package main

func Loop() int64 {
	sum := 0
	for i := 0; i < 100; i++ {
		sum = sum + i
	}
	return sum
}
`

	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		b.Fatalf("compile: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",

		Sender: "test"}},
	)
	if err != nil {
		b.Fatalf("deploy: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Loop"}); err != nil {
			b.Fatalf("execute: %v", err)
		}
	}
}

func BenchmarkEstimateGasStatic(b *testing.B) {
	engine := benchEngine(b)
	source := `
package main

import "github.com/lengzhao/vm/contractapi"

func Info() {
	contractapi.Log("InfoCalled", "ok", true)
}
`
	compiled, err := engine.Compile(context.Background(), source)
	if err != nil {
		b.Fatalf("compile: %v", err)
	}
	address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",

		Sender: "test"}},
	)
	if err != nil {
		b.Fatalf("deploy: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		est, err := engine.EstimateGas(context.Background(), address, "Info", nil)
		if err != nil {
			b.Fatalf("EstimateGas: %v", err)
		}
		if est.Estimated == 0 {
			b.Fatal("Estimated == 0")
		}
	}
}
