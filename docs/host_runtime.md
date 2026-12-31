# Host Runtime 设计（MVP）

## 1. 目标

让合约通过受控 API 访问链上下文，而不是只能执行纯函数。

## 2. 包边界

```text
vm/
├── cap/host/                   # Host / CallContext / MemoryHost
├── plugins/execution/          # 调用树内核
├── plugins/executor/           # 事务完成与 Execute
├── plugins/runner/process/     # 注入环境变量、解析 events
├── callcontext/        # 上下文解析与传递
└── contractapi/         # 合约侧默认库
```

合约只能 import `github.com/lengzhao/vm/contractapi`，禁止 import 宿主根包 `github.com/lengzhao/vm`。

## 3. 已实现接口

### 宿主侧

```go
type Host interface {
    BlockHeight() uint64
    BlockTime() uint64
    Sender() Address
    Log(eventName string, keyValues ...any)
}

// 状态读写通过独立 capobjects.ObjectSession 注入 Runner，不扩大 Host 接口。

// 指针字段区分「未设置」与零值（例如 BlockHeight=0）
type CallContext struct {
    Host            Host
    GasLimit        *uint64
    Sender          *Address
    BlockHeight     *uint64
    BlockTime       *uint64
}

// 新插件契约：取消上下文和业务上下文分别传入。
type Executor interface {
    Execute(context.Context, ExecutionRequest) (*ExecuteResult, error)
}
// ExecutionRequest 包含 Address / Function / Args / CallContext。
```

### 合约侧（`github.com/lengzhao/vm/contractapi`）

```go
BlockHeight() uint64
BlockTime() uint64
Sender() string
ContractAddress() string
Log(eventName string, keyValues ...any)
OpenObject(id string) Object // 空 ID 选择默认对象，支持 ID / Exists / Get / Set / Delete / Owner，见 object_runtime.md
Call(address, function string, args ...any) ([]byte, error)

```

| 接口 | Gas | 状态 |
|------|-----|------|
| BlockHeight / BlockTime / Sender / ContractAddress | 1 | 已实现 |
| Log | 2 | 已实现 |
| Object.ID / Object.Exists | 0 / 5 | 默认对象与普通对象 |
| OpenObject("").Get / Set / Delete / Owner | 5 / 10 / 5 / 5 起 | [按字节计费](gas_metering.md#object-v2) |
| Call | 10 + 子树实际 Gas | 已实现 |
| CreateObject / Object.Owner / Transfer / Destroy | 20 / 5 / 10 / 10 起 | 可选多对象已实现 |

## 4. 通信方式（当前）

1. Runner 将解析后的 `CallContext` 写入**最小环境变量**（不继承完整 `os.Environ()`）：
   - `PATH`（便于启动子进程）
   - `VM_BLOCK_HEIGHT` / `VM_BLOCK_TIME` / `VM_SENDER`（仅在已设置时注入）
   - `VM_CONTRACT_ADDRESS` 取自执行帧，根帧使用请求目标地址，子帧使用被调用合约地址。Host 和 CallContext 均不提供地址覆盖入口。
   - `VM_GAS_LIMIT`
2. 合约通过 `contractapi` 读取上下文并 `Log` 事件
3. entry 在 JSON 响应中附带 `events`
4. executor/default 在事务提交成功后返回携带事件的 `ExecuteResult`
5. **不再**把 events 回放到 `Host.Log`，避免重复记账

```json
{
  "version": 5,
  "ok": true,
  "result": {"type":{"kind":"int64"},"data":"AAAAAAAAAAA="},
  "gas": 12,
  "events": [
    {"name": "InfoCalled", "fields": {"sender": "alice"}}
  ]
}
```

## 5. 多对象与宿主边界

多对象及 owner 查询、转移、销毁已实现，见 [对象模型](objects.md)。资产余额/转账、签名认证和 nonce 账本仍由集成宿主扩展；对象 Transfer 不代表货币转账。

默认 Object 已通过双向 RPC 接入，失败与 DryRun 回滚，详见 [Object 与事务](object_runtime.md)。

## 6. 验收

- [x] `Host` 可被 `MemoryHost` 替换
- [x] `ExecutionRequest.CallContext` 可注入 Sender / Height（含零值 Height）
- [x] 事件以 `ExecuteResult` 自包含返回
- [x] 禁止合约 import 宿主根包
- [x] 默认库只读 + Log 按表扣费
- [x] 默认 Object 读写与事务提交/回滚、DryRun 无提交
- [x] 可选多 Object / 所有权转移；Call 已接入共享状态事务


## 调用隔离约定

Engine 在调用 Runner 前把 Host 解析为独立的值快照，不将可变 Host 或调用方字段指针交给 Runner。调用方仍需避免在读取期间并发修改 Host 本身。
配置的最大 Gas 是硬上限，单次调用只能进一步收紧。并发请求使用各自的 ExecuteResult，无最近结果查询接口。
事件字段中的通用 JSON 数值解码为 json.Number，以保留大整数。

运行时初始化、Gas 和事件收集由 contractruntime 管理，不属于合约公共 API，见 [运行时边界](contract_runtime_boundary.md)。
