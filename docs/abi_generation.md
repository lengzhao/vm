# ABI 生成

应用调用 App.GenerateABI，源码工具可调用 gosource.ExtractCallableABI。前者通过 frontend/go 执行配置的源码策略，后者适合独立分析。编译流程通过同一前端生成 ABI、Gas 画像、插桩代码和入口。

[ABI v3](abi-v3.md) 定义 view 和 returns_error。[调用协议](call_protocol.md) 使用 cap/abi 的数据结构。固定样本见 [共享向量](v05.md)。
