package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lengzhao/vm/artifact/artifacttest"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/defaultobject"
	"github.com/lengzhao/vm/plugins/state"
)

func objectScript(t *testing.T, script string) *capartifact.Artifact {
	t.Helper()
	path := filepath.Join(t.TempDir(), "contract")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatal(err)
	}
	c := &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion}
	artifacttest.Seal(t, c)
	return c
}
func TestObjectRPCWritesScopedTransaction(t *testing.T) {
	c := objectScript(t, "read request\necho '{\"version\":4,\"type\":\"object\",\"op\":\"set\",\"key\":\"x\",\"value\":\"eQ==\",\"gas\":20}'\nread reply\necho '{\"version\":4,\"ok\":true,\"gas\":20,\"result\":{\"type\":{\"kind\":\"int64\"},\"data\":\"AQAAAAAAAAA=\"}}'\n")
	s := state.NewMemory()
	tx, _ := s.Begin(context.Background())
	defer tx.Rollback()
	ctx := capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "real", nil))
	result, err := New(time.Second*5).Run(ctx, c, caprunner.CallRequest{Function: "F"})
	if err != nil {
		t.Fatal(err)
	}
	if string(result.Data) !=
		encoded(t, int64(
			1,
		)) {
		t.Fatal(string(result.Data))
	}
	value, ok, err := tx.Get(ctx, capstate.StateKey{Contract: "real", Key: "x"})
	if err != nil || !ok || string(value) != "y" {
		t.Fatalf("state=%q %v %v", value, ok, err)
	}
}

func TestObjectRPCFailurePreservesConfirmedGas(t *testing.T) {
	for _, test := range []struct {
		name, script string
		code         capprotocol.ErrorCode
	}{
		{"invalid_response", "echo invalid", capprotocol.CodeInvalidResponse},
		{"underreported_gas", `echo '{"version":4,"ok":true,"gas":1,"result":{"type":{"kind":"int64"},"data":"AQAAAAAAAAA="}}'`, capprotocol.CodeInvalidResponse},
		{"process_exit", "exit 1", capprotocol.CodeProcessFailure},
		{"timeout", "while :; do :; done", capprotocol.CodeTimeout},
		{"output_limit", "while :; do printf '%01024d' 0; done", capprotocol.CodeOutputLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := objectScript(t, "read request\necho '{\"version\":4,\"type\":\"object\",\"op\":\"set\",\"key\":\"x\",\"value\":\"eQ==\",\"gas\":20}'\nread reply\n"+test.script+"\n")
			tx, err := state.NewMemory().Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			ctx := capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "real", nil))
			result, err := New(5*time.Second).Run(ctx, c, caprunner.CallRequest{Function: "F"})
			var ee *capprotocol.ExecutionError
			if !errors.As(err, &ee) || ee.Code != test.code {
				t.Fatalf("err=%v, want %s", err, test.code)
			}
			if result == nil {
				t.Fatal("missing failure result")
			}
			if result.GasConsumed != 20 {
				t.Fatalf("gas=%d, want confirmed gas 20", result.GasConsumed)
			}
		})
	}
}
func TestObjectRPCRejectsMalformedAndUnderchargedFrames(t *testing.T) {
	for _, frame := range []string{
		`{"version":1,"type":"object","op":"get","key":"x","gas":15}`,
		`{"version":4,"type":"object","op":"set","key":"x","gas":19}`,
		`{"version":4,"type":"object","op":"get","key":"x"}`,
		`{"version":4,"type":"object","op":"get","key":"x","gas":15,"address":"other"}`,
		`{"version":4,"type":"object","op":"commit","key":"x","gas":15}`,
	} {
		t.Run(frame, func(t *testing.T) {
			c := objectScript(t, "read request\necho '"+frame+"'\nread reply\n")
			s := state.NewMemory()
			tx, _ := s.Begin(context.Background())
			defer tx.Rollback()
			_, err := New(5*time.Second).Run(capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "real", nil)), c, caprunner.CallRequest{Function: "F"})
			var ee *capprotocol.ExecutionError
			if !errors.As(err, &ee) || ee.Code != capprotocol.CodeInvalidResponse {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestCancellationClosesInputWithInheritedReadEnd(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	c := objectScript(t, "sleep 2 <&0 >/dev/null 2>&1 &\necho ready > '"+marker+"'\nwait\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := New(5*time.Second).Run(ctx, c, caprunner.CallRequest{Function: "F", Args: []any{strings.Repeat("x", 60<<10)}})
		done <- err
	}()
	deadline := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("child did not start")
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("stdin write ignored cancellation while descendant retained read end")
	}
}

func TestCancellationClosesLargeObjectReply(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	c := objectScript(t, "read request\nsleep 2 <&0 >/dev/null 2>&1 &\necho ready > '"+marker+"'\necho '{\"version\":4,\"type\":\"object\",\"op\":\"get\",\"key\":\"x\",\"gas\":15}'\nwait\n")
	s := state.NewMemory()
	tx, _ := s.Begin(context.Background())
	defer tx.Rollback()
	_ = tx.Set(context.Background(), capstate.StateKey{Contract: "real", Key: "x"}, make([]byte, 64<<10))
	ctx, cancel := context.WithCancel(capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "real", nil)))
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := New(5*time.Second).Run(ctx, c, caprunner.CallRequest{Function: "F"}); done <- err }()
	deadline := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("child did not start")
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("object reply write ignored cancellation")
	}
}

func TestObjectRPCFinalGasCannotDecrease(t *testing.T) {
	c := objectScript(t, "read request\necho '{\"version\":4,\"type\":\"object\",\"op\":\"get\",\"key\":\"x\",\"gas\":15}'\nread reply\necho '{\"version\":4,\"ok\":true,\"gas\":14,\"result\":{\"type\":{\"kind\":\"int64\"},\"data\":\"AQAAAAAAAAA=\"}}'\n")
	tx, _ := state.NewMemory().Begin(context.Background())
	defer tx.Rollback()
	_, err := New(5*time.Second).Run(capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "contract", nil)), c, caprunner.CallRequest{Function: "F"})
	var ee *capprotocol.ExecutionError
	if !errors.As(err, &ee) || ee.Code != capprotocol.CodeInvalidResponse {
		t.Fatal(err)
	}
}
