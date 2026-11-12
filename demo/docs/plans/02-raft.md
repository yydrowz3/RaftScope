# 02 Raft 核心提取

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[01](./01-storage-transport.md) 完成。阅读 [每步提交约定](./README.md)。本计划 4 步，每步验收后立即单独提交。

目标：从课程实现提取独立 Raft，保留选举、日志复制和快照能力，补齐可停止的生命周期及观测边界。

## 02.1 选举、持久化与可停止循环

- 提取课程 Raft 状态、RequestVote 与选举逻辑，替换通信、存储、ApplyMsg 依赖，保留来源说明；不复制课程测试代理。
- 沿用心跳 150 毫秒、选举超时随机 400–700 毫秒；测试可注入随机源但生产保持随机选举。
- 对 term、votedFor 等持久化状态变化成对保存状态和当前快照；恢复时解码失败返回启动错误，不静默重置已有状态。
- 从一开始就给 ticker、RPC 和条件变量等待添加停止条件；Stop 可重复调用且等待退出，任何循环不能继续向已关闭通道发送。
- 提供锁内复制的只读节点状态，角色使用 follower/candidate/leader；事件接口非阻塞，不在锁内调用外部回调。

验收：`go test -race ./internal/raft/...`；初次选举、候选人竞争、停止 Leader 后多数派重选、少数派不能赢得选举、term/vote 恢复及重复 Stop。

提交标题：

```text
✨ feat(raft): extract elections and stoppable peer lifecycle
```

## 02.2 日志复制、提交与应用

- 提取 Start、AppendEntries、冲突回退、nextIndex/matchIndex 和提交推进；保持只有多数派复制且满足当前任期规则时才推进提交。
- 应用按索引递增，不在 Raft 锁内阻塞发送。停止或取消能释放发送者；每个节点每个同伴最多一个复制任务，避免心跳堆积 goroutine。
- 新 Leader 写入一个内部空操作，使恢复后的旧日志可以在没有用户写入时推进提交；ApplyMsg 明确标识内部空操作，后续 RSM 只推进应用索引，不修改 KV 或生成用户成功结果。
- 日志保留达到 1024 条时拒绝新提案；内部空操作也计入容量，不绕过边界。已有复制、提交、压缩继续执行，容量恢复后允许提案。
- 观测数据分别报告追加、提交、应用；收到 Start 接受结果不能标记请求成功。

验收：正常复制、并发 Start、少数派不提交、旧 Leader 未提交日志在恢复后被覆盖、提交索引单调、Stop 解除 apply 阻塞，以及容量限制不阻断追赶。执行 `go test -race ./internal/raft/...`。

提交标题：

```text
✨ feat(raft): replicate logs and apply committed entries
```

## 02.3 快照压缩与安装

- 提取 Snapshot 和 InstallSnapshot，使用全局索引与快照边界，不把日志数组偏移当作真实索引。
- 原子保存 Raft 状态和快照；压缩后保留边界 term，释放不再使用的日志引用。
- Leader 在无法用已有日志追赶时发送快照；Follower 拒绝过期快照，按正确顺序向上层应用快照及后续日志。
- 读取恢复状态和快照时保持一致，不能启动后台持久化后再读取被覆盖的初始快照。

验收：压缩边界、过期快照、落后节点安装、安装后日志继续复制，以及重启后索引恢复；执行 `go test -race ./internal/raft/...`。

提交标题：

```text
✨ feat(raft): compact logs and install snapshots
```

## 02.4 故障与并发回归

- 建立仅依赖演示包的三节点测试夹具，覆盖选举、分区、恢复、复制和快照组合，不使用课程 daemon。
- 分区状态允许多个节点自认为 Leader；用提交结果而不是界面角色判断安全性。
- 验证停止/重启边界及慢响应，必要修复与回归测试同一步提交。
- 所有随机测试记录 seed，失败信息含 term、日志边界和索引，方便复现。

验收：`go test -race ./internal/raft/...`，对新增故障组合测试追加 `-count=5`；没有未解决失败后再提交，不无理由重复整套检查。

提交标题：

```text
✅ test(raft): cover partitions restarts and snapshot recovery
```

完成后进入 [03 RSM、KV 与集群](./03-rsm-kv-cluster.md)。
