package execution

import (
	"context"
	"testing"
	"time"
)

func TestBudgetIsInheritedAndBounded(t *testing.T) {
	ctx, cancel := Budget(t.Context(), 0)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 30*time.Second {
		t.Fatal(deadline)
	}
	for _, limit := range []time.Duration{0, time.Minute} {
		child, release := Budget(ctx, limit)
		if child != ctx {
			t.Fatal("redundant timer")
		}
		release()
		if ctx.Err() != nil {
			t.Fatal("released parent")
		}
	}
	child, release := Budget(ctx, time.Second)
	defer release()
	d, _ := child.Deadline()
	if !d.Before(deadline) {
		t.Fatal("local cap ignored")
	}
	cancel()
	if child.Err() != context.Canceled {
		t.Fatal(child.Err())
	}
}
