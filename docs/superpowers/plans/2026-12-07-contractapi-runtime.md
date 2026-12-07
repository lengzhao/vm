# Contract API / runtime boundary

用户已批准拆分 SDK 与控制面，同步入口/插桩并补恶意合约测试，无旧 API 兼容。

设计：contractapi 仅保留上下文、事件提交、对象和跨合约业务操作。cap/protocol 拥有协议类型、限制、Gas 常量；plugins/contractruntime 拥有运行时实现和生成入口使用的 Host 控制函数。源码审查无条件禁止合约导入 VM 的其他包、访问控制符号和 __vm 标识符。包拆分不能替代该审查。

SDK 薄门面由 runtime 的模板生成，编译时嵌入同一模板；测试检查生成文件一致，避免仓库 SDK 与独立构建 SDK 漂移。SDK 不封装重置或控制函数；入口调用 Begin 初始化，插桩通过入口的私有桥接计费。完整源码 bundle 进入 runtime digest 与编译缓存，更新运行时版本使旧产物不能静默接受。

- [x] 添加 SDK 导出面、runtime 导入及控制绕过攻击测试，先验证失败。
- [x] 迁移协议、运行时、SDK，调整源码打包与摘要。
- [x] 更新生成入口与插桩桥接，迁移调用方和测试，无兼容别名。
- [x] 文档与全量普通/race/build/vet；真实 Process/WASI 和合约示例回归，独立审查。

保留上轮未提交的合约示例；本轮不提交或推送。

用户补充确认：采用 Host 模块 + 筛选后的 Contract 薄封装，不新增 Go Host interface 或适配层；合约对 VM 的 import 仅允许 contractapi。标准库保持既有策略限制。

第一性原理复核：空 Controller 仅转发全局状态，不增加边界，已移除；入口直接使用 Host 控制函数，SDK 只筛选转发业务 API。权限审查与宿主授权/事务权仍保留。

## 最终验证

- SDK 导出面及 Host 直接导入测试先失败，迁移后通过；保留原协议/计费/对象/调用覆盖并迁到 runtime 包。
- 收敛方案时有一轮旧 race 任务因源码在运行期间变化而失效，已丢弃该轮结果；最终源码固定后重新串行验证。
- 最终 `go test -p 1 -timeout 5m ./...`、对应 `-race`、`go build ./...`、`go vet ./...`、`git diff --check` 全部通过（macOS/arm64、Go 1.26.1）。
- 6 类合约 × Process/WASI 共 12 个组合通过，含 OOG、状态回滚、事件、余额和对象授权。
- 固定 Go 1.26.1 Docker 镜像下 `go test -count=1 -p 1 -timeout 5m -v ./plugins/sandbox/docker ./assembly ./examples/integration` 通过，无失败或跳过；本轮真实 Docker 使用普通模式，全量宿主测试另含 race。
- 最终静态 Host API + SDK 薄封装已独立只读审查，未发现实质问题。
