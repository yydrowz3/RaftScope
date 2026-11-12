# 06 预设演示流程

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[05](./05-frontend.md) 完成。阅读 [每步提交约定](./README.md)。本计划 3 步，每步验收后立即单独提交。

目标：提供四个可重复、可取消、基于真实集群条件推进的演示；HTTP 或网页操作不能绕过权限和资源限制。

## 06.1 演示执行器、选举与故障切换

- 在 Cluster 内实现运行器，状态为 idle/running/cancelling/completed/failed/cancelled，运行 ID 与 clusterId 分开；状态含步骤、进度和失败原因。
- 接入 `POST /api/scenarios` 与取消接口；演示 ID 固定为 `election-replication`、`leader-failover`、`network-partition`、`snapshot-catchup`。
- 启动演示原子占用控制权并创建新集群；演示中用户 KV/节点/网络操作返回 SCENARIO_BUSY，reset 先取消运行器并等待清理后再重置。
- 每步等待真实提交/应用条件，最长 10 秒；轮询必须可取消，运行器不持有集群控制锁跨越等待。内部 KV 复用客户端与 admission。
- 完成选举复制演示和 Leader 故障切换演示；步骤进度由观察到的真实结果推进。

验收：`go test -race ./internal/cluster/... ./internal/httpapi/...`；验证正常完成、权限、重复启动冲突、请求不绕过限流、步骤超时及运行器状态事件。

提交标题：

```text
✨ feat(scenarios): run election and failover demonstrations
```

## 06.2 分区与快照追赶

- 网络分区演示隔离 Leader，使用明确目标的诊断提交验证其在无多数派时不能返回成功；多数派写入通过正常客户端完成。
- 阶段中记录旧 Leader 可能仍自认为 Leader；恢复网络后等待已提交索引与最终 KV 收敛，不能要求被覆盖的未提交日志仍然保留。
- 快照演示先停止一个 Follower，通过反复更新同一键制造日志达到 64 KiB 快照阈值，再恢复节点，要求实际观察到快照安装及后续应用。
- 写入使用最多 1 KiB 的值，按每批不超过 24 次拆为多个步骤，共用每秒 5 次限流；单批可在 10 秒内完成。设置最多 8 批，提前达到快照条件即停止追加，避免把整个写入阶段塞进一个必然超时的步骤。
- 恢复后最后一次读取和三副本比对必须验证真实状态，结果写入展示事件。

验收：两种演示各重复 3 次，覆盖取消/恢复条件；快照演示必须证明 InstallSnapshot 发生，而不只展示一个名为“快照成功”的事件。执行相关后端 race 测试。

提交标题：

```text
✨ feat(scenarios): demonstrate partitions and snapshot catch-up
```

## 06.3 演示 UI 与取消恢复

- 前端增加四个演示入口、运行状态、分步进度、取消与失败提示，访客只能观看；运行期间禁用其他修改操作，但保留取消与带确认的 reset。
- 取消、超时、内部失败统一执行清理：恢复网络、启动被演示停止的节点、保留已提交数据，清理完成后释放控制权。
- 每次运行绑定其 clusterId；reset 后旧运行器不能再控制新集群或写入新时间线。
- 管理员退出登录不自动终止演示；后端继续运行，其他访客仍能观看。进程退出则取消并停止，不承诺保留数据。
- 在 About 和 README 中添加实际操作顺序及单进程模拟网络说明。

验收：前端浏览器测试覆盖权限和状态；后端验证在每种故障阶段取消、超时与 reset 后都能恢复手动操作；手动连接后端运行四个演示。所有相关检查通过后提交。

提交标题：

```text
✨ feat(frontend): control scenarios and recover cancelled runs
```

完成后进入 [07 测试与部署](./07-validation-deployment.md)。
