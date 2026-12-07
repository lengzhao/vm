# 技能行为验收场景

1. 仅执行图只装配状态、代码/部署读取、验证器、Runner、kernel、executor；无编译器依赖。
2. 编译器缺失 frontend/builder 立即失败；旧 goBinary/sandbox 编译器字段拒绝。构建环境只由 builder 选择，目标独立。
3. 替换 builder recipe 而工具链二进制不变，缓存仍失效；Probe 返回错误目标，在构建前拒绝。
4. 每个调用/批次内核只能断言到 ReadWriter；事务完成方法不可见。
5. A 启动成功、B 部分失败、C 未启动：按 B/A 清理，不 Stop C；清理使用独立 context。
6. 停止取消后用新 context 重试，成功释放项不重复停止，当前项及依赖仍保留。
7. 同一部署绑定重复 Create 幂等；不同绑定冲突；CAS 和部署命名空间隔离，不提供覆盖。
8. 失败、取消、DryRun 不发布状态或事件；持久批次回执与状态原子提交，恢复不重复执行已完成项。
9. 普通/race/vet/diff 串行验证；真实 Docker 测试必须明确镜像配置，不能把跳过称为通过实测。
