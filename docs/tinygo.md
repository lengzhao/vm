# TinyGo 构建与运行

`builder/tinygo` 是独立的本机构建插件，复用 `compiler/wasip1`、Go 前端及 `runner/wazero`。只接受 `wasip1/wasm`；默认 Go 构建器不变。需安装 TinyGo、兼容的 Go 和 wasm-opt。

在现有 WASI 插件图中替换 builder 节点：

```yaml
builder:
  use: builder/tinygo
  config:
    binary: /opt/tinygo/bin/tinygo
    goRoot: /opt/go
    wasmOpt: /opt/binaryen/bin/wasm-opt
# 确定性模式在现有 policy/go 节点的 config 中增加：
# deterministic: true
# intBits: 32
```

建议从 assembly.Options 设置 Target 为 wasip1/wasm、IntegerBits 为 32，并打开 RequireDeterminism，再选择 TinyGo 和 wazero。手写 YAML 时需同步 compiler 和 validator 的 intBits 及 validator.acceptedPolicies。确定性合约须在 `policy/go` 配置 `deterministic: true` 和 `intBits: 32`。其策略 ID 带 `-int32` 后缀，与默认的 64 位策略隔离；编译器在构建前拒绝整数模型不匹配的工具链，默认产物校验也拒绝不同策略混用。TinyGo WASI 内部 int/uint 为 32 位，ABI 继续仅允许固定宽度整数。

compiler 选择 `compiler/wasip1`，runner 选择 `runner/wazero`，validator 的目标设为 `wasip1/wasm`。首次编译可在 compiler config 中设置 `buildTimeout: 3m`。

Probe 实测 TinyGo、Go、wasm-opt 版本，三者二进制摘要共同参与工具链摘要；实际 target/flags 和版本化 recipe 纳入产物清单及缓存。固定发行目录中的支持源码/目标文件属于可信工具链，不能在编译期间修改。构建不访问模块网络，binary v0.4.0 的依赖源码由正式模块临时物化；VM 不保留副本。

可使用以下环境变量对现有 WASI 和类型化编解码测试切换到真实 TinyGo：

```sh
VM_TEST_TINYGO=/opt/tinygo/bin/tinygo \
VM_TEST_TINYGO_GOROOT=/opt/go \
VM_TEST_WASMOPT=/opt/binaryen/bin/wasm-opt \
go test -p 1 -timeout 10m ./assembly ./plugins/builder -run 'TestTypedCodec|TestWASI|TestTinyGo' -v
```

不设置这些变量时仍验证标准 Go WASI。真实验收使用 TinyGo 0.45.0、Go 1.26.1。TinyGo 对 Go 标准库的支持不同于标准编译器；支持范围以具体合约实际编译与运行结果为准。

本轮验收通过：真实 TinyGo 类型化跨调用与对象读写、错误回滚、Bbolt 恢复重放、32位策略及错配拒绝、WASI 事件/估算/并发/解释器/隔离/资源限制；全仓普通测试、race、vet 和差异检查也通过。未配置真实 Docker 镜像，Docker 环境验收不包含在上述实际执行范围内。
