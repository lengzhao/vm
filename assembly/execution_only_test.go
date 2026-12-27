package assembly_test

import (
	"context"
	"github.com/lengzhao/vm/abi"
	capcontract "github.com/lengzhao/vm/cap/contract"
	"testing"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/assembly"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/execution"
)

type executionArtifacts struct{}

func (executionArtifacts) Get(_ context.Context, address string) (*capcontract.Contract, error) {
	return &capcontract.Contract{Address: address, Artifact: &artifact.Artifact{ABI: &abi.ABI{Version: abi.SchemaVersion, Functions: []abi.Function{{View: new(bool), Name: "Answer", Outputs: []abi.Parameter{{Type: "int64"}}}}}}}, nil
}
func (executionArtifacts) ValidateArtifact(context.Context, *artifact.Artifact) error {
	return nil
}
func init() {
	pluginkit.Register("test/execution-artifacts", func() (executionArtifacts, error) { return executionArtifacts{}, nil })
}
func TestExecutionOnlyGraphHasNoBuildDependencies(t *testing.T) {
	cfg := assembly.Config{Root: "execute", Plugins: map[string]any{
		"state":     map[string]any{"use": "state/memory"},
		"contracts": map[string]any{"use": "test/execution-artifacts"},
		"runner":    map[string]any{"use": "test/answer"},
		"kernel":    map[string]any{"use": "execution/default", "deps": map[string]any{"contracts": "contracts", "validator": "contracts", "binding": "contracts", "runner": "runner"}},
		"execute":   map[string]any{"use": "executor/default", "deps": map[string]any{"state": "state", "kernel": "kernel"}},
	}}
	service, rt, err := assembly.BuildAs[execution.Executor](context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	out, err := service.Execute(context.Background(), execution.ExecutionRequest{Address: "a", Function: "Answer"})
	if err != nil || string(out.Data) !=
		encoded(t, int64(42)) {
		t.Fatal(out, err)
	}
	if rt.App() != nil {
		t.Fatal("execution root unexpectedly requires application facade")
	}
}

func (executionArtifacts) ValidateContract(context.Context, *capcontract.Contract) error { return nil }
