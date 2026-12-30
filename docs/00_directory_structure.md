# 目录结构

```text
cap/            按领域划分的公共数据和窄能力
plugins/        可装配的实现、配置、注册和测试
assembly/       配置图、Options、Lifecycle 与生命周期
vm.go           显式配置的 Open 入口
contractapi/    合约侧 SDK
contractruntime/ 编译器拥有的运行时、控制器及 SDK 源模板
cap/abi/        ABI v3 数据契约
gosource/       Go 源码分析、类型与副作用检查
artifact/       产物摘要、清单、校验及读取
callcontext/    调用上下文与 Gas 限制传递
hostprotocol/   宿主与合约之间的请求和响应处理
presets/        显式装配图
examples/       使用示例
  contracts/    六类合约场景的统一命令入口
  contractdemo/ 示例宿主、行为测试与 contracts/*/contract.go 独立合约源码
architecture/   依赖方向测试
```

无 internal 实现层、core、plugins/compat 或 engine 注册层。调用树内核在 plugins/execution，事务完成在 plugins/executor，源码准备在 plugins/frontend/golang，工具链执行在 plugins/builder，业务组合在 plugins/app。

代码与部署的数据分别定义在 cap/artifact、cap/contract、cap/deployment，存储实现在 plugins/storage。目录布局见 [产物清单](artifact_manifest.md)，依赖方向见 [架构](architecture.md)。
