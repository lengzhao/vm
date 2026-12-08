package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
	"github.com/lengzhao/vm/plugins/callcontext"
)

type observedArgument struct {
	calls  *int
	cancel context.CancelFunc
}

func (a observedArgument) MarshalJSON() ([]byte, error) {
	*a.calls++
	if a.cancel != nil {
		a.cancel()
	}
	return []byte(`1`), nil
}

type observedHost struct{ calls int }

func (h *observedHost) BlockHeight() uint64              { h.calls++; return 0 }
func (h *observedHost) BlockTime() uint64                { h.calls++; return 0 }
func (h *observedHost) Sender() caphost.Address          { h.calls++; return "" }
func (h *observedHost) ContractAddress() caphost.Address { h.calls++; return "" }
func (h *observedHost) Log(string, ...any)               {}
func TestCanceledRunAvoidsCallbacks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contract")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, deadline := range []bool{false, true} {
		t.Run(map[bool]string{false: "canceled", true: "deadline"}[deadline], func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			want := capprotocol.CodeCanceled
			cause := context.Canceled
			if deadline {
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				want = capprotocol.CodeTimeout
				cause = context.DeadlineExceeded
			} else {
				ctx, cancel = context.WithCancel(context.Background())
				cancel()
			}
			defer cancel()
			host := &observedHost{}
			ctx = callcontext.WithCallContext(ctx, &caphost.CallContext{Host: host})
			calls := 0
			_, err := New(time.Second).Run(ctx, artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion}), caprunner.CallRequest{Function: "Run", Args: []any{observedArgument{calls: &calls}}})
			var ee *capprotocol.ExecutionError
			if !errors.As(err, &ee) || ee.Code != want || !errors.Is(err, cause) {
				t.Fatalf("unexpected cancellation: %v", err)
			}
			if calls != 0 || host.calls != 0 {
				t.Fatalf("canceled operation invoked callbacks: marshal=%d host=%d", calls, host.calls)
			}
		})
	}
}
func TestRejectedArgumentAvoidsHostCallbacks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contract")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host := &observedHost{}
	ctx = callcontext.WithCallContext(ctx, &caphost.CallContext{Host: host})
	calls := 0
	_, err := New(time.Second).Run(ctx, artifacttest.Seal(t, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion}), caprunner.CallRequest{Function: "Run", Args: []any{observedArgument{calls: &calls, cancel: cancel}}})
	var ee *capprotocol.ExecutionError
	if !errors.As(err, &ee) || ee.Code != capprotocol.CodeInvalidArguments {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 0 || host.calls != 0 {
		t.Fatalf("marshal=%d host=%d", calls, host.calls)
	}
}
