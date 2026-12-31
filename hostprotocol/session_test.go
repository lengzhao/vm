package execution

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	capobjects "github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/defaultobject"
	"github.com/lengzhao/vm/plugins/state"
)

func TestSynchronousHostReplyAndLargeNumbers(t *testing.T) {
	tx, _ := state.NewMemory().Begin(context.Background())
	defer tx.Rollback()
	ctx := capobjects.WithObjects(context.Background(), defaultobject.Bind(tx, "contract", nil))
	var input bytes.Buffer
	session := NewSession(ctx, nil, &input, func() {})
	_, err := io.WriteString(session.Stdout(), `{"version":4,"type":"object","op":"set","key":"x","value":"eQ==","gas":20}`+"\n")
	if err != nil || input.Len() == 0 {
		t.Fatalf("host reply missing: %v", err)
	}
	io.WriteString(session.Stdout(), `{"version":4,"ok":true,"gas":20,"result":{"type":{"kind":"uint64"},"data":"//////////8="}}`)
	result, err := session.Result(nil)
	if err != nil || string(result.Data) !=
		encoded(t, uint64(18446744073709551615)) {
		t.Fatalf("result=%v err=%v", result, err)
	}
}
func TestSessionRejectsMultipleResponses(t *testing.T) {
	s := NewSession(context.Background(), nil, io.Discard, func() {})
	io.WriteString(s.Stdout(), `{"version":4,"ok":true,"gas":10}{}`)
	if _, err := s.Result(nil); err == nil {
		t.Fatal("multiple responses accepted")
	}
}

func TestDefaultObjectRejectsLifecycleRequests(t *testing.T) {
	for _, op := range []string{"create", "transfer", "destroy"} {
		t.Run(op, func(t *testing.T) {
			tx, _ := state.NewMemory().Begin(context.Background())
			defer tx.Rollback()
			frame := defaultobject.Bind(tx, "contract", nil)
			defer frame.Close()
			ctx := capobjects.WithObjects(context.Background(), frame)
			var input bytes.Buffer
			session := NewSession(ctx, nil, &input, func() {})
			_, _ = io.WriteString(session.Stdout(), `{"version":4,"type":"object","id":"","op":"`+op+`","gas":100}`+"\n")
			_, err := session.Result(nil)
			if frame.Err() == nil {
				t.Fatal("session did not latch invalid command")
			}
			if err == nil || !strings.Contains(err.Error(), "owned object ID required") || input.Len() != 0 {
				t.Fatalf("expected rejection, got err=%v reply=%s", err, input.String())
			}
		})
	}
}
