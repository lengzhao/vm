package execution

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	caphost "github.com/lengzhao/vm/cap/host"
	capobjects "github.com/lengzhao/vm/cap/objects"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/objects"
	"github.com/lengzhao/vm/plugins/state"
)

func TestOwnedHostBudgetsAndFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		name, op, id, extra string
		gas                 uint64
		code                capprotocol.ErrorCode
	}{
		{"undercharge", "create", "x", "", 29, capprotocol.CodeInvalidResponse},
		{"no-id", "create", "", "", 30, capprotocol.CodeInvalidResponse},
		{"no-service", "create", "x", "", 30, caphost.CodeStateFailure},
		{"owner-spoof", "create", "x", `,"owner":"mallory"`, 30, capobjects.CodeObjectFailure},
		{"denied", "set", "x", "", 20, capobjects.CodeObjectFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			tx, _ := state.NewMVCCStore().Begin(ctx)
			defer tx.Rollback()
			svc := objects.NewService(objects.OwnerPolicy{})
			s := svc.Bind(tx, capobjects.ObjectScope{Contract: "a", Sender: "alice"})
			s.Apply(ctx, capobjects.ObjectCommand{ID: "x", Op: "create"})
			if tc.name != "no-service" {
				ctx = capobjects.WithObjects(ctx, svc.Bind(tx, capobjects.ObjectScope{Contract: "a", Sender: "bob"}))
			}
			o := &objectOutput{boundedOutput: boundedOutput{limit: 1 << 20, cancel: func() {}}, ctx: ctx, reply: io.Discard, gasFloor: 10}
			line := fmt.Sprintf(`{"version":3,"type":"object","op":%q,"id":%q,"gas":%d%s}`+"\n", tc.op, tc.id, tc.gas, tc.extra)
			if e := o.handle([]byte(line)); e == nil {
				t.Fatal("request accepted")
			}
			var e *capprotocol.ExecutionError
			if !errors.As(o.err, &e) || e.Code != tc.code {
				t.Fatal(o.err)
			}
		})
	}
}
