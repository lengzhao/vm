# Go 合约 VM 架构

cap 定义公共契约，plugins 实现并注册插件。assembly 管理配置和生命周期，vm.Open 与 vm.Load 返回 *vm.Runtime。宿主显式选择注册包。

## 构建平面

`frontend/go` 负责源码策略、ABI、Gas 画像与插桩、入口生成。`compiler/go` 与 `compiler/wasip1` 必须显式依赖 Frontend 和 Builder；编译器不接收工具链或沙箱配置。`builder/local` 与 `builder/docker` 独立负责探测及构建；local 拒绝 sandbox，Docker 要求 sandbox 配置。目标平台和构建环境分开，BuilderID 为必填的构建身份。

`cap/artifact.Artifact` 是不含 Address、Deployment 的代码数据，ExecutablePath 仅是本地物化位置。代码身份为清单摘要。`cap/contract.Contract` 嵌入 `*Artifact`，另有 Address 和 `*DeploymentRecord`；部署绑定不反向修改输入代码。

## 执行平面

`execution/default` 管理完整调用树，依赖 contracts、runner、代码接受 validator 和部署绑定 binding；后两者分别是 `ArtifactValidator` 与 `ContractValidator`，不能互相替代。内核只接收 ReadWriter，不掌握 Commit/Rollback 或 StateStore。

`executor/default` 拥有 Begin/Commit/Rollback：执行成功才提交，模拟始终回滚。批次服务直接消费事务执行能力并控制有序提交或恢复；恢复状态与回执在同一事务中持久化。对象作用域绑定属于 objects，不属于状态后端。

## 应用与生命周期

frontend/go 提供 ABI，gas/estimator 提供估算。app/default 只组合六项业务能力。多根图使用 assembly.BuildServices[T] 或 LoadInto[T]，批次与单次调用共享状态和内核。

构造不获取活动资源；图完成后按依赖序 Prepare，失败逆序回滚。`Runtime.Stop(ctx)` 逆序停止，取消时保留未完成项供重试。业务操作贯穿调用者 context，每次结果携带 Gas 和事件，无最近结果 getter。

## 存储不变量

代码保存在 `.artifacts/<id>/{code.json,artifact}`；部署绑定保存在 `deployments/<address>.json`。ContractStore 仅组合 Create/Get；相同绑定幂等，冲突拒绝，不覆盖、不读取旧布局。代码仓库独立提供 Describe/Open。

完整调用树成功才提交；失败丢弃事件；提交不确定时隔离后端并重开核对。时间与资源故障不等于确定性业务失败。详见 [插件指南](plugins.md)、[产物](artifact_manifest.md)、[部署](deployment.md)。
