# 统一确定性编解码：复用 lengzhao/binary

状态：用户已批准实施；binary v0.4.0 已发布，VM 直接依赖正式模块，不保留本地库源码副本。

## 结论与范围

复用 github.com/lengzhao/binary 的编码格式和实现，不再设计 VMV 整数、字段编号、schema hash 或第二套 payload 格式。最初审查基线为 v0.3.0（`2dfd0dde6951405266b27f7864e3e02e37acaad9`）；严格入口现已作为 [v0.4.0](https://github.com/lengzhao/binary/releases/tag/v0.4.0) 发布，对应提交 `8bc5ba775ecd87c05945ad73734cf8bd17a97aa3`。原有宽松 API 保持兼容，VM 使用严格入口。

初始阶段为审查、临时原型和设计；后续用户已授权正式实现。设计选择是复用 binary + VM 受限类型/资源/Gas 层；自定义二进制格式维护成本过高，规范化 JSON 仍需额外定义业务值规则，均不采用。

## 已审查的格式

- 定宽整数采用 LittleEndian。v1 接受 int8/16/32/64、uint8/16/32/64、bool；不接受 int/uint/uintptr、float、complex。
- string 和 []byte 为 uint32 小端长度 + 数据；普通 slice 为 uint32 小端元素数 + 元素编码。
- struct 按源码声明字段顺序，不排序、无字段编号。字段重排、增删或改类型是格式变更；字段重命名不改变 payload。VM 要求字段全部导出，禁止嵌入字段。
- [N]byte 与普通数组规则不同：[N]byte 带长度前缀，其他 [N]T 不带前缀。以审查版本源码为准，README 对普通数组前缀的描述与源码不一致。
- nil slice 和空 slice 编码相同，解码得到空 slice；业务不得依赖两者差异。
- v1 拒绝任何 binary 标签（包括忽略和固定长度）、指针、递归类型、map、interface 字段、自定义 BinaryMarshaler/BinaryUnmarshaler。对 T 及 *T、所有嵌套字段和元素类型递归检查方法集，避免自定义方法绕过约束；内部 Decode 用于写入 T 的指针不属于业务类型。
- 字符串为合法 UTF-8 字节，不归一化 Unicode；不同码点序列视为不同值。

该库本身不携带类型、schema 或版本。VM 不伪装成可以从任意字节自动恢复 Go 类型：Decode[T] 由 T 决定布局，Call 由 ABI 决定布局，Object 由业务约定 key/版本决定布局。

## 源码审查与复现

审查 encoder.go、decoder.go、tags.go、types.go；库原有 go test ./... 通过。以下行为用小输入实际复现，不能用“原有测试通过”掩盖：

| 观察 | 复现结果 | 处理 |
| --- | --- | --- |
| decodeString/decodeBytes 使用 Reader.Read，未验证读满 | `05 00 00 00 61` 解码 string 得到 `a\x00\x00\x00\x00`，error=nil；bytes 类似 | 必须拒绝截断，用 ReadFull，并在分配前验证剩余长度 |
| string/bytes 按 uint32 长度 make；slice 按元素数 MakeSlice | 仅 4 字节长度头就能要求很大分配，读取元素前已分配 | 必须有分配前预算、溢出和输入长度检查；未故意执行 OOM |
| bool 委托标准 encoding/binary | 02 解码为 true，error=nil | 只接受 00/01，拒绝非规范编码 |
| [N]byte 容忍长度不符 | 长度 3 的 01 02 03 解到 [2]byte 成功，第三字节丢失 | 前缀必须恰好等于 N |
| binary 定长标签截断 | `binary:"2"` 的 "abcd" 编成 61 62，无错误 | VM v1 禁止标签 |
| 非法标签静默回退 | `binary:"nonsense"` 被当成无标签 | 类型校验拒绝全部 binary 标签 |
| Unmarshal 检查尾随字节 | int64 后多一个字节返回错误 | 保留该约束，不对外使用 UnmarshalPartial |

定位：decoder.go:142（字符串）、186（字节）、228（字节数组）、334（slice 分配）；encoder.go:30（结构体和自定义方法）、130（定长字符串）。源码链接应固定到上述 commit。复现程序与原型差异保存在相邻 binary spike 补丁。

这些问题主要是解码严格性和资源控制，不能推导为“正常编码的结果随机”；限制类型并固定源码后，未发现基础整数/结构体编码依赖环境随机性的路径。也不据此声称所有类型、所有环境已经证明一致。

## 接入方式

1. 宿主 go.mod 直接固定 `github.com/lengzhao/binary v0.4.0`，go.sum 校验正式模块；没有本地 replace、vendor、third_party 或维护用源码补丁。
2. 合约源码仍只导入 contractapi，可信 SDK 使用依赖提供的严格 codec，不开放 reflect 或运行时控制。
3. binary.SourceFiles 返回应用无关的平铺生产文件和模块声明、许可证。VM 仅在独立合约构建的临时目录物化 deps/binary；生成的 go.mod 固定同一版本并在构建目录内定位该依赖，保持 local/Docker/WASI 离线构建能力。
4. 生成的根 go.mod 与依赖文件一同进入 RuntimeDigest，缓存和清单覆盖版本及实际源码。编译器统一消费 SourceFiles，不另行覆盖模块声明。
5. SDK 模板、源码包和精确符号白名单共同更新。Object 类型可用于内部帮助函数签名；工厂构造约束与公开 ABI 的 opaque 类型限制保留。

## API

```go
func Encode[T any](value T) ([]byte, error)
func Decode[T any](data []byte) (T, error)
func SetAs[T any](object Object, key string, value T) error
func GetAs[T any](object Object, key string) (T, bool, error)
func CallAs[T any](address, function string, args ...any) (T, error)
```

这些是独立泛型函数，不是 Object 的泛型方法。公开合约函数仍不能带类型参数。类型约束由前端校验与可信 SDK 防御检查共同执行，Go 的 any 约束本身不提供安全保证。

GetAs：缺失返回零值、false、nil；已存在但格式错误返回零值、true、error。SetAs 先校验并编码，再调用原始 Set。raw Object.Get/Set 保留原始字节能力，类型辅助函数的 payload 就是 binary 字节，不额外加 VMV 头。

对象布局升级使用新 key/业务版本和显式迁移；GetAs 不能检测两个等长但语义不同的结构体。Call 则由目标 ABI 严格检查参数与返回类型。若今后要求 Object 自动类型身份检查，应作为单独需求评审，不能假称本方案已提供。

## 统一 Call 和 ABI

现有 Call 返回 JSON，不能直接交给 binary.Unmarshal。正式实现需同时调整：

- ABI v2 记录允许类型的递归布局，包含有序字段和数组长度。用受控 go/types 获取具体类型，复用类型限制规则，避免 AST 与运行时反射理解不一致。
- v1 只支持一个业务返回值，可附末尾 error；多个业务返回值用显式 struct。无业务返回值用 ABI 指示的 unit（空 payload），与空结构体通过 ABI 区分。
- 每个 Call 参数单独由 binary 编码；可信协议字段使用 `Args [][]byte`，结果 `Result []byte`。JSON 外壳可保留并用 base64 携带字节；业务值不再经过 JSON number/struct 编码。
- CallAs 由动态具体类型编码 args，并按 T 解码返回；拒绝 nil interface。接收方按 ABI 校验参数数目和具体布局。宿主请求也使用相同编码，避免 []any 在 runner 间发生 JSON 数字转换。
- runtime、生成入口、hostprotocol、runner、execution 全部同步；移除结果 json.Valid 检查和 RawResult interface{} 的业务依赖。共识摘要使用解码后的 binary 字节，不使用 JSON 文本。
- 升级 ABI、协议、policy、runtime、Gas 和 compiler identity，旧 artifact 明确拒绝，缓存不得复用旧语义；不做格式自动探测或静默迁移。

## 资源、Gas 和错误

单值最多 64 KiB；单次 Call 所有参数合计最多 64 KiB，参数数目最多 256；深度最多 32，访问值节点最多 65536。每个值（含根、容器、字段和元素）计一个节点；单次 Call 各参数共享节点预算。string/bytes 长度受剩余输入限制，slice 在分配前按元素数、剩余输入下界、逻辑分配预算检查，所有乘加检查溢出。零大小元素仍消耗节点预算。

每次操作逻辑分配上限 1 MiB，按统一规范大小估算：定宽数按宽度、string/slice 头统一 24 字节、数组/struct 按字段和元素递归累计；另计输入复制、输出和临时缓冲。使用目标 sizeof 会造成 Gas/预算随平台变化，因此不采用。runner 仍设置实际内存上限兜底。

Gas vNext 建议：基础 20，每类型节点 5，每值节点 5，每读写字节 1；在分配/复制前收取可预测费用，循环逐节点计费。缓存不能降低共识 Gas，不允许依赖未插桩 SDK 的实际耗时。具体 hook 需在 binary 严格入口实现，性能测量可在发布前调整常数。

编解码错误锁存到当前调用帧；即使业务忽略 error，入口最终失败并回滚调用树。CallAs 解码失败必须回滚已经发生的子调用写入；Object 缺失不是错误。稳定错误码区分 UnsupportedType、InvalidEncoding、LimitExceeded；诊断文字不参与共识。

## 验收边界

正式验收覆盖：严格错误输入、分配/Gas 上限、调用树回滚、ABI struct 参数/返回、真实 CallAs、对象持久恢复、native/WASI 黄金向量。当前原型仅证明固定库源码与泛型 SDK 可以进入真实流水线，不能替代完整方案验收。


## ABI 元数据与预算补充

每个 protocol.Value 同时携带 Type 与 binary Data，CallAs 另带 ExpectedReturnType。宿主执行子调用前与目标 ABI 做结构化相等比较，区分 int64/uint64、结构体字段名和顺序；相同布局与字段名的不同 Go 命名类型有意视为结构兼容。原始 Call 返回字节，类型化读取推荐 CallAs。

类型分析单独限制深度 32、访问类型节点 4096、每 struct 字段 256、类型描述 16 KiB。反射、方法集检查和描述比较均有界；字段名和 UTF-8 扫描先检查预算并扣费。类型元数据和临时空间计入逻辑分配预算，缓存不降低共识 Gas。

## 实现与验证记录

严格入口在 binary 上游以增量 API 发布；旧 encoder/decoder/tags/types 的格式未变。VM 不维护第二套 decoder。编解码失败具有 UNSUPPORTED_TYPE、INVALID_ENCODING、CODEC_LIMIT_EXCEEDED 分类，错误锁存并回滚调用树，恢复批次将其记录为单项失败。

ABI v2、协议 v4、Gas profile v2 已接入。ExecuteResult/CallResult 包含 Type 和 binary Data，RawResult 移除。恢复批次 fingerprint v2 冻结 typed binary 参数。旧合约需重编译部署。

真实测试位于 assembly/codec_test.go：native/WASI 的 CallAs[int64]/CallAs[Profile]、GetAs/SetAs、整数极值/Unicode、类型不符、损坏编码、OOG/忽略错误回滚、Gas 一致与子调用单次累计，以及 Bbolt 重启和恢复批次重放。发布依赖后的检查另由源码包版本一致性测试覆盖。

初始源码快照方案及实验补丁已被正式版本依赖替代，不随 VM 保留。切换 v0.4.0 后，全仓普通测试、race、vet 和差异检查均通过；关闭 GOPROXY 的 native/WASI 类型化编解码端到端测试也通过。真实 Docker 镜像未配置，本轮实际执行目标为 native 与 WASI。
