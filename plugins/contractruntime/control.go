// Package contractruntime implements the host-facing runtime used by generated
// entry code. Contract source may import only the contractapi business facade.
package contractruntime

import (
	"io"

	"github.com/lengzhao/vm/cap/protocol"
)

// Begin initializes the single invocation handled by this executable/module.
// The generated entry owns initialization, metering and response collection.
func Begin(limit uint64, reader io.Reader, writer io.Writer) {
	resetEvents()
	initGas(limit)
	initObjectIO(reader, writer)
}

func ConsumeGas(amount uint64)       { consumeGas(amount) }
func GasUsed() uint64                { return usedGas() }
func DrainEvents() []protocol.Event  { return drainEvents() }
func CallFailure() error             { return callFailure() }
func IsGasLimitPanic(value any) bool { _, ok := value.(gasLimitError); return ok }

type gasLimitError struct{}

func (gasLimitError) Error() string { return "gas limit exceeded" }
