# View 静态检查（ABI v3）

ExtractCallableABI 在生成可调用 ABI 时检查 //vm:view，ExtractABI 仅提取元数据。
仅有 Write 的源码沿用原路径。含 View 时对整个文件做 Go 类型检查。
以包路径、声明接收者和函数名识别 SDK，泛型取原声明。
TestEffectSurface 对照内置 SDK 模板检查签名和表覆盖。

- 允许上下文、打开句柄、读取、ID、Exists、Owner 和编解码。
- 拒绝创建、写入、删除、转移、销毁、日志和通用跨合约调用。
  当前 SDK 无独立余额、只读跨合约及跨片发送入口。新增操作默认拒绝。
- 允许类型转换、常规 Go 内置操作及表中明确列出的标准库标量操作。
  拒绝 print、println、未知外部操作、函数值、接口分派和函数迭代器。
  保守扫描闭包、所有分支及 defer，不放宽语言策略。

从副作用沿反向调用边传播，直到所有可达递归分量内标记稳定。
每个节点最多入队一次，无副作用的环保持只读。按源码顺序报告首个
受影响入口和一条调用路径，位置是物理行列。包初始化也作为入口。
例如 Read@4:13 -> a@5:10 -> b@5:24 -> Object.Set (write)。

静态分析不替代宿主帧权限和回滚检查。运行测试及静态检查可用
go test ./cap/abi ./gosource ./plugins/frontend/... ./plugins/compiler/...
及相同范围的 go vet。
