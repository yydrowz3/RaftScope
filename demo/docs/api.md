# HTTP 与 SSE 契约

本文是 [00.3](./plans/00-foundation.md) 固定的接口基线。Go DTO 位于
[`internal/api/types.go`](../backend/internal/api/types.go)，前端类型位于
[`src/types/api.ts`](../frontend/src/types/api.ts)。内部算法接口位于
[`internal/core/interfaces.go`](../backend/internal/core/interfaces.go)。

已实现健康检查、管理员会话、状态与 SSE、KV、节点启停、网络及重置接口。四个演示流程与启动/取消路由均已接入，所有流程基于真实集群状态推进。

## 编码与通用规则

- HTTP 请求与响应使用 JSON，字段 camelCase；SSE 使用 `text/event-stream`。
- 除明确允许 `null` 的字段外，字段必填。空数组/对象输出 `[]`、`{}`，不输出 `null`。
- 节点 ID 为数字 `0 | 1 | 2 | 3 | 4`；索引、任期、计数与毫秒耗时为非负整数。时间为 RFC 3339 UTC 字符串。
- 所有 `version` 都是规范十进制字符串，匹配 `0|[1-9][0-9]*`，范围 `0` 到 `18446744073709551615`；Go 内部为 `uint64`，JSON 字段使用 `,string`。前端不转为 JavaScript number。DTO 解码不能代替必填、格式与范围校验。
- 请求总期限 5 秒，单次节点尝试最多 1 秒；客户端取消贯穿内部调用。
- 请求体最多 8 KiB；键非空、最多 256 UTF-8 字节；值可为空、最多 1 KiB；KV 最多 100 键。
- 成功响应均为 `200`，包含控制操作和注销。成功 Get/Put 表示已多数派提交并应用；控制调用成功不表示重新选举或追赶已经完成。

## 前端请求地址与凭据

HTTP 和 SSE 共用一个构建时的 API base，后端接口路径和权限不随部署方式改变：

| `VITE_API_BASE_URL` | HTTP 示例 | SSE 示例 |
|---|---|---|
| 未设置、空字符串或纯空白 | `/api/auth/session` | `/api/events` |
| `https://api.example.com` | `https://api.example.com/api/auth/session` | `https://api.example.com/api/events` |

同源示例（由 Go 或已配置的反向代理提供 API）：

```ts
fetch("/api/auth/session", { credentials: "include" });
const events = new EventSource("/api/events", { withCredentials: true });
```

分离部署示例（前端构建时指定 `VITE_API_BASE_URL=https://api.example.com`）：

```ts
fetch("https://api.example.com/api/auth/session", { credentials: "include" });
const events = new EventSource("https://api.example.com/api/events", {
  withCredentials: true,
});
```

两种模式都携带后端会话 Cookie。跨 origin 时还需满足下文 CORS 与 Cookie 策略；跨 origin 不等于跨站，同一主域名下的 HTTPS 子域名可以是同站点。`/healthz` 是后端 origin 下的独立路径，不在 `/api` 下。

非空配置必须为 http(s) origin，不能包含 `/api`、其他路径、用户凭据、查询或片段；前后空白及末尾斜线会移除，非法非空值在 Vite 开发启动和构建时直接报错，不回退同源。Vite 的进程环境变量优先于 dotenv 配置；修改变量后重启开发服务或重新构建、发布静态产物，修改后端运行时变量不能改变已有前端产物的请求地址。

一体部署可显式清空构建变量以覆盖旧 dotenv 值。普通 `make dev` 在变量缺失时注入本地后端 origin，保持双端口开发；直接启动 Vite 时没有 API 代理，空配置只会请求 Vite 所在 origin。具体命令见[部署指南](./deployment.md)。

## 路由、请求和响应

`—` 表示不需要请求体。类型名对应 Go/TypeScript DTO；路径参数 `id` 是节点 ID。

| 权限 | 方法与路径 | 请求 | 200 响应 |
|---|---|---|---|
| 公开 | `GET /healthz` | — | `HealthResponse`：`{"status":"ok"}` |
| 公开 | `GET /api/state` | — | `ClusterState` |
| 公开 | `GET /api/events` | — | SSE 流，见下文 |
| 公开 | `GET /api/auth/session` | — | `SessionResponse` |
| 公开 | `POST /api/auth/login` | `LoginRequest`：`{password:string}` | `SessionResponse`；设置会话 Cookie |
| 管理员 | `POST /api/auth/logout` | — | `SessionResponse`；清除会话 Cookie |
| 管理员 | `GET /api/kv?key=...` | URL 编码的必填 key，恰好一个 | `KVResponse` |
| 管理员 | `PUT /api/kv` | `PutRequest`：`{key:string,value:string,version:Version}` | `KVResponse` |
| 管理员 | `POST /api/nodes/{id}/stop` | — | `ClusterState` |
| 管理员 | `POST /api/nodes/{id}/start` | — | `ClusterState` |
| 管理员 | `PUT /api/network` | `NetworkRequest`：`{links:NetworkMatrix}` | `ClusterState` |
| 管理员 | `POST /api/cluster/reset` | — | 新的 `ClusterState` |
| 管理员 | `POST /api/scenarios` | `ScenarioRequest`：`{id:ScenarioId}` | `ScenarioState` |
| 管理员 | `DELETE /api/scenarios/current` | — | 清理完成后的 `ScenarioState` |

`/healthz` 只检查 HTTP 服务存活，不读取集群、不依赖 Leader、多数派或管理员配置。
`/api/state`、SSE、事件与副本调试读取不得提交 Raft 日志。正式 Get 和 Put 都需要管理员身份且经 RSM/Raft 执行。

`SessionResponse` 为 `{authenticated:boolean,adminConfigured:boolean,expiresAt:Timestamp|null}`。
匿名或失效会话返回 authenticated=false、expiresAt=null。未配置 `ADMIN_PASSWORD` 时会话查询仍成功并返回 adminConfigured=false；登录及管理接口返回 `ADMIN_UNAVAILABLE`。不设置默认密码。
Cookie 使用 HttpOnly，默认 SameSite=Strict，生产启用 Secure，绝对有效期 8 小时；`SESSION_SAME_SITE=none` 支持跨站 HTTPS 部署，要求 Secure Cookie，非空 PUBLIC_ORIGIN 必须为 HTTPS。仅配置 PUBLIC_ORIGIN 时，登录和变更接口检查前端 Origin；未设置或为空时允许所有来源，包含 null 和无 Origin 请求，密码与会话鉴权保持不变。密码和 Cookie 不进入日志或前端持久化存储。

未设置或清空后端 `PUBLIC_ORIGIN` 时，API CORS 回显任意非空请求 Origin；配置后仅允许该 origin。返回 Access-Control-Allow-Origin、Access-Control-Allow-Credentials: true 和 Vary: Origin，错误与 SSE 响应同样生效。预检无需会话，允许 GET/HEAD/POST/PUT/DELETE 与 Content-Type、Last-Event-ID，合法返回 204，来源、方法或请求头不合法返回 403。无 Origin 的普通请求不添加 CORS 允许头；开放模式中不做来源限制，仍执行会话鉴权。缺失 Origin 的预检返回 403。

`KVValue` 为 `{value:string,version:Version}`。
`KVResponse` 为 `{clusterId:string,requestId:string,key:string,value:string,version:Version,durationMs:number}`。
Get 返回读到的值/版本；Put 返回应用后的值/新版本。新建使用 `"0"`，首次成功返回 `"1"`，以后仅匹配当前版本的更新成功并递增。无键不伪造空值成功；版本达到 uint64 上限后继续更新返回 `CAPACITY_EXCEEDED`，不得回绕。

```json
{"key":"hello","value":"你好","version":"0"}
```

节点 start/stop 对已处于目标状态的节点安全返回。节点重启保留内存 Storage、生成新 instanceId；集群重置生成新 clusterId 并清空数据、旧事件与最近操作。平台重启另外清空会话。停止节点不隐式改写网络矩阵。

`NetworkMatrix` 是严格 5×5 布尔数组，行列按节点 0/1/2/3/4 排列，对称、对角线为 true。
links[i][j]=false 同时阻断双向请求与响应；非法尺寸、类型或非对称矩阵返回 `INVALID_ARGUMENT`。

## 集群状态

`ClusterState` 有以下六个必填字段：

| 字段 | 类型与含义 |
|---|---|
| `clusterId` | string，进程启动或集群重置后更换 |
| `metrics` | `KVMetrics`：`{windowSeconds:5,completedQps:number,successQps:number}`，近 5 秒完成 QPS 与成功 QPS |
| `nodes` | `NodeState[]`，按 ID 排序且固定包含 0/1/2/3/4 五节点 |
| `network` | `NetworkState`：`{links:NetworkMatrix,sent:number,succeeded:number,failed:number}`，当前集群累计 RPC 计数；在途调用可使 sent 大于 succeeded+failed |
| `recentOperations` | `RecentOperation[]`，按完成顺序从旧到新，最多 20 条；重置清空，旧集群迟到结果丢弃 |
| `scenario` | `ScenarioState`，无演示时 status 为 idle |

`metrics` 按逻辑 KV 请求的完成时间统计 `(当前时间−5秒, 当前时间]`，两个 QPS 均固定以 5 秒作分母，启动不足 5 秒时也不缩短分母。Get、Put、手工操作和演示场景（含定点诊断）都计入；内部重试与副本执行不重复计数。只有返回 `OK` 才计入成功量，`NO_KEY`、`VERSION_CONFLICT`、`TIMEOUT`、`WRITE_UNKNOWN` 等结果只计入完成量。鉴权、参数校验、限流、场景占用等入口拒绝不计入。

统计独立于最近 20 条操作记录，空闲 5 秒后归零；节点重启保留窗口，集群重置清零并丢弃旧集群迟到结果。`GET /api/state` 与 SSE `state` / `reset` 使用同一统计来源，每 200ms 随状态推送刷新。控制台断线时保留最后数值并标记数据已过期，恢复后使用服务端状态。

`NodeState` 字段：

| 字段 | 类型与含义 |
|---|---|
| `id`, `instanceId` | NodeId、string；每次节点启动生成新的实例标识 |
| `running`, `role`, `term` | boolean、`follower|candidate|leader`、number；本地认知，停止后角色可能过期，允许多个 Leader |
| `firstLogIndex`, `lastLogIndex` | number，保留日志的全局范围；first=snapshotIndex+1，空日志 last=snapshotIndex，此时 first>last |
| `commitIndex`, `lastApplied` | number，已提交、状态机实际已应用的全局索引 |
| `snapshotIndex`, `snapshotTerm` | number，最后包含的快照边界；初始均为 0 |
| `stateBytes`, `snapshotBytes` | number，持久化 Raft 状态和快照字节数 |
| `logs` | `LogSummary[]`：`{index:number,term:number,internal:boolean,summary:string}`；索引递增，至多最近 100 条；internal 标识 Leader 空操作 |
| `kv` | `Record<string,KVValue>`，本地 KV 副本，可能滞后，不能替代正式一致性 Get |

初始日志范围为 1..0；日志是否提交/应用由 index 与 commitIndex/lastApplied 比较。展示截断不代表日志被快照压缩，压缩以 snapshotIndex 为准。
采集必须复制切片和 map；JSON 编码与 SSE 写入不持有 Raft 锁。

`RecentOperation` 为：

```text
{clusterId:string, requestId:string, time:Timestamp, operation:"get"|"put",
 key:string, durationMs:number, result:KVValue|null, error:ApiError|null}
```

成功时仅 result 非 null，错误时仅 error 非 null。它是已完成业务请求的摘要；错误保留 WRITE_UNKNOWN 语义，不把可能执行的写入展示为确定未执行。

## 演示状态

`ScenarioId` 固定为 `election-replication`、`leader-failover`、`network-partition`、`snapshot-catchup`。

`ScenarioState` 为：

```text
{runId:string|null, id:ScenarioId|null, name:string,
 status:"idle"|"running"|"cancelling"|"completed"|"failed"|"cancelled",
 step:string, stepIndex:number, totalSteps:number, progress:number, reason:string|null,
 stepMessage?:LocalizedMessage, reasonMessage?:LocalizedMessage}
```

runId 是一次运行标识，独立于 clusterId；name/step 是兼容旧客户端的展示名称/当前步骤。

`LocalizedMessage = {key:string, params?:Record<string,string|number>}` 是可选的语言无关描述。`stepMessage` 描述当前步骤，`reasonMessage` 描述失败或取消原因。后台发送同一份描述给所有访客，前端按本地语言翻译；演示名称由 `ScenarioId` 翻译。原有 name/step/reason 字段继续保留。

消息 key 使用 `backend.step.*`、`backend.reason.*`、`backend.event.*`。参数只携带原始标识或数字，不携带拼接后的自然语言。`scenarioId`、`status`、`eventType` 会映射为当前语言标签；步骤超时的 `stepKey` 与批次等参数保留失败步骤信息。uint64 版本及写入次数以字符串传递，避免精度损失。词典缺少所选语言的 key 时回退英文；描述缺失或 key 不认识时显示原文本。用户 KV 内容和日志中的业务内容不翻译。
stepIndex 无步骤时为 0，运行时从 1 开始；progress 范围 0..1。reason 为失败、取消原因，无原因时为 null。
初始 idle 时 runId/id/reason 为 null，name/step 为 `""`，stepIndex/totalSteps/progress 为 0。

演示启动时创建新集群；运行及清理期间其他手动 KV、节点、网络及重复启动操作返回 `SCENARIO_BUSY`。
允许取消和 reset；reset 先取消并等待清理。取消/失败清理恢复网络和被停止节点，保留已提交数据；注销不终止演示。

## 业务错误与状态码

错误体固定为 `ApiError = {code:ErrorCode,message:string}`，message 保留原有中文可读说明以兼容旧客户端，不作为程序判断依据；前端按 code 显示本地化提示，不额外嵌套在 error 字段。

| HTTP 状态 | code | 含义 |
|---|---|---|
| 400 | `INVALID_ARGUMENT` | 缺失字段、非法节点/版本/矩阵、JSON 或字节长度不合法 |
| 401 | `UNAUTHORIZED` | 未登录、错误密码、失效会话或同源检查失败 |
| 503 | `ADMIN_UNAVAILABLE` | 未配置管理员密码 |
| 404 | `NO_KEY` | 正式 Get 无对应键 |
| 409 | `VERSION_CONFLICT` | 条件 Put 版本不匹配，且没有先前可能执行的尝试 |
| 409 | `WRONG_LEADER` | 节点拒绝提案；通常由服务内客户端换节点处理 |
| 409 | `SCENARIO_BUSY` | 演示正在占用控制权 |
| 429 | `CAPACITY_EXCEEDED` | 键数/版本、保留日志或在途操作容量达到上限 |
| 429 | `RATE_LIMITED` | KV/登录速率或 SSE 连接数限制 |
| 504 | `TIMEOUT` | 读取超时，或写入可确认未执行的请求超时 |
| 504 | `WRITE_UNKNOWN` | Put 已可能交付/执行但无法确认结果；提示重新读取核对 |

业务校验错误不修改 KV；WRITE_UNKNOWN 不保证未写入。Put 可能已执行后再重试遇到版本冲突，也必须保留 WRITE_UNKNOWN，而不是报告确定冲突。
KV 限流每秒 5 次、突发 10 次，最多 16 个在途操作；演示内部操作共用限制。自动快照阈值 64 KiB，保留日志达到 1024 条时停止接受新提案，已有复制/压缩继续。

## SSE

命名事件仅三种，单条 data 是一行 JSON；每帧以空行结束：

| event 名称 | data 类型 | 行为 |
|---|---|---|
| `state` | `ClusterState` | 连接后首先发完整状态，之后每 200ms 更新；替换快照 |
| `event` | `ClusterEvent`（Go `Event`） | 追加真实时间线事件 |
| `reset` | `ClusterState` | 带新 clusterId 的完整替换状态；清空旧视图、时间线与选择状态 |

事件的 `message` 用于本地化摘要，`summary` 保留兼容回退文本；历史重放包含同一消息描述，切换语言无需重连。

`ClusterEvent` 为 `{clusterId:string,sequence:number,time:Timestamp,nodeId:NodeId|null,type:EventType,summary:string,message?:LocalizedMessage}`。
sequence 在集群内从 1 单调递增，nodeId=null 表示集群事件，0 是有效节点。
type 固定为：`role-changed`、`log-appended`、`committed`、`applied`、`snapshot-created`、`snapshot-installed`、`node-started`、`node-stopped`、`network-changed`、`cluster-reset`、`operation-finished`、`scenario-step`、`scenario-finished`。
摘要不含密码、Cookie 或完整 KV 值；心跳不逐条进入时间线。

```text
event: event
id: cluster-example:1
data: {"clusterId":"cluster-example","sequence":1,"time":"2026-11-04T00:00:00Z","nodeId":0,"type":"node-started","summary":"节点 0 已启动"}

```

- 服务端保留最近 500 条事件。新连接/重连先发 state，再按序发送当前集群保留事件，随后持续更新；不承诺 Last-Event-ID 断点续传。前端按 clusterId+sequence 去重并裁剪到 500 条。
- 每 15 秒发送 `: heartbeat` 注释及空行，flush 后保持连接；注释不改变状态、不消耗事件序号。
- 最多 20 条 SSE 连接；超额在响应头开始前返回 `429 + RATE_LIMITED`。慢客户端队列（8 个批次）满时断开，不阻塞共识，浏览器重连重新获取完整状态。重置时丢弃尚未发送的旧批次，发送 reset 后结束旧订阅，自动重连可获取新集群历史。每次流写入最多 2 秒。
- state/reset 没有事件序号。收到任一新 clusterId 都清空旧数据；断开时保留最后快照并标记过期。
- HTTP 与 SSE 按所选模式共用同源或指定后端 origin 和 Cookie，跨源请求显式携带凭据；SSE 集群状态只进入 Zustand，会话及 HTTP 操作状态由 Query 管理。

SSE 的 state/reset 帧附带 `retry: 1000` 重连间隔提示；浏览器仍可因离线等原因退避。集群重置会发送完整 reset 帧并关闭旧订阅，自动重连后取得最新完整状态。

## 静态页面与运行时配置

设置 `STATIC_DIR` 后，Go 同源提供前端页面；`/about` 等客户端路由可直接访问，缺失静态资源和未知 `/api` 路径返回 404，不返回首页。`/healthz` 始终走独立后端路由。未设置 STATIC_DIR 时仍提供 API；独立静态站点通常通过 VITE_API_BASE_URL 直连，若使用同源模式则需要部署方自行配置 API 反向代理。

PORT、管理员密码、生产 PUBLIC_ORIGIN / Secure Cookie 与反向代理配置见[部署文档](./deployment.md#配置与运行时变量)。本地 HTTP 与生产 HTTPS 启动方式不同，不在前端保存密码或 Cookie 内容。

前后端分离时，浏览器通过前端构建变量 `VITE_API_BASE_URL` 直连独立后端；`PUBLIC_ORIGIN` 可留空以允许所有来源，或设置为实际前端 HTTPS origin 以限制来源，api 启动模式禁用静态目录。CORS 支持携带凭据的请求，跨站 HTTPS 会话使用 `SESSION_SAME_SITE=none`。既有 API 路径、DTO 与权限不变。详见[分离部署](./split-deployment.md)。
