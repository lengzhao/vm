# 合约 SDK 与运行时控制边界

`contractapi` 只公开业务 API：BlockHeight、BlockTime、Sender、ContractAddress、Log、DefaultObject、CreateObject、OpenObject、Call 和 Object 的 Get/Set/Delete/Owner/Transfer/Destroy。SDK 中没有计费初始化/重置、事件清空、通信绑定、协议结构、Gas panic 类型或嵌入源码变量。

## 控制面

`contractruntime` 实现单次合约进程的运行时。编译生成入口直接调用 Host 运行时的初始化、计费、事件收集、跨合约失败检查和 Gas panic 分类函数；插桩通过入口的私有 `__vmConsumeGas` 桥接计费。业务源码不能引用这些保留标识，SDK 不包装这些控制操作。初始化只发生在入口，未提供公开的 Reset/InitGas/InitObjectIO 方法。

`cap/protocol` 拥有协议类型、消息限制、错误码和费用常量，宿主不再依赖 SDK 的运行时细节。调用协议仍为 3，费用数值不变；执行与源码接受规则版本改为 controller 版本，旧产物必须重新编译部署。

## 包可见性不能替代源码限制

Go 导出可见性并不识别“不可信合约”。默认源码策略强制在可选 Reviewer 之前执行边界审查，禁止合约：

- 导入 SDK 之外的 VM 包，包括 runtime、cap、宿主根包及子包；别名、点导入、空导入同样拒绝。
- 引用 SDK 的非业务符号或生成入口保留的 `__vm` 标识。
- 使用 unsafe、编译器 `//go:` 指令、init 或 recover 绕过控制面及 Gas 失败。

该检查不会随 EnableSecurityChecks 关闭，也不能被自定义 SourcePolicy 放宽。自定义 SourcePolicy、Frontend、Builder、Runner 和产物生产者仍是可信扩展；Process 的开发模式不是不可信 Go 源码的 OS 安全沙箱。包拆分和 AST 限制不构成对任意恶意 Go/插件的隔离证明。

## 单一源码与构建身份

SDK 的唯一可编辑定义位于 `contractruntime/sdk.go.tmpl`，同时生成公开 SDK `contractapi/api.go` 和类型分析用的 `gosource/sdk.go.tmpl`。新增函数还需在 `abi/effects.go` 的 `sdkEffects` 中声明副作用。运行以下命令更新并验证。

```sh
go generate ./contractapi
```

编译器将 SDK 模板、运行时、cap/protocol 和正式 binary 依赖导出的源码的完整源码写入独立构建目录，使用同一模块路径本地构建，无旧 SDK 或模块替换兼容路径。生成文件一致性测试防止本机 SDK 与合约内 SDK 漂移；SourceFiles 返回独立副本，完整路径/源码 map 的规范 JSON 进入 runtime digest 与缓存身份。

## 验证

SDK 导出面测试限制函数、类型、方法及字段；恶意合约测试覆盖计费重置、事件清理、通信重绑、运行时导入/函数值、生成计费桥接篡改、伪造 Gas panic、recover、unsafe/linkname。测试在启用和关闭可选安全检查时均运行。

原计费、事件、对象协议及跨合约协议测试迁到 runtime 实现包。真实编译执行测试及六类合约示例继续验证 Process/WASI 的正常调用、Gas、失败回滚和事件语义。

## 第一性原理与最小结构

按调用者需要划分权限：合约需要业务操作，执行框架需要初始化和结果收集。使用 Host 实现模块与 Contract 薄封装即可；不新增 Host Go interface、空 Controller 或注册适配层。

contractapi 只转发需要给合约使用的业务方法。入口可以导入 contractruntime；原始合约源码对 VM 的导入只能是 contractapi。标准库仍由既有策略限制。每个独立可执行文件/WASI 模块只处理一次调用，因此无需为尚不存在的进程内多会话后端预建会话抽象。

contractruntime 位于合约进程/模块内，不应当被当作进程外可信授权主体。真正的对象授权、作用域、调用边界、费用下界校验、状态事务提交由 VM 的宿主侧执行。原生 Go 的精确控制点计费仍依赖受信任的编译与插桩；包封装不是任意恶意原生代码的隔离证明。

泛型业务函数 Encode/Decode、CallAs、GetAs/SetAs 也属于 contractapi；其内部使用严格 binary 入口，计费与错误锁存由可信 runtime 持有。
