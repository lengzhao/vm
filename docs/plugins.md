# 插件开发与装配

公共契约在 cap，实现、配置、构造、注册和测试在 plugins。使用 PluginKit 的 Register 与 build.Build，不建立第二套注册中心，也不在业务路径隐式创建默认依赖。用户要求直接采用最终 API，不保留兼容层。

| 插件 | 职责 | 主要依赖 |
| --- | --- | --- |
| frontend/go | 策略、ABI、Gas 画像/插桩和入口 | policy、abi、injector、profiler |
| builder/local、builder/docker、builder/tinygo | 工具链探测和构建 | 无 |
| compiler/go、compiler/wasip1 | 编译流水线、缓存和清单 | frontend、builder，均必需 |
| policy/go、policy/artifact | 源码规则、代码接受规则 | reviewer、policy |
| deployment/validator | 部署地址和代码绑定校验 | 无 |
| deployment/default | 显式域输入、确定性地址、仅创建 | store、validator |
| storage/filesystem | 不可变代码与地址绑定 | 无 |
| execution/default | 调用树、Gas、事件、对象作用域 | contracts、runner、validator、binding；可选 meters、objects |
| executor/default | 事务执行和模拟完成 | state、kernel |
| query/default | ABI、静态与模拟估算 | policy、abi、contracts、validator、estimator、simulator |
| app/default | 业务能力组合 | compiler、deployer、contracts、executor、kernel、abi、estimation、simulation |
| app/batched、app/recoverable | 应用与批次能力组合 | app、batch |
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

默认根 ID 为 `vm`；Runtime.App() 类型为 cap/app.App，组合编译、部署、合约读取、执行、ABI 与 Gas 估算，不包含生命周期和诊断 getter。单能力根使用 assembly.BuildAs[T]，由返回的 Runtime 管理整图生命周期。

配置使用 root/plugins 与 use/config/deps；引用 ID 共享实例。assembly 不导入插件；注册包由宿主明确选择。YAML 仅接受单个文档，大小上限 1 MiB，未知配置字段报错。预设见 [default.yaml](../presets/default.yaml)。

只有 app/default、app/batched、app/recoverable 应用注册，批次门面的依赖键是 app。没有 engine/* 注册和旧构造别名。

## 能力边界

Compiler 只有 Compile，Frontend 准备源代码，Builder 负责工具链。编译器必须获得两项显式依赖，禁止工具链 flags、goBinary 或 sandbox 的旧配置入口。builder/local 拒绝 sandbox；builder/docker 要求 sandbox 配置。GoBinary、GoVersion 属于 builder 配置。每次构建提供非空 BuilderID，清单和缓存覆盖实际 recipe、目标、工具链及镜像身份。

Artifact 不含部署信息。Contract 嵌入 *Artifact 并带 Address、Deployment。ContractStore 只组合 ContractCreator.Create 与 ContractReader.Get；不能 Put、覆盖或读旧目录。代码仓库独立通过 Publisher.PutArtifact 导入、Reader.Describe/Open 按内容身份读取；该 PutArtifact 不等于覆盖部署。

policy/artifact 校验代码完整性、策略与保证；deployment/validator 实现 ContractValidator 校验地址绑定。execution/default 必须显式依赖二者，不存在 allowAnyPolicy 绕过开关。确定性由策略声明的保证判断，不能根据策略 ID 字符串推断。

执行内核仅使用 ReadWriter，不能通过类型断言取得事务完成权；executor 和 batch 管理提交与回滚。对象默认绑定属于 objects。并行与恢复必须共享状态和执行内核。

## 独立预设和多能力装配

`assembly.PolicyPlugins` 创建一组全新的安全检查和源码策略节点。`CompilerConfig` 只生成编译图，`ExecutionConfig` 只生成有状态执行图，`DefaultConfig` 将两组节点连接到同一策略，并补齐部署、查询与应用入口。每次生成都独立分配配置。宿主显式导入选用的插件。

单根按依赖可达性使用 `BuildAs[T]`。需要同时持有多项能力时，使用 `assembly.BuildInto[T](ctx, plugins)`，T 为带 JSON 标签的结构体值。每个顶层配置项必须对应字段，依赖引用同一个 ID 时共享实例。它复用 PluginKit 的 `build.BuildInto`，装配或启动失败只返回 T 的零值。成功后由调用方停止返回的 Runtime。见 [外部包示例](../assembly/typed_test.go)。

## 生命周期与验证

构造不启动工具链、容器或数据库。VM 优先使用 Start 和 Stop，缺少对应方法时分别使用 PluginKit 的 Prepare 和 Close。每个阶段只调用一个方法。包装器只释放自己创建的资源，依赖由图统一释放。整图类型检查后才 Start；失败逆序清理。Runtime.Stop(ctx) 逆序停止；取消保留待处理项，重试不会重复停止成功项。业务 context 贯穿构建、部署、读取与执行。

扩展测试使用只实现消费方所需接口的插件。验证命令顺序运行，避免两套真实构建重叠：

```sh
go test -p 1 -timeout 5m ./...
go test -race -p 1 -timeout 5m ./...
go vet ./...
git diff --check
```

本轮验证状态见 [TODO](../todo.md)。真实容器验收需显式环境；普通测试跳过容器不证明沙箱有效。完整性摘要不是来源认证，Process Runner 不提供不可信代码隔离。

`builder/tinygo` 配置和真实验收命令见 [TinyGo](tinygo.md)，复用 WASI 编译及执行图。
