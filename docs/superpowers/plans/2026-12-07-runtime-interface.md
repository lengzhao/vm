# Runtime interface implementation plan

**Goal:** 按用户已确认的设计，vm.Open 返回 vm.Runtime，仅暴露 App() capapp.App 和 Stop(context.Context) error。

**Architecture:** assembly.Build/BuildAs/Load 保留具体 Runtime 和 Result 诊断信息；应用字段私有化，通过 App() 读取。无旧字段或兼容 API。

**Approach:** 采用已批准的窄接口方案；直接返回 App 会丢失图生命周期，复制全部业务方法会扩大 Runtime 职责。

## Tasks

- [x] 添加根入口契约、应用能力透传、停止、失败 nil 接口测试，先验证失败。
- [x] 实现 vm.Runtime，显式处理构建错误以避免 typed nil；assembly.Runtime 增加 App() 并私有化字段。
- [x] 迁移全部调用方、示例、测试和当前文档；保留 Result 仅供装配用户访问。
- [x] 依次运行全量普通/race、vet、diff 检查，检查失败路径和单能力根。

本轮只实现并验证，不提交或推送。

## 验证记录

- 新契约测试先因缺少 vm.Runtime / App() 编译失败，实现后通过。
- 全量普通测试通过；独立审查未发现实质问题。
- 全量 race、go vet ./...、git diff --check 全部通过。
