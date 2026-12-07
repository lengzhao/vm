# 模块化架构

2026-12-07 起以插件优先架构为准：公共契约在 cap，实现在 plugins，assembly 管理装配；不使用 internal 实现层，也不保留 core、compat 或 engine 别名。根入口为显式配置的 vm.Open，业务门面为 Runtime.App()。

- [当前架构](architecture.md)
- [插件契约、扩展与配置](plugins.md)
- [设计依据](superpowers/specs/2026-12-07-plugin-first.md)
- [实施清单](superpowers/plans/2026-12-07-plugin-first.md)

核心分离是源码准备/构建环境、不可变代码/部署绑定、调用树执行/事务完成；插件数量不是衡量模块化的指标。

最终 API 将无地址的 Artifact 与含 Address/Deployment 的 Contract 分开；代码按内容身份保存，部署只创建不覆盖。代码接受与部署绑定分别验证，编译器显式依赖 Frontend 和 Builder。历史兼容版完成记录已被取代，本轮验证状态以实施清单为准。
