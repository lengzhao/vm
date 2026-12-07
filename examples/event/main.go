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

	rt, err := vm.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer rt.Stop(context.Background())
	code, err := rt.App().Compile(ctx, `package main
import "github.com/lengzhao/vm/contractapi"
func Emit(){contractapi.Log("created","value",1)}`)
	if err != nil {
		return err
	}
	address, err := rt.App().Deploy(ctx, deployment.DeploymentRequest{Artifact: code, Input: deployment.DeploymentInput{ChainID: "example", Sender: "alice"}})
	if err != nil {
		return err
	}
	out, err := rt.App().Execute(ctx, execution.ExecutionRequest{Address: address, Function: "Emit", Args: nil})
	if err != nil {
		return err
	}
	fmt.Printf("events: %v\n", out.Events)
	return nil
}
