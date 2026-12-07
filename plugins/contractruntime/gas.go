package contractruntime

import (
	"sync"
)

var (
	gasMu    sync.Mutex
	gasLimit uint64
	gasUsed  uint64
)

// initGas 设置 gas 上限并清零已用量。
func initGas(limit uint64) {
	gasMu.Lock()
	defer gasMu.Unlock()
	gasLimit = limit
	gasUsed = 0
}

// consumeGas 增加已用 gas；limit>0 且超限时 panic。
func consumeGas(amount uint64) {
	gasMu.Lock()
	defer gasMu.Unlock()
	if amount > ^uint64(0)-gasUsed || (gasLimit > 0 && (gasUsed > gasLimit || amount > gasLimit-gasUsed)) {
		panic(gasLimitError{})
	}
	gasUsed += amount
}

// usedGas returns the current invocation’s consumed Gas.
func usedGas() uint64 {
	gasMu.Lock()
	defer gasMu.Unlock()
	return gasUsed
}
