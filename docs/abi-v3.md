# 源码入口 ABI v3

使用 gosource.ExtractCallableABI 处理原始单文件源码，按声明顺序输出入口，沿用现有事件顺序和参数类型约束。

```go
package contract

// Count 返回计数。
//vm:view
func Count() (int64, error) { return 1, nil }

func Reset() error { return nil }
```

仅导出的包级函数紧邻的 Go 文档组可含一行独立的 `//vm:view`。允许尾部水平空白。空行隔开、尾注、私有函数、方法、重复或未知 vm: 指令均报错。普通注释和字符串中的示例不生效。description 取去除指令的 Go 文档纯文本，展示时须转义。源码位置只用于诊断。

v3 明示 view，缺省入口生成 false。调用前用 ValidateCallable 校验版本及声明。v3 输入和业务输出空列表为 []。尾部 error（含别名）在 Go 签名中保留供生成入口，JSON 用 returns_error=true 表示。Reset 无业务输出。错误出现在其他位置会被拒绝。

只读声明由 [静态副作用检查](view-effects.md) 和执行内核分别验证。规范字节见 [共享向量](v05.md)。
