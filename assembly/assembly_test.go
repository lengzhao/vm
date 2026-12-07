package assembly_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/assembly"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caprunner "github.com/lengzhao/vm/cap/runner"
	_ "github.com/lengzhao/vm/plugins/all"
)

type testConfig struct{}
type answerRunner struct{}

func (*answerRunner) Run(context.Context, *capartifact.Artifact, caprunner.CallRequest) (*caprunner.CallResult, error) {
	return &caprunner.CallResult{Data: json.RawMessage(`42`), GasConsumed: 7}, nil
}
func init() {
	pluginkit.Register("test/answer", func(testConfig) (caprunner.Runner, error) { return &answerRunner{}, nil })
}

func TestDefaultPipeline(t *testing.T) {
	rt, err := assembly.Build(context.Background(), assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 100}))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\nfunc Add(a,b int) int { return a+b }")
	if err != nil {
		t.Fatal(err)
	}
	address, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Add", Args: []any{2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if string(data.Data) != "5" {
		t.Fatalf("got %s", data.Data)
	}
}

func TestReplaceRunner(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["runner"] = map[string]any{"use": "test/answer"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\nfunc Answer() int {return 1}")
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Answer"})
	if err != nil || string(got.Data) != "42" {
		t.Fatalf("%s %v", got.Data, err)
	}
}

func TestInvalidGraphs(t *testing.T) {
	for _, mode := range []string{"missing", "cycle", "type", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
			switch mode {
			case "missing":
				delete(cfg.Plugins, "compiler")
			case "cycle":
				cfg.Plugins["runner"] = map[string]any{"use": "test/cycle", "deps": map[string]any{"runner": "runner"}}
			case "type":
				cfg.Plugins["runner"] = map[string]any{"use": "abi/go"}
			case "unknown":
				cfg.Plugins["runner"] = map[string]any{"use": "missing/plugin"}
			}
			if rt, err := assembly.Build(context.Background(), cfg); err == nil {
				rt.Stop(context.Background())
				t.Fatal("invalid graph accepted")
			}
		})
	}
}

func TestLoadRejectsMalformedConfig(t *testing.T) {
	for _, s := range []string{"root: engine\nplugins: {}\nextra: true", "root: x\nplugins: {}\n---\nroot: y", "root: x", strings.Repeat(" ", assembly.MaxConfigBytes+1)} {
		if _, err := assembly.Load(context.Background(), strings.NewReader(s)); err == nil {
			t.Fatal("invalid YAML accepted")
		}
	}
}
func TestCanceledBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := assembly.Build(ctx, assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})); err == nil {
		t.Fatal("canceled build accepted")
	}
}

func TestDefaultPresetLoads(t *testing.T) {
	data, err := os.ReadFile("../presets/default.yaml")
	if err != nil {
		t.Fatal(err)
	}
	yaml := strings.ReplaceAll(string(data), "./contracts", t.TempDir())
	rt, err := assembly.Load(context.Background(), strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\nfunc Add(a,b int)int{return a+b}")
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Add", Args: []any{2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out.Data) != "5" || out.GasConsumed == 0 {
		t.Fatalf("preset execution: %+v", out)
	}
}
