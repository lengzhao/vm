package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	capobjects "github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/defaultobject"
	"github.com/lengzhao/vm/plugins/objects"
	"github.com/lengzhao/vm/plugins/state"
)

func TestObjectExtraBudgetAndFinalFloor(t *testing.T) {
	for _, tc := range []struct {
		name         string
		limit, final uint64
		code         protocol.ErrorCode
	}{
		{"exact", 39, 39, ""}, {"short", 38, 0, protocol.CodeGasLimitExceeded}, {"underreport", 39, 23, protocol.CodeInvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := state.NewMVCCStore()
			seed, _ := db.Begin(ctx)
			scope := capobjects.ObjectScope{Contract: "c", Sender: "a"}
			svc := objects.NewService(objects.OwnerPolicy{})
			if _, e := svc.Bind(seed, scope).Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"}); e != nil {
				t.Fatal(e)
			}
			if e := seed.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			tx, _ := db.Begin(ctx)
			defer tx.Rollback()
			frame := defaultobject.Bind(tx, "c", svc.Bind(tx, scope))
			defer frame.Close()
			ctx = capobjects.WithObjects(ctx, frame)
			var replies bytes.Buffer
			s := NewSession(ctx, nil, &replies, func() {})
			s.stdout.gasLimit = tc.limit
			gas := uint64(23)
			enc := json.NewEncoder(s.Stdout())
			if e := enc.Encode(protocol.ObjectRequest{Version: protocol.ProtocolVersion, Type: "object", Op: "set", ID: "x", Key: "balance", Value: make([]byte, 32), Gas: &gas}); e != nil {
				t.Fatal(e)
			}
			if tc.final == 0 {
				if len(tx.WriteSet()) != 0 || replies.Len() != 0 || s.stdout.gasFloor != 23 {
					t.Fatal("OOG produced writes, reply or unconfirmed charge")
				}
			} else {
				var r protocol.ObjectResponse
				if e := json.Unmarshal(replies.Bytes(), &r); e != nil || r.ExtraGas == nil || *r.ExtraGas != 16 || s.stdout.gasFloor != 39 {
					t.Fatal(e, r)
				}
				if e := enc.Encode(map[string]any{"version": protocol.ProtocolVersion, "ok": true, "gas": tc.final, "result": map[string]any{"type": map[string]string{"kind": "int64"}, "data": "AAAAAAAAAAA="}}); e != nil {
					t.Fatal(e)
				}
			}
			result, err := s.Result(nil)
			if tc.code == "" {
				if err != nil || result.GasConsumed != 39 {
					t.Fatal(result, err)
				}
				return
			}
			var ee *protocol.ExecutionError
			if !errors.As(err, &ee) || ee.Code != tc.code || result.GasConsumed != s.stdout.gasFloor {
				t.Fatal(result, err)
			}
		})
	}
}

type ignoringMeter struct{ objectProbe }

func (*ignoringMeter) Apply(_ context.Context, c capobjects.ObjectCommand) (capobjects.ObjectReply, error) {
	_ = c.Charge(16)
	return capobjects.ObjectReply{}, nil
}
func TestObjectExtraOverflowCannotBeIgnored(t *testing.T) {
	ctx := capobjects.WithObjects(context.Background(), &ignoringMeter{})
	out := objectOutput{boundedOutput: boundedOutput{limit: 1 << 20, cancel: func() {}}, ctx: ctx, reply: &bytes.Buffer{}}
	gas := ^uint64(0) - 1
	b, e := json.Marshal(protocol.ObjectRequest{Version: protocol.ProtocolVersion, Type: "object", ID: "x", Op: "set", Gas: &gas})
	if e != nil {
		t.Fatal(e)
	}
	var failure *protocol.ExecutionError
	if out.handle(b) == nil || !errors.As(out.err, &failure) || failure.Code != protocol.CodeGasLimitExceeded || out.gasFloor != gas {
		t.Fatal(out.err, out.gasFloor)
	}
}
