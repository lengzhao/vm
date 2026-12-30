# Go 合约虚拟机

以 Go 源码编写合约，通过显式插件图组合源码准备、构建、部署、执行、状态与查询。公共契约位于 `cap/`，实现与注册位于 `plugins/`，`assembly/` 管理装配和生命周期。

## 快速开始

```go
package main

import (
    "context"
    "log"
    binary "github.com/lengzhao/binary"

    "github.com/lengzhao/vm"
    "github.com/lengzhao/vm/assembly"
    capdeployment "github.com/lengzhao/vm/cap/deployment"
    capexecution "github.com/lengzhao/vm/cap/execution"
    caphost "github.com/lengzhao/vm/cap/host"
    _ "github.com/lengzhao/vm/plugins/all"
)

func main() {
    ctx := context.Background()
    rt, err := vm.Open(ctx, assembly.DefaultConfig(assembly.Options{
        ContractStorageDir: "./contracts",
        EnableSecurityChecks: true,
        EnableGasMetering: true,
        MaxGasLimit: 1000000,
    }))
    if err != nil { log.Fatal(err) }
    defer rt.Stop(context.Background())
    artifact, err := rt.App().Compile(ctx, "package main\nfunc Add(a, b int64) int64 { return a+b }")
    if err != nil { log.Fatal(err) }
    address, err := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{
        Artifact: artifact,
        Input: capdeployment.DeploymentInput{ChainID: "demo", Sender: caphost.Address("alice")},
    })
    if err != nil { log.Fatal(err) }
    result, err := rt.App().Execute(ctx, capexecution.ExecutionRequest{
        Address: address, Function: "Add", Args: []any{int64(10), int64(20)},
    })
    if err != nil { log.Fatal(err) }
    var sum int64
    if err := binary.NewCodec(nil).Unmarshal(result.Data, &sum); err != nil { log.Fatal(err) }
    log.Printf("result=%d gas=%d events=%v", sum, result.GasConsumed, result.Events)
}
```

单根应用通过 `vm.Open` 或 `vm.Load` 获得 `*vm.Runtime`，使用 `App()` 调用业务能力，最后调用 `Stop(ctx)`。宿主显式导入所需插件或 `plugins/all`。单能力用 `assembly.BuildAs[T]`。App 与批处理共用一张图时用 `assembly.BuildServices[T]` 或 `assembly.LoadInto[T]`，见[集成示例](examples/integration/main.go)。修改预设后执行 `go generate ./presets`。

编译返回不含地址的 `cap/artifact.Artifact`；部署显式接收域输入，不修改编译产物。`cap/contract.Contract` 将代码与地址、部署记录绑定。执行结果自包含 binary Data、Type、Events、GasConsumed，调用方应保存本次结果。

## 能力与边界

- Go / WASI 构建目标与 local / Docker 构建环境独立；编译器必须显式依赖 frontend 和 builder。
- Process / Docker / wazero Runner 执行单帧；调用树内核与事务完成者分离。
- 支持 Gas、跨合约调用、状态事务、对象授权，以及可选有序并行和可恢复批次。
- 代码按清单摘要不可变保存，部署按地址仅创建；不支持覆盖部署或读取旧目录布局。
- 当前 API 已直接收敛，不提供 core、compat、engine 别名或旧便利 API。旧调用方和旧存储需要显式迁移、重编译部署。

Process Runner 仅提供进程超时与 Gas 限制，不适合不可信合约。Docker 隔离需显式配置并验证环境；源码策略与内容摘要不提供生产者认证。宿主负责 Sender 认证、nonce 规则及链级共识。

## 文档与验证

- [合约示例与运行说明](examples/README.md)：ABI、计数器、余额转账、对象所有权、跨合约调用、Gas 与失败回滚，支持 Process / WASI。
- [确定性编解码与泛型 SDK](docs/binary_codec.md)
- [当前架构](docs/architecture.md)、[插件指南](docs/plugins.md)、[目录](docs/00_directory_structure.md)
- [产物身份](docs/artifact_manifest.md)、[部署绑定](docs/deployment.md)
- [合约 SDK 与运行时控制边界](docs/contract_runtime_boundary.md)：业务 API 不暴露 Gas 重置、事件清理或宿主通信控制。
- [当前 TODO 和历史验收记录](todo.md)

运行 `make check` 顺序检查普通测试、race、vet 与差异。真实 Docker 测试需配置镜像；跳过容器测试不代表隔离验收。本轮最终 API 变更的验证状态见 TODO，历史通过记录不作为当前结果。

```sh
go run ./examples/basic
go run ./examples/contracts -scenario ledger
go run ./examples/contracts -backend wasi
go run ./examples/plugins presets/default.yaml
```

[MIT License](LICENSE)

TinyGo WASI 构建配置与功能验收见 [TinyGo 指南](docs/tinygo.md)。
