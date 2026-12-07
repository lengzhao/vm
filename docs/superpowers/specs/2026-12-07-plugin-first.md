# 插件优先最终 API 设计（2026-12-07）

本版取代此前保留 core、compat 和 CompiledContract 运输结构的设计；用户明确要求直接采用最终架构，不承担旧调用或存储布局兼容。

- cap 定义数据与窄能力；plugins 实现、配置、构造、注册和测试共包；assembly 管理图与生命周期，无 internal 实现层。
- 根 API 只有 vm.Open(ctx, assembly.Config) 返回 vm.Runtime 接口（App()、Stop(ctx)）；assembly.Build 返回具体 *assembly.Runtime 供诊断。宿主显式注册插件；Runtime.App() 为 cap/app.App，默认根 ID 是 vm。DefaultConfig 接收 assembly.Options。
- 应用只注册 app/default、app/batched、app/recoverable，批次依赖键为 app；移除所有 engine/*、core 与 compat 别名及便利 API、最近结果 getter。
- Frontend 与 Builder 是编译器必需的显式依赖。工具链和 sandbox 配置属于 builder，local 拒绝 sandbox，docker 要求 sandbox。清单 BuilderID 必填，不接受旧字段缺省。
- Artifact 仅表示代码，不含 Address、Deployment。Contract 嵌入 *Artifact，并带 Address 和 *DeploymentRecord；DeploymentRequest.Artifact 显式承载输入代码，部署不修改它。
- 不可变代码放在 .artifacts/<id>/{code.json,artifact}，部署绑定放在 deployments/<address>.json。ContractStore 只有 Create/Get；无覆盖、Put 或旧布局读取。代码仓库 Describe/Open 独立。
- 代码 ArtifactValidator 与部署 ContractValidator 分开；内核必须显式依赖 validator 和 binding，不设置 allowAnyPolicy 绕过。
- 调用树内核只获取 ReadWriter，executor 与 batch 拥有事务完成权；对象绑定属于 objects。单能力根使用 BuildAs[T]。

验收以最终代码的普通测试、race、vet、差异检查和审查为准；此前兼容版通过记录已经被本设计取代，不证明本轮通过。状态见 [计划](../plans/2026-12-07-plugin-first.md)。
