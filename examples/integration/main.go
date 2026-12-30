// Run with presets/objects.yaml for trusted development, or with a configured
// presets/objects-docker.yaml for isolated build and execution.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"time"

	binary "github.com/lengzhao/binary"
	capapp "github.com/lengzhao/vm/cap/app"

	yaml "gopkg.in/yaml.v3"

	"github.com/lengzhao/vm/assembly"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	_ "github.com/lengzhao/vm/plugins/all"
)

const source = `package main
import "github.com/lengzhao/vm/contractapi"
func Create(id string) error {
 o,e:=contractapi.CreateObject(id);if e!=nil{return e}
 if e=o.Set("value",[]byte("hello"));e!=nil{return e}
 contractapi.Log("Created","id",id);return nil
}
func Read(id string)(string,error){v,_,e:=contractapi.OpenObject(id).Get("value");return string(v),e}
`

func main() {
	path := "presets/objects.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	data, err := os.ReadFile(path)
	var cfg assembly.Config
	if err == nil {
		err = yaml.Unmarshal(data, &cfg)
	}
	if err == nil {
		err = run(context.Background(), cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type services struct {
	App          capapp.App                        `json:"vm"`
	Batch        capbatch.RecoverableBatchExecutor `json:"batch"`
	Dependencies []any                             `json:"dependencies"`
}

func stop(rt *assembly.Lifecycle) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return rt.Stop(ctx)
}
func run(ctx context.Context, cfg assembly.Config) (err error) {
	first, rt, err := assembly.BuildServices[services](ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stop(rt)) }()
	c, err := first.App.Compile(ctx, source)
	if err != nil {
		return err
	}
	address, err := first.App.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "integration-demo", Sender: "alice", Nonce: 0}})
	if err != nil {
		return err
	}
	// This demo declares a trusted identity. A real host verifies signatures and
	// nonce BEFORE constructing CallContext; the VM does not authenticate alice.
	sender := caphost.Address("alice")
	cc := &caphost.CallContext{Sender: &sender}
	request := capbatch.RecoverableBatchRequest{ID: "demo-" + address, Calls: []capexecution.ExecutionRequest{
		{Address: address, Function: "Create", Args: []any{"greeting"}, CallContext: cc},
		{Address: address, Function: "Read", Args: []any{"greeting"}, CallContext: cc},
	}}
	batch := first.Batch
	result, err := batch.ExecuteRecoverableBatch(ctx, request)
	if err != nil {
		return err
	}
	if err = validate(result); err != nil {
		return err
	}
	// Preserve the complete request and artifacts alongside the database in a real
	// application. Receipt events are deduplicated by batch ID + item + event index.
	for i, item := range result {
		for j, event := range item.Result.Events {
			fmt.Printf("event key=%s/%d/%d name=%s\n", request.ID, i, j, event.Name)
		}
	}
	if err = stop(rt); err != nil {
		return err
	}
	second, reopened, err := assembly.BuildServices[services](ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stop(reopened)) }()
	replay, err := second.Batch.ExecuteRecoverableBatch(ctx, request)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(result, replay) {
		return fmt.Errorf("replayed receipts differ")
	}
	var read string
	if err := binary.NewCodec(nil).Unmarshal(result[1].Result.Data, &read); err != nil {
		return err
	}
	fmt.Printf("read=%s; reopened and replayed %d receipts\n", read, len(replay))
	return nil
}
func validate(items []capbatch.BatchItemResult) error {
	if len(items) != 2 {
		return fmt.Errorf("expected two receipts")
	}
	for i, item := range items {
		if item.Err != nil {
			return fmt.Errorf("item %d: %w", i, item.Err)
		}
		if item.Result == nil {
			return fmt.Errorf("item %d has no result", i)
		}
	}
	var value string
	if e := binary.NewCodec(nil).Unmarshal(items[1].Result.Data, &value); e != nil {
		return e
	}
	if value != "hello" {
		return fmt.Errorf("unexpected read: %s", items[1].Result.Data)
	}
	return nil
}
