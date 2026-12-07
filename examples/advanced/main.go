package main

import (
	"context"
	"fmt"
	"github.com/lengzhao/vm"
	"github.com/lengzhao/vm/assembly"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/execution"
	_ "github.com/lengzhao/vm/plugins/all"
	"log"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx := context.Background()
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: "./contracts", EnableSecurityChecks: true, EnableGasMetering: true, MaxGasLimit: 1000000})
	cfg.Plugins["compiler"].(map[string]any)["use"] = "compiler/wasip1"
	cfg.Plugins["runner"] = map[string]any{"use": "runner/wazero"}
	cfg.Plugins["validator"].(map[string]any)["config"] = map[string]any{"targetOS": "wasip1", "targetArch": "wasm"}
	rt, err := vm.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer rt.Stop(context.Background())
	code, err := rt.App().Compile(ctx, "package main\nfunc Add(a,b int)int{return a+b}")
	if err != nil {
		return err
	}
	address, err := rt.App().Deploy(ctx, deployment.DeploymentRequest{Artifact: code, Input: deployment.DeploymentInput{ChainID: "example", Sender: "alice"}})
	if err != nil {
		return err
	}
	out, err := rt.App().Execute(ctx, execution.ExecutionRequest{Address: address, Function: "Add", Args: []any{2, 3}})
	if err != nil {
		return err
	}
	fmt.Println(string(out.Data))
	return nil
}
