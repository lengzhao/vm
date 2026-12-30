package assembly_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/lengzhao/vm"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/pluginkit/build"

	"github.com/lengzhao/vm/assembly"

	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capstate "github.com/lengzhao/vm/cap/state"
	stateplugin "github.com/lengzhao/vm/plugins/state"
)

type beginOnlyState struct {
	backend capstate.StateStore
	begins  atomic.Int64
}

func (s *beginOnlyState) Begin(ctx context.Context) (capstate.StateTransaction, error) {
	s.begins.Add(1)
	return s.backend.Begin(ctx)
}
func init() {
	pluginkit.Register("test/begin-only-state", func(testConfig) (capstate.StateStore, error) {
		s, err := stateplugin.New(stateplugin.Config{})
		return &beginOnlyState{backend: s}, err
	})
}
func TestEngineAcceptsBeginOnlyStatePlugin(t *testing.T) {
	ctx := context.Background()
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["state"] = map[string]any{"use": "test/begin-only-state"}
	rt, err := vm.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(ctx)
	c, err := rt.App().Compile(ctx, `package main;import "github.com/lengzhao/vm/contractapi";func F()error{return contractapi.DefaultObject().Set("x",[]byte("y"))}`)
	if err != nil {
		t.Fatal(err)
	}
	address, err := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.App().Execute(ctx, capexecution.ExecutionRequest{Address: address, Function: "F"}); err != nil {
		t.Fatal(err)
	}
	s, ok := build.GetByID[*beginOnlyState](rt.Result, "state")
	if !ok || s.begins.Load() != 1 {
		t.Fatal("engine did not use minimal state plugin")
	}
	tx, err := s.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	value, exists, err := tx.Get(ctx, capstate.StateKey{Contract: caphost.Address(address), Key: "x"})
	if err != nil || !exists || string(value) != "y" {
		t.Fatalf("state=%q %v %v", value, exists, err)
	}
}
