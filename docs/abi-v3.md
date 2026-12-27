# 源码入口 ABI v3

VM v0.1.0 的 v2 已包含 Schema。使用 abi.ExtractCallableABI 处理原始单文件源码，按声明顺序输出入口，沿用现有事件顺序和参数类型约束。

```go
package contract

// Count 返回计数。
//vm:view
func Count() (int64, error) { return 1, nil }

func Reset() error { return nil }
```

仅导出的包级函数紧邻的 Go 文档组可含一行独立的 `//vm:view`。允许尾部水平空白。空行隔开、尾注、私有函数、方法、重复或未知 vm: 指令均报错。普通注释和字符串中的示例不生效。description 取去除指令的 Go 文档纯文本，展示时须转义。Position 和 ViewPosition 取函数名和指令的物理位置（行、字节列从 1 开始），仅供源码诊断，不进入 JSON。

v3 明示 view，缺省入口生成 false。历史 v2 保留原 JSON 和 nil（未知），调用前用 ValidateCallable 校验版本及声明。禁止用 nil 推断读写权限。v3 输入和业务输出空列表为 []。尾部 error（含别名）在 Go 签名中保留供生成入口，JSON 用 returns_error=true 表示，解码时还原匿名 error。Reset 无业务输出。错误出现在其他位置会被拒绝。

这是声明提取，不提供只读执行保证。副作用分析、运行时强制、跨仓链接保留和规范摘要分别由后续任务验证。三仓向量冻结前 v3 字段为候选格式。
