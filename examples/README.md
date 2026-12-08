# Go 合约示例

在仓库根目录运行，使用 `go.mod` 指定的 Go 1.26.1 工具链。宿主统一使用 `vm.Open`、`Runtime.App()`、显式 DeploymentRequest / ExecutionRequest 和 context；合约只使用 Go 与 `contractapi`。

## 场景与源码

| 场景 | 合约源码 | 演示与预期结果 |
| --- | --- | --- |
| `abi` | [基础 ABI](contractdemo/contracts/abi/contract.go) | Add 返回 5，多返回值 Details 编码为 `["alice",7,true]`，错误参数被拒绝 |
| `counter` | [计数器](contractdemo/contracts/counter/contract.go) | 独立调用从 0 累加到 3，负增量及整数溢出被拒绝，状态仍为 3 |
| `ledger` | [余额账本](contractdemo/contracts/ledger/contract.go) | 初始化 100，alice 向 bob 转 25，余额 75/25，总量 100；拒绝余额不足、负数、溢出、非发行者增发和重复初始化 |
| `ownership` | [对象所有权](contractdemo/contracts/ownership/contract.go) | alice 创建对象并转交 bob；alice 随后写入被拒绝，bob 可更新，所有者为 bob |
| `crosscall` | [跨合约调用](contractdemo/contracts/crosscall/contract.go) | 同一代码部署到两个地址；父子命名空间隔离，事件依次 Before/Child/After；父失败时两份状态均保留上次提交值 |
| `rollback` | [Gas 与回滚](contractdemo/contracts/rollback/contract.go) | 写入后返回业务错误或耗尽 Gas，状态仍为 initial，失败不发布数据/事件；DryRun 估算也不写入状态 |

这些是完整、可单独阅读的 Go 文件，宿主通过 `go:embed` 读取同一份源码进行真实编译。合约文件没有手写 main；编译器生成执行入口。`contractdemo/demo.go` 展示装配、编译、部署、执行、上下文与停止；`command.go` 只处理命令行。

## 运行

```sh
# 所有场景，每个场景输出一行 JSON
go run ./examples/contracts

# 单一场景
go run ./examples/contracts -scenario ledger
go run ./examples/contracts -scenario ownership
go run ./examples/contracts -scenario crosscall
go run ./examples/contracts -scenario rollback

# 同一批源码切换到标准 Go WASI 编译 + wazero 执行
go run ./examples/contracts -backend wasi

# 保留编译产物和部署绑定，方便查看；状态仍为每次运行新建的内存状态
go run ./examples/contracts -scenario counter -directory /tmp/vm-counter-demo
```

默认使用本地 Go 构建 + Process Runner。`-backend wasi` 切换编译目标、Runner 与产物验证目标，不改变合约业务逻辑。默认产物目录为自动清理的临时目录；`-directory` 指定的目录不会自动删除。每个场景使用独立 VM、内存状态和显式 Sender，运行可重复。

合约返回值为 binary 字节；示例宿主按声明类型严格解码，再将 `values` 展示为 JSON 文本，结构体显示为对象，字符串显示为带引号的 JSON 字符串。`expectedFailures` 表示示例主动验证的预期拒绝，并非命令运行失败；不符合预期时命令以非零退出。`estimatedGas` 来自实际 DryRun，`gasConsumed` 是 OOG 调用保留的诊断消耗，不是价格或费用。

现有入口也已分工，不再重复 Add：

| 命令 | 默认内容 |
| --- | --- |
| `go run ./examples/basic` | 基础 ABI |
| `go run ./examples/advanced` | WASI 跨合约调用 |
| `go run ./examples/complete` | 全部六个场景 |
| `go run ./examples/event` | 转账与 Transfer 事件 |
| `go run ./examples/gas` | Gas、DryRun 与回滚 |
| `go run ./examples/plugins presets/default.yaml` | YAML 插件图装配 |
| `go run ./examples/integration presets/objects.yaml` | bbolt 对象状态、可恢复批次、关闭重开与回执重放 |

前五个入口与统一入口使用相同的 `-scenario`、`-backend`、`-directory` 参数。后两个入口沿用预设路径参数；持久集成例会在预设指定的位置写入数据库和产物，详见 [恢复批次](../docs/recoverable_batches.md)。

## 测试

```sh
# 同一份合约逐一在 Process / WASI 下编译、部署、执行（共 12 个组合）
go test -count=1 -p 1 -timeout 5m -v ./examples/contractdemo
go test -race -count=1 -p 1 -timeout 5m ./examples/contractdemo

# 包含持久集成示例
go test -p 1 -timeout 5m ./examples/...
```

测试核对返回值、状态保留、余额守恒、错误分类、所有权迁移、跨合约事件顺序，以及业务错误/OOG/父调用失败后的回滚。这里的 WASI 与 Process 验证不等同于 Docker 隔离测试。

## 身份与使用边界

示例把 alice、bob 作为可信的宿主身份注入；VM 不会自动验证签名或认证用户。账本的 Init 由首次调用者确定发行者，实际宿主必须把部署和初始化纳入受控流程，避免初始化被抢先调用；它是教学账本，不是可直接发行资产的生产 Token 标准。

Process Runner 不是 OS 安全沙箱；WASI 执行不意味着编译过程隔离。面向不可信源码时使用显式 Docker 构建/执行配置并验证隔离环境，参考 [执行环境](../docs/execution_environment.md)。
