package execution

import (
	binary "github.com/lengzhao/binary"
	caphost "github.com/lengzhao/vm/cap/host"
)

// ExecuteResult 是带事件的执行结果（推荐使用，结果自包含）
type ExecuteResult struct {
	Type        binary.Schema
	Data        []byte
	Events      []caphost.Event
	GasConsumed uint64
}

// EstimateOptions 控制 EstimateGas 的估算方式。
// opts == nil 时等价于静态估算 + 默认 LoopBound。
type EstimateOptions struct {
	DryRun    bool
	LoopBound uint64
	Args      []any
	CallCtx   *caphost.CallContext
}

// GasEstimate 是 EstimateGas 的返回结果。
type GasEstimate struct {
	Estimated   uint64
	Mode        string // "static" | "dry_run"
	ProfileUsed bool
	Breakdown   map[string]uint64
}
