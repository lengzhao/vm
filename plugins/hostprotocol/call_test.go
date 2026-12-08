package execution

import (
	"context"
	"encoding/json"
	"errors"
	binary "github.com/lengzhao/binary"
	"io"
	"strings"
	"testing"

	capcall "github.com/lengzhao/vm/cap/call"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
)

type crossProbe struct {
	request capcall.CrossCallRequest
	result  *caprunner.CallResult
	err     error
	calls   int
}

func (p *crossProbe) Call(_ context.Context, req capcall.CrossCallRequest) (*caprunner.CallResult, error) {
	p.calls++
	p.request = req
	return p.result, p.err
}
func TestCrossRPCRejectsInvalidFramesBeforeDispatch(t *testing.T) {
	for _, frame := range []string{
		`{"version":2,"type":"call","address":"child","function":"F","args":[],"gas":20}`,
		`{"version":4,"type":"call","address":"child","function":"F","args":[],"gas":19}`,
		`{"version":4,"type":"call","address":"child","function":"F","args":[]}`,
		`{"version":4,"type":"call","address":"child","function":"F","args":null,"gas":20}`,
		`{"version":4,"type":"call","address":"child","function":"F","args":[],"gas":20,"sender":"spoof"}`,
	} {
		t.Run(frame, func(t *testing.T) {
			probe := &crossProbe{}
			ctx := capcall.WithContractCaller(context.Background(), probe)
			o := objectOutput{ctx: ctx, reply: io.Discard, gasFloor: 10, boundedOutput: boundedOutput{cancel: func() {}}}
			err := o.handleCall([]byte(frame))
			var ee *capprotocol.ExecutionError
			if !errors.As(o.err, &ee) || ee.Code != capprotocol.CodeInvalidResponse || probe.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, probe.calls)
			}
		})
	}
}
func TestCrossRPCResultGasErrorsAndReplyBudget(t *testing.T) {
	for _, mode := range []string{"success", "backend", "overflow", "budget", "reply-bytes", "bad-result"} {
		t.Run(mode, func(t *testing.T) {
			sentinel := errors.New("child failed")
			probe := &crossProbe{result: &caprunner.CallResult{Data: []byte{7, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}, GasConsumed: 11}}
			ctx := capcall.WithContractCaller(context.Background(), probe)
			o := objectOutput{ctx: ctx, reply: io.Discard, gasFloor: 10, boundedOutput: boundedOutput{cancel: func() {}}}
			if mode == "backend" {
				probe.err = sentinel
			}
			if mode == "overflow" {
				probe.result.GasConsumed = ^uint64(0)
			}
			if mode == "budget" {
				o.gasLimit = 30
			}
			if mode == "reply-bytes" {
				o.replyBytes = 1 << 20
			}
			if mode == "bad-result" {
				probe.result.Data = []byte(strings.Repeat("x", capcall.MaxCrossResultBytes+1))
			}
			frame := `{"version":4,"type":"call","address":"child","function":"F","args":[{"type":{"kind":"uint64"},"data":"//////////8="}],"gas":20,"events":[{"name":"before","fields":{"n":18446744073709551615}}]}`
			err := o.handleCall([]byte(frame))
			if mode == "success" {
				if err != nil || o.gasFloor != 31 || probe.request.Args[0].Type.Kind != "uint64" || probe.request.Events[0].Fields["n"].(json.Number).String() != "18446744073709551615" {
					t.Fatalf("err=%v floor=%d request=%+v", err, o.gasFloor, probe.request)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted invalid child result")
			}
			if mode == "backend" && !errors.Is(err, sentinel) {
				t.Fatal("lost cause")
			}
		})
	}
}
