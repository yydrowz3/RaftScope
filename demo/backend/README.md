# 演示后端

独立模块 `kvserver-demo`，使用 Go 1.27.3；不依赖课程模块。
启动命令与健康检查见[工程 README](../README.md)，外部接口见[API 契约](../docs/api.md)。

## 存储与编码

- `internal/storage.Memory` 实现 `core.Storage`，零值可用，或通过 `storage.New()` 创建。
- `Save` 原子替换 Raft 状态和快照，`Load` 返回同一代的完整副本；输入、输出均复制，`Sizes` 同时读取两者长度。
- 存储不管理节点生命周期。节点停止/重启持有同一 Memory；集群重置为每个节点新建 Memory。进程退出后全部丢失。
- `internal/codec` 使用标准库 gob，供持久化和 RPC 共用。`Encode/Decode` 返回错误，`Clone` 建立不共享可变引用的编码边界。
- 放入接口字段（如 `core.LogEntry.Command`）的具体命令类型，必须由所属包在 `init()` 中调用 `codec.RegisterCommand(Command{})`。注册在进程初始化完成，不能放入节点构造或重启路径；命令字段必须导出且可序列化。未注册的接口载荷编码失败。

当前没有 Raft、RSM 或 KV 的业务实现。验证存储和编码：

```bash
go test -race ./internal/storage/... ./internal/codec/...
```
