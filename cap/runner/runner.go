package runner

import (
	"context"
	binary "github.com/lengzhao/binary"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	caphost "github.com/lengzhao/vm/cap/host"
)

// CallRequest 合约调用请求
type CallRequest struct {
	Function string        `json:"function"`
	Args     []interface{} `json:"args"`
}

// CallResult 合约调用结果
type CallResult struct {
	Data        []byte
	Type        binary.Schema
	GasConsumed uint64
	Events      []caphost.Event
	Stdout      string
	Stderr      string
}

// Runner 执行已编译合约产物
type Runner interface {
	Run(ctx context.Context, contract *capartifact.Artifact, req CallRequest) (*CallResult, error)
}
