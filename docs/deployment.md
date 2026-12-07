# 确定性部署 v1（B4）

原生部署使用显式输入与产物清单摘要生成地址，不读取时钟、文件路径或节点本地计数器。部署输入与规则版本随记录持久化，并在加载、执行前检查一致性。

## 调用方式

```go
input := capdeployment.DeploymentInput{
    ChainID: "chain-A",
    Sender: caphost.Address("alice"),
    Nonce: 42,
    Salt: [32]byte{7},
}
address, err := rt.App().Deploy(ctx, capdeployment.DeploymentRequest{
    Artifact: artifact,
    Input: input,
})
```

导入 cap/deployment 与 cap/host。ContractDeployer 只提供 Deploy(context.Context, DeploymentRequest)。链标识和部署者必填，Nonce 允许 0，未指定 Salt 是全零。部署不修改输入 Artifact；代码没有 Address 或 Deployment 字段。需要部署对象时通过 ContractReader.Get 读取 Contract。

地址预测使用 plugins/deployment.DeriveAddress(input, artifact.ManifestSHA256)。没有隐式本地域、便利部署方法或自动修改输入的旧门面。

## 地址编码

规则版本 `DeploymentVersion=1`。ChainID 和 Sender 为不经归一化的 UTF-8 字节串，各 1–256 字节。编码顺序如下：

1. ASCII `vm-deployment-v1`，追加一个 NUL 字节。
2. ChainID：4 字节大端无符号长度，随后是该字符串原始字节。
3. Sender：同样的长度前缀及原始字节。
4. Nonce：8 字节大端无符号整数。
5. Salt：固定 32 字节。
6. ManifestSHA256：解码为 32 字节的原始清单摘要，输入文本必须是 64 字符小写十六进制。

输出为 `contract_` 加上述字节序列的 SHA-256 完整小写十六进制，不截断。链标识、部署者、nonce、salt、产物任意改变都会改变地址。长度前缀避免字段拼接歧义；来源源码相同但清单不同的产物不承诺相同地址。

固定向量：ChainID=`chain-A`，Sender=`alice`，Nonce=42，Salt 为 `00 01 ... 1f`，ManifestSHA256 为 32 次 `ab`，地址应为：

```text
contract_fcef3323949e2c2397b5761bc412e1282e402308fcb0f75b2cb89d38e832aee8
```

## 记录与一致性

`cap/contract.Contract` 嵌入 `*cap/artifact.Artifact`，并单独持有 Address 和 `*cap/deployment.DeploymentRecord`。部署记录保存 version、input、artifact_sha256。deployment/validator 实现 ContractValidator，检查部署规则版本、产物摘要与派生地址。policy/artifact 独立负责代码接受；执行内核必须依赖两种验证能力。

部署绑定保存在 `deployments/<address>.json`；代码保存在 `.artifacts/<manifest_sha256>/{code.json,artifact}`。多个地址可以共享同一份代码。

## 仅创建与冲突

ContractCreator.Create(ctx, address, contract) 是唯一写入部署绑定的能力；ContractStore 组合 Create/Get。没有 Put 或覆盖操作，没有旧布局读取或自动迁移。

- 地址不存在：发布完整绑定。
- 已存在且代码与部署身份相同：验证后幂等成功，不重写。
- 内容不同或已有记录损坏：返回 DEPLOYMENT_CONFLICT，保留已有记录。

代码仓库 Describe/Open 与地址查询分离，PutArtifact 仅导入不可变代码，不允许替换部署绑定。并发创建遵循上述幂等与冲突规则；外部直接修改文件不在可信存储保证之内。

## 集成边界

DeploymentInput 是调用方提供的域数据，VM 不据此认证 Sender，也不维护账户 nonce 使用账本。链宿主应认证发起者，并决定 nonce、salt、重复交易的处理规则。B4 完成的是地址及部署身份一致性；状态快照、提交/回滚与 Object 已实现，见状态事务与对象文档。
