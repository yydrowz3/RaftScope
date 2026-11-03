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

## 模拟网络

- `transport.New()` 创建固定三个节点的全连通网络。`Register(id, handler)` 返回注册句柄 Endpoint；用 `endpoint.Peer(to)` 获取类型安全的 Raft RPC 发送端。目的节点可在 Peer 创建后注册。
- 仅分发 RequestVote、AppendEntries、InstallSnapshot；发送参数与返回值均经 Gob 复制。网络锁只保护注册、矩阵和计数，不覆盖处理器执行或编码。
- `SetLinks` 接收固定 3×3 布尔矩阵，要求对称且对角线为 true；请求发出和响应返回时均检查当前连通性。断链不改变节点角色。
- `Snapshot` 返回矩阵与 Sent/Succeeded/Failed 计数的值副本。Sent 统计所有 RPC 尝试，编码失败和不可达也计入 Failed；在途调用尚未计入最终结果。不缓存逐次心跳事件。
- 处理器必须响应 context 的取消，返回后到调用结束前不得并发修改响应。节点生命周期取消和网络关闭在步骤 01.3 补齐。

```bash
go test -race ./internal/transport/...
```
