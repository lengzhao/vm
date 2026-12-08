package regression

import (
	capdeployment "github.com/lengzhao/vm/cap/deployment"

	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeployRealArtifactAndExecute(t *testing.T) {
	buildDir := t.TempDir()
	storeDir := t.TempDir()

	compiler := testCompiler(buildDir, true)
	compiled, err := compiler.Compile(context.Background(), `package main

func Add(a, b int64) int64 {
	return a + b
}
`,
	)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	if _, err := os.Stat(compiled.ExecutablePath); err != nil {
		t.Fatalf("executable missing: %v", err)
	}

	manager := testEngine(t, VMConfig{ContractStorageDir: storeDir, EnableSecurityChecks: true})
	address, err := manager.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	loaded, err := manager.Get(context.Background(), address)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.ExecutablePath == "" {
		t.Fatal("expected executable path after deploy")
	}
	if _, err := os.Stat(loaded.ExecutablePath); err != nil {
		t.Fatalf("deployed executable missing: %v", err)
	}
	if filepath.Dir(loaded.ExecutablePath) != filepath.Join(storeDir, ".artifacts", compiled.ManifestSHA256) {
		t.Fatalf("expected executable in artifact CAS, got %s", loaded.ExecutablePath)
	}

	runner := NewProcessRunner(5 * time.Second)
	result, err := runner.Run(context.Background(), loaded.Artifact, CallRequest{
		Function: "Add",
		Args:     []interface{}{int64(2), int64(5)},
	})
	if err != nil {
		t.Fatalf("execute after deploy failed: %v", err)
	}
	if string(result.Data) !=
		encoded(t, int64(7)) {
		t.Fatalf("expected 7, got %s", string(result.Data))
	}
}

func TestDeployPersistsGasProfile(t *testing.T) {
	buildDir := t.TempDir()
	storeDir := t.TempDir()

	source := `package main

import "github.com/lengzhao/vm/contractapi"

func Add(a, b int64) int64 {
	return a + b
}

func Info() string {
	contractapi.Log("info", "k", "v")
	return "ok"
}
`

	compiler := testCompiler(buildDir, true)
	compiled, err := compiler.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	if compiled.GasProfile == nil {
		t.Fatal("expected GasProfile on Artifact")
	}
	if _, ok := compiled.GasProfile.Functions["Add"]; !ok {
		t.Fatal("expected Add in compiled GasProfile")
	}
	if _, ok := compiled.GasProfile.Functions["Info"]; !ok {
		t.Fatal("expected Info in compiled GasProfile")
	}

	manager := testEngine(t, VMConfig{ContractStorageDir: storeDir, EnableSecurityChecks: true})
	address, err := manager.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: compiled, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test"}},
	)
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}

	// Reopen through a fresh store to prove the immutable descriptor retained the profile.
	fresh := testEngine(t, VMConfig{ContractStorageDir: storeDir, EnableSecurityChecks: true})

	loadedArtifact, err := fresh.Get(context.Background(), address)
	if err != nil {
		t.Fatalf("reloaded artifact: %v", err)
	}
	loaded := loadedArtifact.GasProfile
	if loaded == nil {
		t.Fatal("reloaded artifact lost gas profile")
	}
	if _, ok := loaded.Functions["Add"]; !ok {
		t.Fatal("reloaded profile missing Add")
	}
	if _, ok := loaded.Functions["Info"]; !ok {
		t.Fatal("reloaded profile missing Info")
	}
}

func TestCompileUsesCacheStillBuildsGasProfile(t *testing.T) {
	buildDir := t.TempDir()
	compiler := testCompiler(buildDir, true)

	source := `package main

func Add(a, b int64) int64 {
	return a + b
}
`

	first, err := compiler.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("first compile: %v", err)
	}
	if first.GasProfile == nil {
		t.Fatal("first compile: expected GasProfile")
	}

	second, err := compiler.Compile(context.Background(), source)
	if err != nil {
		t.Fatalf("cache-hit compile: %v", err)
	}
	if second.GasProfile == nil {
		t.Fatal("cache-hit compile: expected GasProfile rebuilt from source")
	}
	if _, ok := second.GasProfile.Functions["Add"]; !ok {
		t.Fatal("cache-hit compile: expected Add in GasProfile")
	}
	if second.ExecutablePath != first.ExecutablePath {
		t.Fatalf("expected cache hit path %s, got %s", first.ExecutablePath, second.ExecutablePath)
	}
}
