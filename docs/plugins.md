# 插件开发与装配

公共契约在 cap，实现、配置、构造、注册和测试在 plugins。使用 PluginKit 的 Register 与 build.Build，不建立第二套注册中心，也不在业务路径隐式创建默认依赖。用户要求直接采用最终 API，不保留兼容层。

| 插件 | 职责 | 主要依赖 |
| --- | --- | --- |
| frontend/go | 策略、ABI、Gas 画像/插桩和入口 | policy、profiler |
| builder/local、builder/docker、builder/tinygo | 工具链探测和构建 | 无 |
| compiler/go、compiler/wasip1 | 编译流水线、缓存和清单 | frontend、builder，均必需 |
| policy/go、policy/artifact | 源码规则、代码接受规则 | 各自独立配置 |
| deployment/validator | 部署地址和代码绑定校验 | 无 |
| deployment/default | 显式域输入、确定性地址、仅创建 | store、validator |
| storage/filesystem | 不可变代码与地址绑定 | 无 |
| execution/default | 调用树、Gas、事件、对象作用域 | contracts、runner、validator、binding；可选 meters、objects |
| executor/default | 事务执行和模拟完成 | state、kernel |
| gas/estimator | 静态估算与模拟执行 | contracts、estimator、simulator |
| app/default | 业务能力组合 | compiler、deployer、contracts、executor、abi、estimation |
| state/memory、state/mvcc、state/bbolt | 状态事务、快照或持久恢复 | 无 |
| batch/ordered、batch/recoverable | 有序调度和恢复 | 状态、事务执行器；恢复另需 contracts |
| objects/transactional、objects/owner | 对象作用域及授权 | authorizer、无 |
| runner/process、runner/docker、runner/wazero | 单帧执行 | 无 |

## 入口与配置

```go
// 调用方显式导入所需 plugins 包或 plugins/all。
cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: "./contracts"})
rt, err := vm.Open(ctx, cfg)
// 检查 err 后使用 rt.App()，结束时调用 rt.Stop(ctx)。
```

默认根为 vm。vm.Open 和 vm.Load 返回 *vm.Runtime，App() 仅提供编译、部署、合约读取、执行、ABI 和 Gas 估算。单独的编译或执行根使用 assembly.BuildAs[T]。

配置使用 root/plugins 与 use/config/deps；引用 ID 共享实例。assembly 不导入插件；注册包由宿主明确选择。YAML 仅接受单个文档，大小上限 1 MiB，未知配置字段报错。预设见 [default.yaml](../presets/default.yaml)。

批次和 App 是并列根，示例见 [并行执行](parallel_execution.md)。

## 能力边界

frontend/go 在 Prepare 和 GenerateABI 中共用审查流程，源码边界不可关闭。gosource 持有语法和类型信息，cap/abi 只描述 ABI v3。插桩使用独立可写语法树，画像读取原始语法树。

assembly.Options.Target 与 RequireDeterminism 派生各节点配置。policy/go 负责源码，policy/artifact 只读取显式 acceptedPolicies、目标及保证要求。执行宿主无需链接 Go 类型分析。运行 go generate ./presets 更新 YAML。

Compiler 只有 Compile，Frontend 准备源代码，Builder 负责工具链。编译器必须获得两项显式依赖，禁止工具链 flags、goBinary 或 sandbox 的旧配置入口。builder/local 拒绝 sandbox；builder/docker 要求 sandbox 配置。GoBinary、GoVersion 属于 builder 配置。每次构建提供非空 BuilderID，清单和缓存覆盖实际 recipe、目标、工具链及镜像身份。

Artifact 不含部署信息。Contract 嵌入 *Artifact 并带 Address、Deployment。ContractStore 只组合 ContractCreator.Create 与 ContractReader.Get；不能 Put、覆盖或读旧目录。代码仓库独立通过 Publisher.PutArtifact 导入、Reader.Describe/Open 按内容身份读取；该 PutArtifact 不等于覆盖部署。

policy/artifact 校验代码完整性、策略与保证；deployment/validator 实现 ContractValidator 校验地址绑定。execution/default 必须显式依赖二者，不存在 allowAnyPolicy 绕过开关。确定性由策略声明的保证判断，不能根据策略 ID 字符串推断。

执行内核只使用 ReadWriter，executor 和 batch 管理提交与回滚。静态估算与恢复调度消费 ContractResolver，存储 Get 只读原始绑定。执行预算沿调用链传递，内层只能缩短期限。

每个调用帧由 execution/default 绑定实际地址。Runner 用 `callcontext.FrameAddress(ctx)` 读取地址，通过 `capobjects.ObjectsFromContext(ctx)` 取得统一对象会话。空 ID 在帧内访问默认字段，非空 ID 交给可选的 objects/transactional 会话。两者共享事务、只读限制和错误锁存，退出时由执行内核关闭。自定义授权器需支持只读命令 `exists`，对象从未创建时 owner 为空。

## 独立预设和多能力装配

CompilerConfig 生成编译图，ExecutionConfig 生成执行图，DefaultConfig 组合二者并加入部署、估算和最小 App。宿主显式导入插件。

单根按依赖可达性使用 `BuildAs[T]`。需要同时持有多项能力时，使用 `assembly.BuildInto[T](ctx, plugins)`，T 为带 JSON 标签的结构体值。每个顶层配置项必须对应字段，依赖引用同一个 ID 时共享实例。它复用 PluginKit 的 `build.BuildInto`，装配或启动失败只返回 T 的零值。成功后由调用方停止返回的 Lifecycle。见 [外部包示例](../assembly/typed_test.go)。

## 生命周期与验证

构造不启动工具链、容器或数据库。插件通过 PluginKit 的 `Prepare(context.Context) error` 获取资源，通过 `Close(context.Context) error` 释放。包装器只释放自己创建的资源，依赖由图统一释放。整图类型检查后按依赖顺序 Prepare。失败时逆序清理已尝试准备的插件，包括部分失败的当前插件。仅实现 Close 的插件在整图启动成功后才参与关闭。Runtime.Stop(ctx) 逆序停止；取消保留待处理项，重试不会重复停止成功项。业务 context 贯穿构建、部署、读取与执行。

扩展测试使用只实现消费方所需接口的插件。验证命令顺序运行，避免两套真实构建重叠：

```sh
go test -p 1 -timeout 5m ./...
go test -race -p 1 -timeout 5m ./...
go vet ./...
git diff --check
```

本轮验证状态见 [TODO](../todo.md)。真实容器验收需显式环境；普通测试跳过容器不证明沙箱有效。完整性摘要不是来源认证，Process Runner 不提供不可信代码隔离。

`builder/tinygo` 配置和真实验收命令见 [TinyGo](tinygo.md)，复用 WASI 编译及执行图。

## 从 v0.3.0 迁移

- 将 `plugins/artifact`、`plugins/callcontext`、`plugins/hostprotocol`、`plugins/contractruntime` 的 import 路径去掉 `plugins/` 前缀。合约仍只导入 `contractapi`。
- 自定义插件的 Start、Stop 方法改为 Prepare、Close。宿主继续调用 `Runtime.Stop(ctx)`，包装器不要再次关闭图中的依赖。
- 源码工具迁入 gosource，ABI 数据迁入 cap/abi。Go 插桩、ABI 生成和入口生成由 frontend/go 负责。独立库 sandbox/docker、statefile 和 defaultobject 移到顶层。
- 编译器内嵌的 runtime 源文件路径与内容已变化。升级前重建合约并核对产物清单、部署引用及链上配置，不要把新旧产物视作相同构建。

### 账户与具名对象资产

合约只需导入 `github.com/lengzhao/vm/contractapi`。账户操作 `BalanceOf(address)`、`Transfer(to, amount)`、`Collect(amount)` 返回 `(string, error)`，调用宿主提供的逻辑地址 `asset` 上的同名方法。宿主应保留该地址、认证直接调用者并执行收款授权。金额为最小单位的十进制字符串。

具名 Object 的可选能力走当前帧的 ObjectSession，不经账户方法路由。命令 `balance` 返回 Balance，`expiry` 返回非零 Expiry，分别对应 `o.Balance()`、`o.ExpireHeight()`。写命令 `deposit` 使用 Amount，`withdraw` 使用 To 和 Amount，`renew` 使用正数 Blocks，对应 `o.Deposit(amount)`、`o.Withdraw(to, amount)`、`o.Renew(blocks)`。金额使用无前导零的正十进制整数，最多 256 位，余额可以为零。三个写方法只返回 error。默认对象不接受这些命令。

宿主应在同一事务中完成授权、账本借贷、有效期检查和回滚。内置 objects/transactional 仅提供字段和所有权，没有资产或租期能力，拒绝这些扩展命令。只有实现这些命令的 ObjectService 才能提供相应能力。调用帧、租期和账户服务均不依赖全局状态。
