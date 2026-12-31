# ABI v3 与调用协议 v5

当前只支持 ABI v3、协议 v5。旧产物需要重新编译部署，不自动探测或兼容 JSON 业务结果。

## 业务类型

公开函数支持固定宽度整数、bool、UTF-8 string、数组、切片和结构体；byte/rune 分别归一为 uint8/int32，命名类型按布局归一。只允许一个业务返回值，可附末尾 error；多项结果使用显式 struct。无业务返回值以 unit 类型和空 payload 表示。error 是状态，不编码到 payload。

禁止 int/uint/uintptr、浮点、map、interface、指针、递归类型、自定义 BinaryMarshaler/BinaryUnmarshaler，以及任何 binary 标签。结构体字段必须全部导出，不允许嵌入字段。公开泛型函数仍拒绝，SDK 的泛型辅助函数可供合约内部使用。

`gosource.ExtractCallableABI` 用 go/types 解析签名并记录 schema；Compile 与 GenerateABI 共享同一校验。字段按声明顺序，schema 比较包含字段名，包路径/类型别名不参与身份比较。字段重排/增删/改类型需要迁移；Object 的 raw 字节不包含类型身份，不应尝试从字节猜测类型。

## binary payload

直接依赖 [lengzhao/binary v0.4.0](https://github.com/lengzhao/binary/releases/tag/v0.4.0) 的严格有界入口；VM 不维护库源码副本。整数为固定宽度小端；string/[]byte/slice 为 uint32 小端长度加内容。普通数组不带长度，[N]byte 带长度并严格要求等于 N。nil 和空 slice 编码相同，解码归一为空 slice。

JSON 只作传输外壳，每个参数和结果是 `{type, data}`：type 为递归布局，data 为 binary 字节的标准 base64。主机 Go API 的 Args 接受具体类型，例如 `int64(10)`，不能用默认 int、json.Number 或 float64 代替。

```json
{"version":5,"function":"Add","args":[{"type":{"kind":"int64"},"data":"CgAAAAAAAAA="},{"type":{"kind":"int64"},"data":"FAAAAAAAAAA="}]}
```

成功响应示例（gas 由实际执行决定）：

```json
{"version":5,"ok":true,"result":{"type":{"kind":"int64"},"data":"HgAAAAAAAAA="},"gas":820}
```

协议仍要求单条请求/响应、明确版本、ok 和 gas；未知字段、非法状态、截断或尾随数据均拒绝。输入和每个输出流最多 1 MiB。宿主在执行前对照目标 ABI 检查参数布局；CallAs 另外检查期望返回布局。Runner 返回的数据也会再次与 ABI 和 payload 规范校验。

执行结果 `Data` 是 binary 原字节，`Type` 描述结果布局；`RawResult` 已移除。宿主使用同一严格 codec 解码，不再 `json.Unmarshal(result.Data, ...)`。事件仍独立使用有界 JSON，通用事件数值使用 json.Number 保留精度。

## 资源、Gas 与失败

单值和每次调用参数合计最多 64 KiB；最多 256 参数；深度 32；值节点 65536；类型节点 4096；每结构体字段 256；类型描述预算 16 KiB；逻辑分配预算 1 MiB。预算共享于同一次参数编码，计费与限制在扫描/分配前执行。实际预算按遍历次数累计，可能先于其他上限耗尽。

编解码错误会锁存，即使合约忽略 error，整条调用树也无法提交。类型不符、非法编码、资源超限、业务错误、panic、OOG、取消和宿主错误都回滚；失败结果清空 Data/Events，保留已获得的 Gas 诊断。

编解码失败还保留独立稳定分类 UNSUPPORTED_TYPE、INVALID_ENCODING、CODEC_LIMIT_EXCEEDED。直接返回或忽略编解码错误均保留该分类；Gas 超限仍优先归为 GAS_LIMIT_EXCEEDED。

其他稳定分类包括 INVALID_REQUEST、INVALID_ARGUMENTS、UNKNOWN_FUNCTION、CONTRACT_ERROR、CONTRACT_PANIC、GAS_LIMIT_EXCEEDED、UNSUPPORTED_VERSION、INVALID_RESULT、INVALID_RESPONSE、PROCESS_FAILURE、CALL_FAILURE、CALL_DEPTH_EXCEEDED、REENTRANCY、STATE_FAILURE、STATE_CONFLICT 等。通过 errors.As 检查 ExecutionError.Code，不以诊断文字分支。

SDK 用法见 [确定性编解码](binary_codec.md)，调用树规则见 [跨合约调用](cross_contract.md)。


## 对象回复

协议 v5 的成功 ObjectResponse 必须包含 uint64 类型的 `extraGas`，零值也要传输。它只表示本次状态附加费。ObjectRequest.gas 仍是已含请求费的累计 Gas。跨合约回复的 gas 仍表示整个子树费用。[费用表](gas_metering.md#object-v2)。

Object 请求进入宿主交互阶段后，运行时锁存首次失败。传输中断、宿主拒绝、回复格式错误及缺失或非法的 `extraGas` 都会使当前调用失败。即使合约忽略返回错误，后续 Object 操作也返回已锁存的错误，入口不能成功提交。发送前的本地参数校验错误仍可由合约处理。
