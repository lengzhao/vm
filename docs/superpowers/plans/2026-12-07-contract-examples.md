# 合约示例实现计划

用户已确认：按新 API 补齐基础 ABI、状态计数器、余额转账、对象所有权、跨合约调用、Gas 与失败回滚，附运行说明和测试。不恢复旧 API。

采用独立 Go 合约文件与统一 examples/contracts 宿主入口，通过 embed 读取原始源码。Process/WASI 使用相同业务代码；不继续复制 Add 示例。对象场景显式装配 owner authorizer，其余使用默认图。示例使用临时存储，停止时有独立清理预算。

- [x] 编写真实编译执行的场景测试，先验证缺少示例时失败。
- [x] 实现六份独立合约及统一宿主入口，断言成功、授权失败、业务失败、OOG 与调用树回滚。
- [x] 更新现有重复入口，使名称对应实际场景；编写运行说明及预期结果。
- [x] 运行示例普通/race、全量测试、vet/build、diff 检查；独立审查最终差异。

本轮不提交、推送或创建 MR。

## 验证记录

- 新示例测试先因缺少 Run/Options 编译失败，实现后 6 场景 × Process/WASI 共 12 个组合全部通过。
- 最终全量 `go test -p 1 -timeout 5m ./...`、对应 `-race`、`go build ./...`、`go vet ./...`、`git diff --check` 全部通过（macOS/arm64，Go 1.26.1）。
- 实跑 `go run ./examples/contracts` 和 `go run ./examples/contracts -backend wasi`，各输出 6 条 JSON，核对场景顺序、执行后端、75/25 余额和 OOG 的 500 Gas 诊断。
- 独立审查未发现实质问题。本轮未启用真实 Docker 测试；Process/WASI 结果不代表 Docker 隔离验收。
