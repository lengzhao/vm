// A configured VM assembled entirely through PluginKit.
package main

import (
	"context"
	"fmt"
	binary "github.com/lengzhao/binary"
	"log"
	"os"

	"github.com/lengzhao/vm/assembly"

	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	_ "github.com/lengzhao/vm/plugins/all"
)

func main() {
	path := "presets/default.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	file, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	rt, err := assembly.Load(context.Background(), file)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := rt.Stop(context.Background()); err != nil {
			log.Print(err)
		}
	}()
	if err := run(rt); err != nil {
		log.Print(err)
	}
}
func run(rt *assembly.Runtime) error {
	c, err := rt.App().Compile(context.Background(), "package main\n\nfunc Add(a, b int64) int64 { return a + b }\n")
	if err != nil {
		return err
	}
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		return err
	}
	result, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Add", Args: []any{int64(2), int64(3)}})
	if err != nil {
		return err
	}
	var sum int64
	if err := binary.NewCodec(nil).Unmarshal(result.Data, &sum); err != nil {
		return err
	}
	fmt.Println(sum)
	return nil
}
