package execution

import (
	"context"
	"errors"
	"fmt"
	capobjects "github.com/lengzhao/vm/cap/objects"
	"io"
	"testing"

	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

type objectProbe struct {
	value []byte
	calls int
	err   error
}

func (p *objectProbe) Close()     {}
func (p *objectProbe) Err() error { return p.err }
func (p *objectProbe) Apply(_ context.Context, c capobjects.ObjectCommand) (capobjects.ObjectReply, error) {
	p.calls++
	if err := c.Charge(capprotocol.ReadExtra(len(p.value))); err != nil {
		return capobjects.ObjectReply{}, err
	}
	return capobjects.ObjectReply{Value: p.value, Exists: true}, p.err
}
func TestObjectRPCBudgetsAndBackendFailure(t *testing.T) {
	for _, mode := range []string{"calls", "reply-bytes", "backend", "unavailable", "gas-limit"} {
		t.Run(mode, func(t *testing.T) {
			probe := &objectProbe{}
			sentinel := errors.New("backend down")
			output := &objectOutput{boundedOutput: boundedOutput{limit: 1 << 20, cancel: func() {}}, ctx: context.Background(), reply: io.Discard, gasFloor: 10}
			if mode == "reply-bytes" {
				probe.value = make([]byte, 64<<10)
			}
			if mode == "backend" {
				probe.err = sentinel
			}
			if mode != "unavailable" {
				output.ctx = capobjects.WithObjects(output.ctx, probe)
			}
			if mode == "gas-limit" {
				output.gasLimit = 14
			}
			want := capprotocol.CodeInvalidResponse
			if mode == "reply-bytes" {
				want = capprotocol.CodeOutputLimit
			}
			if mode == "backend" || mode == "unavailable" {
				want = caphost.CodeStateFailure
			}
			if mode == "gas-limit" {
				want = capprotocol.CodeGasLimitExceeded
			}
			for i := 1; i <= caphost.MaxObjectCalls+1; i++ {
				frame := fmt.Sprintf("{\"version\":5,\"type\":\"object\",\"op\":\"get\",\"key\":\"x\",\"gas\":%d}\n", 10+i*6+(i-1)*int(capprotocol.ReadExtra(len(probe.value))))
				if err := output.handle([]byte(frame)); err != nil {
					break
				}
			}
			var ee *capprotocol.ExecutionError
			if !errors.As(output.err, &ee) || ee.Code != want {
				t.Fatalf("err=%v", output.err)
			}
			if mode == "backend" && !errors.Is(output.err, sentinel) {
				t.Fatal("lost backend cause")
			}
			if mode == "calls" && probe.calls != caphost.MaxObjectCalls {
				t.Fatalf("calls=%d", probe.calls)
			}
			if mode == "gas-limit" && probe.calls != 0 {
				t.Fatal("over-budget callback invoked")
			}
		})
	}
}
