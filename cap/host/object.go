package host

import (
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

const (
	MaxObjectKeyBytes                         = capprotocol.MaxObjectKeyBytes
	MaxObjectValueBytes                       = capprotocol.MaxObjectValueBytes
	MaxObjectCalls                            = capprotocol.MaxObjectCalls
	CodeStateFailure    capprotocol.ErrorCode = "STATE_FAILURE"
	CodeStateConflict   capprotocol.ErrorCode = "STATE_CONFLICT"
)
