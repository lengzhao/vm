package contractruntime

import (
	"github.com/lengzhao/vm/cap/protocol"
	"os"
	"strconv"
	"sync"
)

var (
	mu     sync.Mutex
	events []protocol.Event
)

// resetEvents 清空事件缓冲，每次合约调用入口应调用一次。
func resetEvents() {
	mu.Lock()
	defer mu.Unlock()
	events = nil
}

// drainEvents 取出并清空事件缓冲。
func drainEvents() []protocol.Event {
	mu.Lock()
	defer mu.Unlock()
	out := events
	events = nil
	if out == nil {
		return []protocol.Event{}
	}
	return out
}

// BlockHeight 返回当前区块高度。
func BlockHeight() uint64 {
	consumeGas(protocol.GasBlockHeight)
	return envUint64("VM_BLOCK_HEIGHT")
}

// BlockTime 返回当前区块时间戳。
func BlockTime() uint64 {
	consumeGas(protocol.GasBlockTime)
	return envUint64("VM_BLOCK_TIME")
}

// Sender 返回交易发送方。
func Sender() string {
	consumeGas(protocol.GasSender)
	return os.Getenv("VM_SENDER")
}

// ContractAddress 返回当前合约地址。
func ContractAddress() string {
	consumeGas(protocol.GasContractAddr)
	return os.Getenv("VM_CONTRACT_ADDRESS")
}

// Log 记录事件（键值成对传入）。
func Log(eventName string, keyValues ...any) {
	consumeGas(protocol.GasLog)
	fields := make(map[string]any)
	for i := 0; i+1 < len(keyValues); i += 2 {
		key, ok := keyValues[i].(string)
		if !ok {
			continue
		}
		fields[key] = keyValues[i+1]
	}
	mu.Lock()
	defer mu.Unlock()
	events = append(events, protocol.Event{Name: eventName, Fields: fields})
}

func envUint64(key string) uint64 {
	v := os.Getenv(key)
	if v == "" {
		return 0
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
