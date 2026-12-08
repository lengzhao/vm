package regression

import (
	capexecution "github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/plugins/deployment"

	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capdeployment "github.com/lengzhao/vm/cap/deployment"
)

func TestLocalDeploymentIsDeterministicAndIdempotent(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
	c, err := e.Compile(context.Background(), "package main\n\nfunc F() int64 { return 7 }\n")
	if err != nil {
		t.Fatal(err)
	}
	first, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
		Sender: "test",
	}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("same deployment changed address: %s != %s", first, second)
	}
}

func TestExplicitDeploymentPredictsAddressAcrossStores(t *testing.T) {
	source := compileTestContract(t, t.TempDir(), "package main\n\nfunc F() int64 { return 7 }\n")
	originalPath := source.ExecutablePath
	input := capdeployment.DeploymentInput{ChainID: "chain-A", Sender: "alice", Nonce: 42, Salt: [32]byte{7}}
	predicted, err := deployment.DeriveAddress(input, source.ManifestSHA256)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		engine := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
		address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: source, Input: input})
		if err != nil {
			t.Fatal(err)
		}
		if address != predicted {
			t.Fatalf("node address differs: %s", address)
		}
		if source.ExecutablePath != originalPath {
			t.Fatal("native deployment mutated producer artifact")
		}
		loaded, err := engine.Get(context.Background(), address)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Deployment == nil || loaded.Deployment.Input != input || loaded.Deployment.ArtifactSHA256 != source.ManifestSHA256 {
			t.Fatal("deployment input lost")
		}
		result, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "F"})
		if err != nil || string(result.Data) !=
			encoded(t, int64(7)) {
			t.Fatalf("deployed artifact did not run: %v %v", result, err)
		}
	}
}
func TestDeploymentRecordTamperingRejected(t *testing.T) {
	for _, target := range []string{"nonce", "sender", "artifact", "missing", "version"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			engine := testEngine(t, VMConfig{ContractStorageDir: dir})
			c, err := engine.Compile(context.Background(), "package main\n\nfunc F() int64 { return 7 }\n")
			if err != nil {
				t.Fatal(err)
			}
			address, err := engine.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "deployments", address+".json")
			bytes, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var metadata struct {
				Address    string                          `json:"address"`
				ArtifactID string                          `json:"artifact_id"`
				Deployment *capdeployment.DeploymentRecord `json:"deployment"`
			}
			if err := json.Unmarshal(bytes, &metadata); err != nil {
				t.Fatal(err)
			}
			switch target {
			case "nonce":
				metadata.Deployment.Input.Nonce++
			case "sender":
				metadata.Deployment.Input.Sender = "mallory"
			case "artifact":
				metadata.Deployment.ArtifactSHA256 = strings.Repeat("a", 64)
			case "missing":
				metadata.Deployment = nil
			case "version":
				metadata.Deployment.Version = 99
			}
			bytes, err = json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, bytes, 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Get(context.Background(), address); err == nil {
				t.Fatal("tampered deployment loaded")
			}
			if _, err := engine.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "F"}); err == nil {
				t.Fatal("tampered deployment executed")
			}
		})
	}
}
func TestCanceledExplicitDeploymentHasNoRecord(t *testing.T) {
	dir := t.TempDir()
	engine := testEngine(t, VMConfig{ContractStorageDir: dir})
	c := compileTestContract(t, t.TempDir(), "package main\n\nfunc F() int64 { return 7 }\n")
	input := capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}
	expected, err := deployment.DeriveAddress(input, c.ManifestSHA256)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: input}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "deployments", expected+".json")); !os.IsNotExist(err) {
		t.Fatal("canceled deployment created a record")
	}
}
