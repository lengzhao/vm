---
name: vm-plugins
description: Use when adding, changing, integrating, or reviewing VM plugin capabilities, implementations, dependency graphs, lifecycle, or public APIs.
---

# VM 插件开发规范

目标：功能边界清晰，高内聚低耦合，按消费者需要声明窄能力。以最终版本为准，不保留兼容层、旧 API 或旧配置别名。

## 开始工作

在项目根运行 codegraph init，再使用 CodeGraph 定位。检查本次涉及的 cap 契约、调用方、Config/Deps 与默认/YAML 图；详见 [插件指南](../../../docs/plugins.md)。

## 分层

- cap/<领域>：稳定类型和最小能力契约，不依赖实现或 PluginKit。
- plugins/<能力>：实现、配置、构造、注册、测试共包；仅依赖 cap 契约与明确共享工具。
- assembly：配置图、共享实例、启动回滚与逆序停止。Options 只负责默认图选择。
- 根 vm：Open(ctx, assembly.Config)，不隐式注册全部插件，不维护上次调用结果。
- 不新增 internal、core 或 compat 实现/别名层；不保留旧 engine/* 注册名。

## 核心边界

- compiler 必须显式依赖 frontend 和 builder，不创建默认子模块，不接受工具链/沙箱兼容配置。
- frontend 提供源码规则、ABI、Gas 插桩/画像和入口；builder 负责工具链探测和构建，必须声明实际目标、版本化 Recipe、实际 Flags。
- 编译目标由 compiler 明确传入，与构建环境独立。缓存覆盖完整构建身份，不允许未知模型版本静默估算。
- Artifact 仅含代码与物化信息，不含部署地址或记录；Contract 绑定地址、DeploymentRecord 和 Artifact。
- 存储按内容发布不可变代码，Create/Get 只管理不可覆盖的部署绑定；不提供 Put 覆盖或旧目录读取。
- execution 内核只接收受限 ReadWriter，禁止获取 Commit/Rollback 或状态后端；executor/batch 持有事务完成权。
- 部署绑定验证与代码接受规则分开，均通过窄能力注入；策略 ID 不能充当保证证明。
- app 仅组合能力，不拥有子节点生命周期；仅执行根不要求编译/ABI/部署服务。
- Host、调用帧、对象会话、Gas meter 是每次调用的实例，不注册为全局共享节点。
- 复用 PluginKit Register/build.Build，不新建并行注册中心。

## 验收

新增边界先用失败测试验证；测试覆盖真实生产实现，不保留测试专用兼容门面。保留取消、Gas、事件、调用树原子性、状态冲突和持久恢复的行为覆盖。参阅 [注意事项](references/pitfalls.md) 和 [场景](references/scenarios.md)。

依次运行（不可重叠普通/race 真实编译流水线）：

```sh
go test -p 1 -timeout 5m ./...
go test -race -p 1 -timeout 5m ./...
go vet ./...
git diff --check
```

必要时使用可写临时 GOCACHE 和匹配的 Go 工具链；不更改全局环境。除非用户要求，不提交、推送或部署。
