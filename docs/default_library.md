# 合约侧 API 参考

合约导入 `github.com/lengzhao/vm/contractapi`；宿主使用 `vm.Open` / `assembly`。两者不能混用，合约不得导入宿主根包。

## 已实现 API

- 上下文：`BlockHeight() uint64`、`BlockTime() uint64`、`Sender() string`、`ContractAddress() string`。
- 事件：`Log(eventName string, keyValues ...any)`。只有成功提交返回事件；失败、OOG、DryRun 不发布。
- 句柄初始化：请使用 `OpenObject` 或检查 `CreateObject` 成功后再操作。零值和创建失败返回的句柄无效，不能访问默认对象。
- 对象查询：`ID() string` 返回句柄 ID，`Exists() (bool, error)` 查询对象是否存在，已销毁对象返回 false 且 ID 不可复用。
- 默认对象：`OpenObject("")` 无需创建，`Owner()` 固定返回实际合约地址，不可转移或销毁，提供 `Get(key) ([]byte,bool,error)`、`Set(key string, value []byte) error`、`Delete(key string) error`。读写限于当前执行合约，共享本次事务。
- 多对象（需启用 E3 插件）：`CreateObject(id string) (Object,error)`、`OpenObject(id string) Object`；对象另提供 `Owner() (string,error)`、`Transfer(owner string) error`、`Destroy() error`。Get/Set/Delete 复用同一对象类型。普通对象 ID 为合约内唯一的非空字符串。
- 跨合约：`Call(contract, function string, args ...any) ([]byte,error)`，共享整条调用链的状态事务、Gas 和有序事件；子调用失败使整链失败。

`OpenObject` 只创建句柄，实际操作时检查存在及权限；不提供按 owner 列举对象。根 Sender 由宿主认证，子 Sender 是调用合约。对象 Transfer 只转移所有权，不是货币转账。

详见 [默认对象](object_runtime.md)、[多对象](objects.md)、[跨合约](cross_contract.md)、[调用协议](call_protocol.md)、[开发者指南](developer_guide.md)。

## 运行时边界

contractapi 不再导出 InitGas、ResetGas、ConsumeGas、GasUsed、Reset、DrainEvents、InitObjectIO、协议类型或源码包。编译生成入口直接调用 contractruntime 的初始化、计费、事件收集与错误分类函数；SDK 只筛选封装业务方法，不提供控制操作。

合约只能导入 VM 的 contractapi 包，不能导入运行时、cap 或宿主实现。所有默认源码策略均强制检查：禁止运行时导入、编译指令、unsafe、init、recover 和 __vm 标识，关闭可选安全检查或自定义 SourcePolicy 不能跳过该边界。自定义 Frontend/SourcePolicy/Builder 仍属于可信扩展，不是面对恶意插件的隔离机制。详见 [SDK 与运行时边界](contract_runtime_boundary.md)。

## 未提供的能力

账户余额/资产转账、共享授权、统一资产标准、哈希工具 API、对象枚举，以及合约升级迁移尚未提供。宿主可以通过窄能力插件扩展，但应版本化执行规则、明确确定性与事务边界，不能把旧目标态伪装为可用 API。
