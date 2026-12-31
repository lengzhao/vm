# View 执行边界

执行内核按已验证的 ABI 决定每个入口的权限。Write 调用 View 时子帧同样只读。
宿主 CrossCallRequest.ViewOnly 要求目标显式声明 View，View 父帧只允许这种请求。
目标仍须通过 Kernel.Get 的地址、绑定和产物验证。链上 Active 判断由接入方
的 ContractReader 或绑定验证器实施。当前 SDK 的通用调用不授予 ViewOnly，
V02 静态分析也禁止 View 使用它。合约内直接 Go 调用依赖 V02 的可达性证明。

只读帧只向对象服务提供拒绝 Set/Delete 的状态视图，对象命令只放行 get、exists 和 owner。事件在跨调用携带及最终返回时检查。违规锁存为整个调用树的 CALL_FAILURE，
忽略错误仍会导致根执行失败，清除数据与事件并保留 Gas。沿用原有深度、计量
及外层执行器的事务回滚，模拟执行同样遵守帧权限。宿主负责请求配额。

运行 go test -count=1 ./plugins/execution -run TestViewFrame 验证。
