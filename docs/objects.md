# 多 Object 与所有权（E3）

E3 是可选能力，向 execution/default 的 objects 依赖注入 `objects/transactional` 与 `objects/owner`，示例见 [objects.yaml](../presets/objects.yaml)。默认 Engine 支持 `OpenObject("")`，非空 ID 需要启用 E3；新能力的存储/授权由独立插件提供，不扩展 cap/app.App、Runner 或状态后端接口。示例使用受审查原生进程，不构成 OS 沙箱；可替换 Runner/Compiler。

## 合约 API

```go
func Create(id string) error {
    o, err := contractapi.CreateObject(id)
    if err != nil { return err }
    return o.Set("balance", []byte("10"))
}
func Read(id string) (string, error) {
    v, _, err := contractapi.OpenObject(id).Get("balance")
    return string(v), err
}
func Transfer(id, to string) error {
    return contractapi.OpenObject(id).Transfer(to)
}
```

- `CreateObject(id)`：ID 在当前合约内唯一；owner 为宿主解析的 Sender。创建不接受自选 owner。
- `OpenObject(id)` 仅构造句柄。显式调用 `OpenObject("")` 才会取得默认对象。
- `Object` 的零值无效。`CreateObject` 遇到参数错误或宿主拒绝时返回零值和错误。无效句柄调用 Get、Set、Delete、Exists、Owner、Transfer、Destroy 均在本地报错，不发宿主请求，也不扣除对象操作的 Gas。请先检查创建错误。
- `OpenObject("")` 无需创建，`Owner()` 固定返回当前帧的实际合约地址。默认对象支持字段读写和删除，沿用字段级 KV 存储。`CreateObject("")`、默认对象的 `Transfer` 和 `Destroy` 均返回错误。
- `ID() string` 直接返回句柄 ID，默认对象和无效句柄都返回空字符串，不能据此判断句柄是否有效。它不访问宿主，也不验证对象是否存在。
- `Exists() (bool, error)` 在当前事务中检查对象。默认对象始终存在，普通对象未创建或已销毁时返回 `false, nil`。墓碑仍禁止复用 ID。查询失败返回错误，不应按缺失处理。与 `Get(key)` 返回的字段存在标志相互独立。
- `Get/Set/Delete`：读、写、删除字段；`Owner()` 查询 owner；`Transfer(to)` 转移；`Destroy()` 销毁整个对象。
- 同一合约范围可以读取对象及 owner；普通对象的 owner 等于 Sender 或当前合约地址时，内置策略允许写字段、删字段、转移和销毁。将普通对象转给当前合约后，任何调用者都可能通过合约入口触发这些操作，合约应自行限制入口权限。缺失对象与授权拒绝是 `OBJECT_FAILURE`，失败整次调用、回滚调用树状态和事件，不能靠忽略宿主错误继续提交。
- 所属合约由 Engine 当前帧的实际地址绑定，调用方和 Host 均不能覆盖。`ContractAddress()` 与 `OpenObject("").Owner()` 一致。转移改变 owner，不改变归属。
- 子调用 Sender 是调用合约地址，不继承根账户身份；因此账户调用 A，再由 A 调用 B，不自动获得账户在 B 的所有权。B 可显式把对象转给 A，再允许 A 通过 B 的函数修改。

**根 Sender 必须由集成方认证。** 传入 CallContext/Host 的身份是可信声明，本库不验证签名、账户 nonce 或交易认证。合约决定哪些函数可读取数据；同合约可读不等于给外部调用者提供机密性。自定义授权、状态、Runner 插件及直接数据库访问均在信任边界内。

## 存储与事务

普通对象使用 `StateKey.Contract` 隔离实际执行地址。Key 前缀为 `"\xffvm/objects/v2/" || u8(len(id)) || id`，按原始字节拼接，长度可消除分隔符和 NUL 歧义。默认字段只能使用合法 UTF-8 键，无法触达此空间。后缀定义如下。

| 后缀 | 值 | 访问场景 |
|---|---|---|
| M | 生命状态和 owner，最多 259 B | 每次访问先读取，Transfer 只写 M |
| Q | 128 位占用位图、字段名和值的字节总数 | 新增、删除、变长覆盖、销毁 |
| H + 字段名 | 槽号和长度，共 5 B | Get 与字段更新无需读取其他值 |
| S + 槽号 | 字段名 | 最小空槽优先，支持无扫描接口的销毁 |
| V + 字段名 | 原始值 | Get 命中、Set、Delete 和销毁 |

Exists 和 Owner 只读 M。Get 命中再读 H、V 并核对长度。缺失与空值由 found 区分。销毁按槽号升序检查目录、清除字段和 Q、写永久墓碑，ID 不能复用。只校验当前操作触达的记录。Exists 为真不代表所有字段均完好。

所有键在同一事务内提交。MVCC 和 bbolt 上不同字段的等长覆盖只写各自的 V，可独立提交。变长写入共享 Q，避免突破总量限制。转移或销毁先提交时，依赖旧 M 的写入会冲突，重试必须重新鉴权。memory 仍使用全局版本。失败、OOG、取消和 DryRun 不提交。

与 state/memory、state/mvcc、state/bbolt 组合；持久化仅支持 [schema v2](persistent_state.md)。与 batch/ordered、batch/recoverable 组合时，对象业务失败成为失败项并继续；存储错误、取消和未知基础设施故障仍停止批次。状态、owner、墓碑和恢复回执复用同一落盘事务，不提供整批原子性。

## 资源与协议

| 项目 | 限制 |
|---|---|
| 普通对象 ID | 1–128 字节 UTF-8（包括合法 NUL） |
| owner | 1–256 字节 UTF-8，地址认证由宿主负责 |
| 字段名 / 值 | 1 KiB / 64 KiB，字段名允许空字符串 |
| 每对象字段数 | 128 |
| 普通对象逻辑容量 | 1 MiB，所有字段名与值的原始字节之和，不含 owner、索引或编码开销 |
| 每帧对象请求 / 累计回复 | 沿用 1024 次 / 1 MiB |

Gas 按[对象计费表](gas_metering.md#object-v2)结算，另有入口和源码插桩费用。宿主验证最低费用，不能通过伪造协议低报。对象消息扩展可选 `id/owner` 字段；空 ID 请求支持 get、set、delete、exists 和 owner。内嵌 runtime 摘要随源码改变，升级后须重新编译部署产物；旧宿主不支持新对象消息。

启用/改变对象授权或实现时更新恢复配置的 `executionID`，不要用旧规则 ID 重放新语义。原始数据库不提供降级写入保护：旧宿主虽不能通过默认对象改对象记录，但可绕过 owner 规则或忽略对象扩展；不要让旧程序或绕过服务的插件写入含 E3 数据的库。

## 扩展接口

`ObjectService.Bind(ReadWriter,ObjectScope) ObjectSession` 只负责把现有事务绑定到帧；`ObjectSession.Apply/Err/Close` 处理请求、锁存错误并撤销帧能力，不获取或完成事务。`ObjectAuthorizer.Authorize(ctx,scope,owner,op)` 独立表达授权；内建 owner 策略拒绝写操作时返回 `ExecutionError{Code:CodeObjectFailure}`。自定义策略必须保留基础设施错误和取消分类，不能把存储故障当成业务拒绝。

execution/default 的 `objects` 依赖接收 ObjectService。需要批量时，调度器消费事务执行能力，与 App 通过多根配置共享内核。服务构造不获取资源；会话共享本次调用的事务，禁止在内部独立 Begin/Commit。


自定义对象服务通过 `ObjectCommand.Charge(n)` 在读取大值、写入或清理前同步申请附加费，返回错误立即停止。不能保存或异步调用回调。直接存储测试和离线工具可不提供回调。Runner 必须执行协议 v5 的预算检查和累计结算。详见[存储布局和计费设计](plans/object-storage-v2.md)。

### 字段完整性

普通对象的 Get 未找到 H 时仍返回字段不存在，不扫描目录。Set 新增前会确认同名 V 不存在，防止字段头丢失后重复分配槽位。若 H 和 V 同时丢失，仅靠点查无法发现残留的 S。请使用 [离线检查命令](persistent_state.md#离线检查-object-v2) 核对全部记录。
