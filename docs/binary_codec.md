# 确定性编解码与泛型 SDK

合约只导入 contractapi；VM 直接依赖 binary v0.4.0，编译器从依赖的 SourceFiles 导出严格 codec 源码，不允许合约导入 reflect 或控制 runtime。

```go
package contract
import "github.com/lengzhao/vm/contractapi"

type Profile struct {
    Balance int64
    Name string
    Scores []int64
}
func Put(p Profile) error {
    return contractapi.SetAs(contractapi.DefaultObject(), "profile:v1", p)
}
func Read() (Profile, error) {
    p, _, err := contractapi.GetAs[Profile](contractapi.DefaultObject(), "profile:v1")
    return p, err
}
func Relay(address string) (Profile, error) {
    return contractapi.CallAs[Profile](address, "Read")
}
```

也可使用 Encode[T]/Decode[T] 自行处理字节。GetAs 缺失时返回零值、false、nil；值已存在但编码损坏时返回零值、true、error。Object.Get/Set 仍是底层原始字节操作，类型辅助函数不增加额外文件头。对象布局升级需显式使用新 key/版本或迁移，GetAs 不能识别两个同长度、不同语义的结构体。

CallAs 的参数和期望返回类型都会与目标 ABI 比较，int64 和 uint64 互不兼容。普通 Call 返回 binary 原字节，适合调用无业务返回值的方法，或由调用者显式 Decode；需要类型检查时使用 CallAs。Go 不允许普通方法声明独立类型参数，因此 GetAs/SetAs 是独立函数。

宿主同样使用固定宽度具体类型和严格解码：

```go
import binary "github.com/lengzhao/binary"
// result, err := app.Execute(ctx, ExecutionRequest{..., Args: []any{int64(10)}})
var balance int64
err := binary.NewCodec(nil).Unmarshal(result.Data, &balance)
```

binary.NewCodec 拥有单次操作预算；传入计费回调后，在类型、值节点、字节扫描或分配前计费。VM SDK 使用 consumeGas 回调并锁存错误；宿主离线 codec 仅返回错误。实现中的逻辑分配计数独立于平台 sizeof，不承诺估算实际 RSS；runner 的内存限制仍需保留。

正常 payload 复用 binary v0.4.0；严格入口先做有界预校验，再调用原有 Marshal/Unmarshal，不执行自定义方法，不重复实现 payload decoder。VM 仓库不包含 third_party、vendor 或库源码补丁。源码见 [上游版本](https://github.com/lengzhao/binary/releases/tag/v0.4.0)。

宿主 go.mod 固定正式版本，go.sum 校验下载内容。合约构建目录从该依赖的 SourceFiles 临时物化 deps/binary，生成的 go.mod 使用相同版本并在构建目录内定位依赖，以支持 Docker/WASI 的离线构建。源码与生成模块声明共同进入 runtime digest；临时目录由编译器清理。VM 的主模块没有本地 replace。

Gas profile v2 为固定标量入口计入编解码费用；动态签名或引用 Encode/Decode/GetAs/SetAs/Call/CallAs 的源码需要 dry-run 估算。静态估算仍是启发式值，不是其他输入、分支和状态下的严格上界。

宿主可以按 UNSUPPORTED_TYPE、INVALID_ENCODING、CODEC_LIMIT_EXCEEDED 区分编解码失败；这些错误不能在合约内恢复后继续提交。
