# 执行环境详细设计

> 历史设计快照：本文的接口、目录和兼容方案已被最终插件架构取代，不作为当前集成依据。当前 API 与职责见[架构](../architecture.md)、[插件指南](../plugins.md)和[开发者指南](../developer_guide.md)。


## 1. 概述

当前执行环境实现为 **`Runner`**，不是历史文档中的复杂 `ExecutionEnvironment`。

MVP 实现：`ProcessRunner`（`internal/process/runner.go`，通过 `plugins/runner` 注册）。

## 2. 接口

```go
type Runner interface {
    Run(ctx context.Context, contract *CompiledContract, req CallRequest) (*CallResult, error)
}

type CallRequest struct {
    Function string        `json:"function"`
    Args     []interface{} `json:"args"`
}

type CallResult struct {
    Data        []byte
    RawResult   interface{}
    GasConsumed uint64
    Events      []Event
    Stdout      string
    Stderr      string
}
```

## 3. ProcessRunner 行为

```mermaid
flowchart TD
    A[校验合约路径] --> B[序列化 CallRequest]
    B --> C[CommandContext 启动二进制]
    C --> D[stdin 写入 JSON]
    D --> E[捕获 stdout/stderr]
    E --> F[解析响应 JSON]
    F --> G[返回 CallResult]
```

- 超时：`context` deadline 或 Runner 默认 timeout
- Gas 上限：`WithGasLimit` → 环境变量 `VM_GAS_LIMIT`
- 成功响应：`{"version":1,"ok":true,"result":...,"gas":N,"events":[]}`
- 失败响应：`{"version":1,"ok":false,"code":"CONTRACT_ERROR","error":"...","gas":N,"events":[]}`
- 严格校验单个响应、协议版本、必需字段、错误分类和输出上限；参数请求也有体积限制。
- 上下文辅助逻辑位于 internal/callcontext；引擎通过 Execute(ctx, ExecutionRequest) 提供业务上下文，Runner 不承担部署、存储或策略校验。

## 4. 资源限制（MVP）

| 能力 | 状态 |
|------|------|
| 执行超时 | 已实现 |
| Gas 上限 | 已实现 |
| 内存上限 | Docker 路径已实现 |
| 系统调用隔离 | Docker 默认 seccomp；独立过滤器后置 |
| Docker | 编译与执行已实现，可选 |

## 5. 可插拔演进

见 [`../sandbox_roadmap.md`](../sandbox_roadmap.md)：

- `ProcessRunner`（当前）
- `runner/docker`（已实现，可选）
- `runner/wazero`（D2 已实现，可选）

## 6. 测试

历史 `internal/builtin/runner_test.go` 回归测试及独立进程测试覆盖：成功调用、未知函数、非法响应、非零退出、超时、Gas 超限。
