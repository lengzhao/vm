# 插件优先最终 API 实施清单（2026-12-07）

本清单取代此前保留兼容层的完成记录。当前实现已按最终 API 收敛，以下验证已由本轮最终代码的实际运行结果确认。

- [x] cap/plugins/assembly 分层，移除 internal 实现层。
- [x] 移除 core、compat、engine 别名、engine/* 注册和旧便利方法及最近结果 getter。
- [x] vm.Open 显式配置；Runtime.App()、assembly.Options 与默认根 vm。
- [x] app/default、app/batched、app/recoverable 使用 app 依赖。
- [x] compiler 必须显式依赖 frontend、builder；构建环境配置归 builder。
- [x] Artifact 与 Contract/DeploymentRecord 分开；部署不修改输入代码。
- [x] 不可变代码仓库与仅创建的地址绑定分开；删除 Put、覆盖和旧目录读取。
- [x] 内核显式依赖代码与绑定两种 validator；删除 allowAnyPolicy。
- [x] BuilderID 必填，删除历史清单字节钉定兼容测试。
- [x] 更新当前架构、API 示例与预设；历史功能记录保留为历史。
- [x] 最终代码普通测试：go test -p 1 -timeout 5m ./...（Go 1.26.1，通过）
- [x] 最终代码 race：go test -race -p 1 -timeout 5m ./...（通过）
- [x] 最终代码 go vet ./... 与 git diff --check（通过）。
- [x] 最终 API 独立审查与实际环境边界确认（审查问题均已修复；真实 Docker 隔离集成测试已补验通过）。

真实 Docker 与 Linux 容器验收结果见下方补充记录。未提交、推送或部署。

## 最终验收记录

- Go 1.26.1，独立临时 GOCACHE，普通/race/vet 串行运行，均退出 0；diff 检查通过。
- 审查修复：预设 binding 节点、请求地址与绑定一致性、空插件结果、损坏已有部署拒绝修复、CGO 申报/拒绝、Docker 输出文件名、当前文档旧入口。
- 保留安全、Gas、调用树、事务、持久化恢复的行为测试，删除只验证兼容 API 的测试；不保留测试专用兼容门面。
- 核心/旧入口/旧配置/旧存储读取均已移除。根入口 vm.Open 不隐式注册插件。
- 未提交、推送、部署；此前未配置 VM_DOCKER_IMAGE 的缺口已由本次 Docker 补验覆盖。

## Docker 补充验收（2026-12-07）

- 环境：OrbStack Docker 28.5.2，Linux/arm64，Go 1.26.1。
- 实际沙箱镜像：golang:1.26.1-alpine，固定本地 ID `sha256:18e21b717a70267b4dffa2ef112863535d2265973f80649d69ce41ab3e407fd3`。
- 设置 VM_DOCKER_IMAGE 和 VM_DOCKER_GO_VERSION 后，分别运行普通与 race 的 `go test -count=1 -p 1 -timeout 5m -v ./plugins/sandbox/docker ./assembly ./examples/integration`，两轮均通过，未跳过真实 Docker 测试。
- 覆盖非 root、只读文件系统、禁网、内存/CPU/PID 配额、tmpfs、OOM、PID 耗尽、后代取消清理、构建挂载边界、真实编译执行、失败回滚、多对象授权与恢复重放。
- Linux 全量镜像：golang:1.26.1-bookworm，固定 ID `sha256:66e2cffd53b9df1f64f3dabe15d74fb8da385ff7ea2bffd9f1aa88d4aaa62d08`，自带 GCC；源码与模块缓存只读挂载，测试缓存独立，容器禁网。
- 容器内依次运行 `go test -count=1 -p 1 -timeout 5m ./...`、`go test -race -count=1 -p 1 -timeout 5m ./...`、`go vet ./...`，均退出 0。容器内不挂 Docker socket，真实沙箱用例由前述两轮单独覆盖。
- 测试容器均已退出；`vm-d1-*` 和 `vm-validation-linux-20261207` 均无残留。
- 未修改项目代码；仅补充验收记录。无提交、推送或部署。
