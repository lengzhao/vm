package execution

import (
	"context"
	"time"
)

// Budget inherits a caller's deadline. A positive local limit may only shorten
// it. Without either, standalone entry points get a finite default budget.
func Budget(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && (limit <= 0 || time.Until(deadline) <= limit) {
		return ctx, func() {}
	}
	if limit <= 0 {
		limit = 30 * time.Second
	}
	return context.WithTimeout(ctx, limit)
}
