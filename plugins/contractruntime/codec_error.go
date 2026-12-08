package contractruntime

import (
	"errors"
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/protocol"
)

// FailureCode preserves stable codec classification across the process boundary.
// It is runtime control, unavailable through the public contract SDK.
func FailureCode(err error) protocol.ErrorCode {
	switch {
	case errors.Is(err, binary.ErrUnsupportedType):
		return protocol.CodeUnsupportedType
	case errors.Is(err, binary.ErrInvalidEncoding):
		return protocol.CodeInvalidEncoding
	case errors.Is(err, binary.ErrLimitExceeded):
		return protocol.CodeCodecLimitExceeded
	default:
		return protocol.CodeCallFailure
	}
}
