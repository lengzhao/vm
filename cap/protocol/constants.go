package protocol

const (
	GasCrossCall    uint64 = 10
	GasEntryBase           = 10
	GasFuncOrLoop          = 1
	GasBlockHeight         = 1
	GasBlockTime           = 1
	GasSender              = 1
	GasContractAddr        = 1
	GasLog                 = 2
)

const (
	MaxObjectKeyBytes          = 1024
	MaxObjectValueBytes        = 64 << 10
	MaxObjectCalls             = 1024
	MaxObjectReplyBytes        = 1 << 20
	GasObjectBalance    uint64 = 100
	GasObjectFunds      uint64 = 200
	GasObjectCreate     uint64 = 20
	GasObjectTransfer   uint64 = 10
	GasObjectDestroy    uint64 = 10
	GasObjectGet        uint64 = 5
	GasObjectSet        uint64 = 10
	GasObjectDelete     uint64 = 5
)

const MaxCrossResultBytes = 64 << 10

const (
	GasFieldInsert  uint64 = 16
	GasFieldResize  uint64 = 6
	GasFieldRemove  uint64 = 12
	MaxDestroyExtra uint64 = 4481
)

// ObjectRequestGas uses raw byte lengths already checked against wire limits.
func ObjectRequestGas(op, key string, value []byte) (uint64, bool) {
	k := blocks(len(key), 64)
	switch op {
	case "get":
		return GasObjectGet + k, true
	case "set":
		return GasObjectSet + k + 2*blocks(len(value), 256), true
	case "delete":
		return GasObjectDelete + k, true
	case "balance":
		return GasObjectBalance, true
	case "deposit", "withdraw":
		return GasObjectFunds, true
	case "renew":
		return GasObjectSet, true
	case "expiry", "owner", "exists":
		return GasObjectGet, true
	case "create":
		return GasObjectCreate, true
	case "transfer":
		return GasObjectTransfer, true
	case "destroy":
		return GasObjectDestroy, true
	}
	return 0, false
}

func blocks(n, size int) uint64 {
	b := uint64(n / size)
	if n%size != 0 {
		b++
	}
	return b
}
func ReadExtra(size int) uint64 { return blocks(size, 256) }
func DestroyExtra(count, names, values int) uint64 {
	return GasFieldRemove*uint64(count) + blocks(names, 64) + blocks(values, 1024)
}

// ValidObjectExtra checks all facts visible to a guest without reading state.
func ValidObjectExtra(op, id string, value []byte, extra uint64) bool {
	switch op {
	case "get":
		return extra == ReadExtra(len(value))
	case "set":
		return extra == 0 || id != "" && (extra == GasFieldInsert || extra == GasFieldResize)
	case "delete":
		return extra == 0 || id != "" && extra == GasFieldRemove
	case "destroy":
		return id != "" && extra <= MaxDestroyExtra
	}
	return extra == 0
}
