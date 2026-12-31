package execution_test

import (
	"context"
	"fmt"
	"testing"

	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/call"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/host"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/cap/runner"
	kernel "github.com/lengzhao/vm/plugins/execution"
	owned "github.com/lengzhao/vm/plugins/objects"
)

type probe struct {
	capabilities
	mode string
	runs int
}

func (p *probe) Get(ctx context.Context, a string) (*contract.Contract, error) {
	c, e := p.capabilities.Get(ctx, a)
	c.Artifact.ABI.Functions[0].View = !(a == "a" && p.mode == "writeView" || a == "b" && p.mode == "writeTarget")
	return c, e
}
func (p *probe) Run(ctx context.Context, _ *artifact.Artifact, _ runner.CallRequest) (*runner.CallResult, error) {
	p.runs++
	r := &runner.CallResult{Type: binary.Schema{Kind: "int64"}, Data: make([]byte, 8), GasConsumed: 12}
	o, _ := objects.ObjectsFromContext(ctx)
	switch p.mode {
	case "read":
		if r, e := o.Apply(ctx, objects.ObjectCommand{Op: "exists"}); e != nil || !r.Exists {
			return nil, fmt.Errorf("default exists: %v %v", r, e)
		}
		_, _ = o.Apply(ctx, objects.ObjectCommand{Op: "get", Key: "x"})
	case "set":
		_, _ = o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("changed")})
	case "delete":
		_, _ = o.Apply(ctx, objects.ObjectCommand{Op: "delete", Key: "x"})
	case "event":
		r.Events = []host.Event{{}}
	case "transfer", "create", "destroy":
		s, _ := objects.ObjectsFromContext(ctx)
		_, _ = s.Apply(ctx, objects.ObjectCommand{ID: "asset", Op: p.mode, Owner: "alice"})
	default:
		if p.runs == 1 {
			c, _ := call.ContractCallerFromContext(ctx)
			q := call.CrossCallRequest{ViewOnly: p.mode != "generic" && p.mode != "writeView", Address: "b", Function: "F", GasConsumed: protocol.GasCrossCall}
			if p.mode == "flush" {
				q.Events = []host.Event{{}}
			}
			_, _ = c.Call(ctx, q)
			r.GasConsumed += q.GasConsumed
		} else if p.mode == "writeView" {
			_, _ = o.Apply(ctx, objects.ObjectCommand{Op: "set", Key: "x", Value: []byte("changed")})
		}
	}
	return r, nil
}
func TestViewFrame(t *testing.T) {
	for _, mode := range []string{"read", "set", "delete", "event", "transfer", "create", "destroy", "flush", "writeView", "writeTarget", "generic", "nested"} {
		t.Run(mode, func(t *testing.T) {
			p := &probe{mode: mode}
			k, e := kernel.New(kernel.Config{MaxCallDepth: 4}, kernel.Deps{Binding: p, Contracts: p, Validator: p, Runner: p, Objects: owned.NewService(nil)})
			if e != nil {
				t.Fatal(e)
			}
			v := &view{value: []byte("old")}
			r, e := k.ExecuteTransaction(context.Background(), execution.ExecutionRequest{Address: "a", Function: "F"}, v)
			success := mode == "read" || mode == "nested"
			if !success {
				failure, ok := e.(*protocol.ExecutionError)
				if !ok || failure.Code != call.CodeCallFailure || failure.Message != "read-only frame violation" {
					t.Fatalf("expected read-only violation, got %v", e)
				}
			}
			runs := 1
			if mode == "nested" || mode == "writeView" {
				runs++
			}
			if (e == nil) != success || p.runs != runs || string(v.value) != "old" || r == nil || r.GasConsumed == 0 || !success && (r.Data != nil || len(r.Events) > 0) {
				t.Fatal(r, e, p.runs, string(v.value))
			}
		})
	}
}
