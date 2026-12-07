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
	GasObjectCreate     uint64 = 20
	GasObjectTransfer   uint64 = 10
	GasObjectDestroy    uint64 = 10
	GasObjectGet        uint64 = 5
	GasObjectSet        uint64 = 10
	GasObjectDelete     uint64 = 5
)

const MaxCrossResultBytes = 64 << 10
