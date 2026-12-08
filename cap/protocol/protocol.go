package protocol

// ProtocolVersion is the only supported wire protocol.
const ProtocolVersion = 4

type ErrorCode string

const (
	CodeCallFailure        ErrorCode = "CALL_FAILURE"
	CodeUnsupportedType    ErrorCode = "UNSUPPORTED_TYPE"
	CodeInvalidEncoding    ErrorCode = "INVALID_ENCODING"
	CodeCodecLimitExceeded ErrorCode = "CODEC_LIMIT_EXCEEDED"
	CodeInvalidRequest     ErrorCode = "INVALID_REQUEST"
	CodeInvalidArguments   ErrorCode = "INVALID_ARGUMENTS"
	CodeUnknownFunction    ErrorCode = "UNKNOWN_FUNCTION"
	CodeContractError      ErrorCode = "CONTRACT_ERROR"
	CodeContractPanic      ErrorCode = "CONTRACT_PANIC"
	CodeGasLimitExceeded   ErrorCode = "GAS_LIMIT_EXCEEDED"
	CodeUnsupportedVersion ErrorCode = "UNSUPPORTED_VERSION"
	CodeInvalidResponse    ErrorCode = "INVALID_RESPONSE"
	CodeInvalidResult      ErrorCode = "INVALID_RESULT"
	CodeTimeout            ErrorCode = "EXECUTION_TIMEOUT"
	CodeCanceled           ErrorCode = "EXECUTION_CANCELED"
	CodeOutputLimit        ErrorCode = "OUTPUT_LIMIT_EXCEEDED"
	CodeProcessFailure     ErrorCode = "PROCESS_FAILURE"
	CodeUnsupportedABI     ErrorCode = "UNSUPPORTED_ABI"
)

// ExecutionError carries a stable error code and diagnostic cause.
type ExecutionError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

func (e *ExecutionError) Error() string { return string(e.Code) + ": " + e.Message }
func (e *ExecutionError) Unwrap() error { return e.Cause }
