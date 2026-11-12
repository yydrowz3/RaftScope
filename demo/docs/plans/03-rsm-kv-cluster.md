# 03 RSM、KV 与集群生命周期

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[02](./02-raft.md) 完成。阅读 [每步提交约定](./README.md)。本计划 5 步，每步验收后立即单独提交。

目标：形成可直接在 Go 集成测试中操作的三节点 KV 集群，为 HTTP 层提供真实业务能力。

## 03.1 带版本的 KV 状态机

- 提取 Get、条件 Put 与快照序列化；新键仅允许 version=0，首次成功版本为 1，后续每次匹配更新递增。
- 固定无键、版本冲突、容量不足的结果，不把业务错误当作传输失败重试。
- 在状态机应用时检查 100 键、键 256 字节和值 1 KiB 的限制；更新已有键不额外占用键数量，错误请求不改变任何条目。
- 提供只读副本用于调试展示，不能经此方法提供正式的一致性 Get。

验收：`go test -race ./internal/kv/...`；创建、覆盖、冲突、无键、UTF-8 字节边界、键数上限、快照往返及返回 map 的别名隔离。

提交标题：

```text
✨ feat(kv): add versioned state machine operations
```

## 03.2 可取消的 RSM 提交

- 提取 Submit 与 reader，统一处理日志结果与等待者；通过 context 支持取消、期限和节点停止。
- 请求标识包含节点实例标识与实例内序号，防止重启后的旧命令错误匹配新请求；验证索引、请求 ID 及实例标识后才返回结果。
- 修正现有类型断言失败路径的未加锁 Unlock。明确处理 Raft 内部空操作：推进 lastApplied，不调用 KV，也不唤醒不匹配的请求为成功。
- 同一索引被其他操作替代、任期变化或停止时释放等待者；完成通知使用有界通道，不让 reader 阻塞。
- 未知命令类型作为内部错误报告，不能因忽略命令破坏应用索引连续性。

验收：`go test -race ./internal/rsm/... ./internal/kv/...`；并发提交、快速应用先于等待注册、任期变化、索引覆盖、取消与 Stop 均有测试，等待者最终归零。

提交标题：

```text
✨ feat(rsm): submit cancellable replicated operations
```

## 03.3 集群生命周期与有期限客户端

- 组合 Node、Raft、RSM 和 KV，构建固定三节点 Cluster；各节点独立存储，集群控制串行化。
- 实现停止、启动、网络矩阵更新、整体重置与关闭；Start/Stop 对已经处于目标状态的节点安全返回。
- 节点停止先禁止路由，再取消并等待内部任务；重启保留该节点存储、使用新实例标识。集群重置先取消请求并等待旧任务退出，再更换 clusterId 与全部存储。
- 实现客户端 Leader 缓存、轮询与重试，缓存并发安全；每次尝试最多 1 秒，请求总计最多 5 秒，父 context 更短时遵循父期限。
- 正式 Get/Put 均经 RSM。确定未交付可换节点重试，交付后丢响应的 Put 必须保留结果未知标记；重试后版本冲突返回 WRITE_UNKNOWN，明确第一次版本冲突才返回 VERSION_CONFLICT。
- 结果记录带 clusterId 和请求标识；重置前的迟到响应不能写入新集群的最近操作历史。

验收：`go test -race ./internal/node/... ./internal/client/... ./internal/cluster/...`；覆盖故障切换、无多数派超时、所有节点停止后启动、重置时在途请求，以及写入可能已执行的响应丢失。

提交标题：

```text
✨ feat(cluster): manage nodes and bounded KV requests
```

## 03.4 状态机快照与恢复

- RSM 在已应用位置检查 Raft 状态大小，达到 64 KiB 时保存包含 lastApplied 与 KV 状态的快照；状态与索引来自同一个应用边界。
- 启动时先读取一致的初始快照，再启动会改变存储的工作；恢复 KV 与 RSM 索引后接收后续应用消息。
- 安装快照验证边界，释放被快照覆盖的等待者；旧快照不得回退已应用 KV。
- 提供快照建立/安装的观测信息，保留整体进程重启清空数据的产品语义。

验收：`go test -race ./internal/rsm/... ./internal/cluster/...`；日志被压缩后重启、断开 Follower 直到只能安装快照、快照后的新写入及所有节点重启后读取一致。

提交标题：

```text
✨ feat(rsm): restore snapshots across simulated restarts
```

## 03.5 一致性与任务释放验证

- 复用 Porcupine 的验证思路，在演示模块添加测试依赖与版本 KV 模型；不依赖课程 helper。结果未知的写入作为可能执行的操作建模，不删除不确定操作来伪造通过。
- 检查并发、分区、停止恢复、快照过程中成功操作的线性一致性。
- 连续 50 次节点停止/启动和 20 次集群重置，检测 WaitGroup、活跃任务计数、等待者和网络调用是否回到可解释基线；goroutine 总量仅作辅助诊断。
- 修复本步骤发现的问题并增加对应回归场景；补充架构文档中的数据流与恢复边界。

验收：在 `demo/backend` 执行 `go test -race ./...`；线性一致性检查在明确截止时间内给出有效结果，不能把超时当作通过。

提交标题：

```text
✅ test(cluster): verify linearizability and lifecycle cleanup
```

完成后进入 [04 HTTP、权限与观测](./04-api-auth-observe.md)。
