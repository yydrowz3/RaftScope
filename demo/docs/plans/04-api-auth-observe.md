# 04 HTTP、权限与观测

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[03](./03-rsm-kv-cluster.md) 完成。阅读 [每步提交约定](./README.md)。本计划 4 步，每步验收后立即单独提交。

目标：将内存集群暴露为同源、受权限保护、可实时观察的 Web 后端。接口沿用 00.3 的契约，演示执行路由在子计划 06 接入。

## 04.1 管理员会话与权限

- 实现单密码登录、会话查询和注销。仅运行时读取 ADMIN_PASSWORD，不设默认密码，不记录密码或 Cookie。
- 密码校验使用固定长度摘要与常量时间比较；会话令牌来自加密随机数，服务端保存有界的内存会话表，过期/注销可回收。
- Cookie 为 HttpOnly、SameSite=Strict，绝对有效期 8 小时；生产启用 Secure，允许明确的本地 HTTP 开发配置，不直接信任任意客户端代理头。
- 登录限速为单 IP 每分钟 5 次，计数器有过期和总量边界；反向代理来源仅按明确配置解析。
- 变更接口检查同源 Origin；管理员 KV、节点、网络、重置与演示控制必须在服务端鉴权。无密码时会话查询仍可用于只读页面，登录和管理接口返回 ADMIN_UNAVAILABLE。

验收：`go test -race ./internal/auth/... ./internal/httpapi/...`；正确/错误密码、未登录、8 小时过期、注销、进程新会话表、同源/跨源、限速与无密码模式均覆盖。

提交标题：

```text
✨ feat(auth): add admin sessions and protected API access
```

## 04.2 状态采集与 SSE

- 实现 `/api/state` 与 `/api/events`；状态采用副本，不持有算法锁进行 JSON 序列化或网络写入。
- 建立连接时先发送完整 state，之后每 200 毫秒推送更新，每 15 秒发注释心跳；响应正确设置 SSE 类型并及时 flush。
- 事件使用有界广播和最近 500 条历史，节点日志只展示最近 100 条；慢客户端不会阻塞 Raft，队列满断开后可重新获取完整状态。
- 最多 20 条活跃 SSE 连接，超限返回 429；客户端断开、重置和进程关闭时释放订阅。
- 报告真实角色和提交索引，不通过周期性一致性 Get 探测集群，不把 observer 变成额外日志写入来源。
- 初始 scenario 为 idle，完整运行态由子计划 06 扩展；状态包括最近管理员 KV 请求的结果，供访客观看。

验收：`go test -race ./internal/observe/... ./internal/httpapi/...`；检查初始状态、flush、断线释放、慢客户端、20 连接上限、重置 ID 变化，并证明读取状态和订阅不增加 Raft 日志。

提交标题：

```text
✨ feat(observe): stream bounded cluster state and events
```

## 04.3 KV 与集群控制 API

- 按契约实现 Get/Put、节点 start/stop、网络矩阵与集群 reset；拒绝非法节点、非对称矩阵和不可解析的版本字符串。
- HTTP 请求取消贯穿客户端和 RSM；超时使用 TIMEOUT，可能已写入使用 WRITE_UNKNOWN，不统一改成“失败”。
- 正式 Get 也需要管理员权限；匿名只允许读取展示状态，不能借其他路由触发 Raft 提案。
- 重置切换 clusterId 并发出 reset 事件；最近操作结果只接受当前集群请求。
- 健康检查独立于集群，不在失去多数派时返回失败。
- 补充 Vite `/api` 开发代理与同源 Cookie 联调说明；此步骤只修改必要的代理配置，不提前实现前端业务。

验收：`go test -race ./internal/httpapi/... ./internal/cluster/...`；httptest 验证全部已实现路由、错误码、权限和请求取消；本地实际启动服务验证 `/healthz` 与 `/api/state`。前端 `pnpm build` 验证代理配置未破坏工程。

提交标题：

```text
✨ feat(api): expose KV and cluster control endpoints
```

## 04.4 限制、日志与优雅退出

- 对请求体设置 8 KiB 上限；KV 共用每秒 5 次/突发 10 次的限流器与最多 16 个在途请求的额度，提供可供预设演示复用的 admission 入口。
- 将 KV、日志、事件、连接、会话和限流器计数全部纳入资源检查，避免名义有上限、辅助缓存却无界。
- 日志以结构化 stdout 输出 requestId、clusterId、结果码、耗时和节点控制结果，不输出完整 KV 值或凭据。
- SIGTERM 先禁止新操作，取消请求、SSE 与后台任务，整体 10 秒内退出；不让永不结束的流拖住 HTTP Shutdown。
- 创建 `architecture.md`，记录权限、数据流、锁/事件边界以及内存恢复的限制。

验收：`go test -race ./...`；速率与并发额度使用可控时钟/屏障验证，避免依赖脆弱的睡眠；20 个 SSE 连接下操作可完成，关闭后订阅及请求归零；实际启动进程验证 SIGTERM 退出。

提交标题：

```text
✨ feat(server): bound resources and shut down gracefully
```

完成后进入 [05 前端控制台](./05-frontend.md)。
