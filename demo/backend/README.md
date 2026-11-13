# 演示后端

独立模块 `kvserver-demo`，使用 Go 1.27.3 和 Gin v1.12.0；不依赖课程模块。
启动命令与健康检查见[工程 README](../README.md)，外部接口见[API 契约](../docs/api.md)。

## 本地配置

在本目录执行 `cp -n .env.example .env`，编辑 `.env` 填写 `ADMIN_PASSWORD`，然后运行 `go run ./cmd/demo`。模板适用于前端 Vite 的 `http://localhost:5173` 开发地址。

启动时通过 `github.com/joho/godotenv` 加载**当前工作目录**中的 `.env`，随后执行配置校验。已存在的进程环境变量（包括空值）优先；没有 `.env` 也能启动，格式错误或无法读取则报错退出。`.env` 已被 Git 忽略，仓库只保留 `.env.example`。Render 继续使用平台环境变量。

## 存储与编码

- `internal/storage.Memory` 实现 `core.Storage`，零值可用，或通过 `storage.New()` 创建。
- `Save` 原子替换 Raft 状态和快照，`Load` 返回同一代的完整副本；输入、输出均复制，`Sizes` 同时读取两者长度。
- 存储不管理节点生命周期。节点停止/重启持有同一 Memory；集群重置为每个节点新建 Memory。进程退出后全部丢失。
- `internal/codec` 使用标准库 gob，供持久化和 RPC 共用。`Encode/Decode` 返回错误，`Clone` 建立不共享可变引用的编码边界。
- 放入接口字段（如 `core.LogEntry.Command`）的具体命令类型，必须由所属包在 `init()` 中调用 `codec.RegisterCommand(Command{})`。注册在进程初始化完成，不能放入节点构造或重启路径；命令字段必须导出且可序列化。未注册的接口载荷编码失败。

存储与编码可独立验证：

```bash
go test -race ./internal/storage/... ./internal/codec/...
```

## 模拟网络

- `transport.New()` 创建固定五个节点的全连通网络。`Register(id, handler)` 返回注册句柄 Endpoint；用 `endpoint.Peer(to)` 获取类型安全的 Raft RPC 发送端。目的节点可在 Peer 创建后注册。
- 仅分发 RequestVote、AppendEntries、InstallSnapshot；发送参数与返回值均经 Gob 复制。网络锁只保护注册、矩阵和计数，不覆盖处理器执行或编码。
- `SetLinks` 接收固定 5×5 布尔矩阵，要求对称且对角线为 true；请求发出和响应返回时均检查当前连通性。断链不改变节点角色。
- `Snapshot` 返回矩阵与 Sent/Succeeded/Failed 计数的值副本。Sent 统计所有 RPC 尝试，编码失败和不可达也计入 Failed；在途调用尚未计入最终结果。不缓存逐次心跳事件。
- 每次注册生成新的 `Endpoint.InstanceID()`。Peer 绑定源实例，目标实例在每次调用开始、编码之前捕获。后续新调用可发现重启的目标；旧调用、旧源 Peer 和旧注销句柄不能作用于新实例。
- `Endpoint.Unregister()` 先摘除路由并取消该实例的入站/出站调用，再等待编码、处理器和清理结束。正常停止流程等待它返回后才重启；重复注销安全。`Network.Close()` 取消全部实例并等待所有已接收的调用，支持重复/并发关闭；关闭后注册、拓扑更新和 RPC 拒绝继续工作。
- 调用上下文保留父期限，并合并源实例、目标实例和网络的取消原因。处理器同步执行，其阻塞点必须监听 context；编码前后也检查取消。取消转发使用可清理的 context 回调，不通过后台 goroutine 包装不可取消处理器。处理器返回后到调用结束前不得并发修改响应。
- `Unregister/Close` 是外部生命周期操作，不能在本网络 RPC 处理器内等待自身退出。内部不做节点角色切换，也不管理节点存储。
- `Snapshot.InFlight` 和 `Snapshot.Closed` 用于生命周期观测；关闭/注销等待完成后，相应在途任务已退出。外部 HTTP/SSE DTO 沿用既有契约。

```bash
go test -race ./internal/transport/...
```

## 传输结果与重试

RPC 失败返回 `*transport.CallError`，`errors.Is` 仍能匹配 context 的取消/超时、断链、实例不可用和网络关闭原因：

| Delivery | 网络能证明的事实 | 调用方处理 |
|---|---|---|
| `NotDelivered` | 目标处理器未调用，例如请求编码失败、发送前断链或取消 | `IsNotDelivered(err)` 为 true，可在请求总期限内换节点重试 |
| `OutcomeUnknown` | 处理器已调用，但成功响应未交付，包括处理中取消、断链或实例停止 | 不能据此声称写入未执行，保留结果不确定语义 |

未分类错误不视为可安全重试；处理器返回错误也不能证明操作没有执行。
传输成功只表示 RPC 响应已交付，不代表 Raft 已提交，更不代表 KV 已应用；这些语义由上层 Raft/RSM/客户端共同提供。

```bash
go test -race ./internal/storage/... ./internal/transport/...
go test -race ./...
go vet ./...
```

## Raft

算法提取自本仓库 `src/raft1/raft.go` 与 `src/raft1/helper.go`（MIT 6.5840 实验），源码保持不变；演示包不导入课程 RPC、持久化器或测试代理。

`raft.New(Config)` 只恢复状态，返回错误表示数据损坏或配置不合法；调用方先恢复 `InitialSnapshot()` 的状态机数据，再向 transport 注册 Raft，最后使用注册得到的 Peer 与 InstanceID 调用 `Run`。初始快照是启动前一次成对读取的固定副本，不会被后续 term 持久化覆盖。

生产心跳 150ms，选举超时随机 400–700ms；测试可传入专用 `rand.Rand`，交给 Raft 独占。每个远端分别由固定的投票与复制工作循环服务，内部 RPC 最长 300ms，Stop 取消并等待所有任务；应用通道属于上层，Raft 不关闭它。

`State()` 只复制本地状态与最近 100 条日志摘要；`Events()` 是容量 128 的非阻塞提示队列，未消费时记录丢弃计数，观测层可重新读取完整状态。没有锁内外部回调。已完成选举、日志复制、有序应用及快照压缩/安装。

```bash
go test -race ./internal/raft/...
```

`Start(ctx, command)` 返回提案索引、任期或明确错误（非 Leader、容量、取消等），只代表已接受并持久化。命令在进入日志与发送 ApplyMsg 时均复制。Follower 的 commitIndex 只推进到本次 RPC 已匹配的前缀；Leader 只用当前任期的多数派匹配推进提交。

新 Leader 追加标记为 Internal 的空操作，帮助重启后的旧日志在没有用户写入时提交；空操作也占日志容量。保留达到 1024 条时拒绝新提案，心跳和复制继续。每个同伴只有一个复制循环，以 128 条为一批追赶，不堆积并行任务。

上层按顺序消费 ApplyMsg，内部空操作只推进索引；状态机处理完消息后调用 `AckApplied(index)`。`State().LastApplied` 与 Applied 事件以该确认为准，不能把通道发送当作业务成功。Stop 会唤醒条件等待，并取消阻塞的通道发送。

`Snapshot(index, data)` 只压缩状态机已确认应用的前缀，重新分配日志保留区并仅保存边界 index/term，释放旧命令引用。状态与快照成对保存；状态机索引由上层放进快照内容，Raft 只把快照视为不透明字节。

Follower 落后到 Leader 已压缩的范围时，固定复制循环改发 InstallSnapshot，然后继续复制后缀。接收方拒绝已交付或过期边界，只在边界 term 匹配时保留后缀。安装先持久化并排队，通过同一个 applier 按序交付；LastApplied 等待状态机确认，不能因存储了快照就提前报告已应用。连续快照可跳过被覆盖的日志，上层仍按通道顺序处理和确认。

Raft 集成测试使用演示模块自己的五节点夹具与模拟网络，不运行课程 daemon。每次节点启动使用可复现的独立 seed，失败报告包含 seed、角色、term、日志范围、commitIndex、lastApplied 和快照边界。观测等待使用实际条件与截止时间，不以固定睡眠判定共识完成。故障组合覆盖分区中的多 Leader 本地认知、节点/全体重启、快照后的 Leader 更替，以及旧任期成功响应迟到；判断依据是提交和应用历史。

```bash
go test -race -timeout=90s ./internal/raft/...
go test -race -timeout=120s ./internal/raft/... -run '^TestFault' -count=5
go test -race -timeout=180s ./...
go vet ./...
```

Raft 已与正式 KV 状态机、请求等待、状态机快照和集群生命周期组合。运行入口已接入会话、HTTP 业务接口与 SSE，核心也可通过 Go 接口和集成测试操作。

## 版本 KV 状态机

`internal/kv.Machine` 提取自课程 `src/kvraft1/server.go`，实现 core.StateMachine。Get/Put 的业务结果使用稳定 Code，不通过 Go error 表示版本冲突或无键；未知命令类型和损坏快照返回内部错误。新键仅 version=0 可创建，成功返回 version=1，匹配更新后递增；uint64 上限返回容量不足，不回绕。

在每个副本的 Apply 中统一检查非空键、256/1024 UTF-8 字节、100 键与版本容量。失败不改变状态，容量满后仍能更新已有键。View 返回独立调试 map；正式 Get 后续通过 RSM/Raft。Snapshot/Restore 校验格式、容量与条目，损坏恢复不会覆盖原状态。

```bash
go test -race ./internal/kv/...
```

## RSM 请求与应用

RSM 从课程 `src/kvraft1/rsm` 提取，使用实例标识和单调序号包装命令；在 Start 前按身份登记等待者，Start 返回后校验索引、任期和身份，无需缓存已完成请求。最多 16 个待决等待者，每个通知通道容量 1，完成/取消/换任期/索引被替换时立即清理。

reader 按序应用并确认索引，内部空操作不调用 KV。未知命令和日志索引缺口使 RSM 明确失败，不跳过索引；类型断言路径全程遵守锁所有权。SubmitError.Accepted 记录是否已被 Raft 接受，供客户端保留写入不确定性。Stop 取消并等待 reader、任期监测和进行中的 Submit；不关闭 Raft 拥有的应用发送路径。状态机快照在 reader 的同一应用边界生成和安装。

```bash
go test -race -timeout=40s ./internal/rsm/... ./internal/kv/...
```

## 节点、客户端与集群

`node.New` 组合独立存储、Raft、KV 和 RSM。Stop 先禁止本实例新请求并注销网络入口，再取消/等待 RSM、Raft 和节点请求；停止保留 Storage，恢复创建新实例和新实例标识。节点状态先复制已应用 KV/索引，再采集共识状态，调试读取不提交日志。

`client.Client` 用并发安全的 Leader 缓存查找节点，单次尝试最多 1s，整体最多 5s，遵循更短父期限。业务结果直接返回；写入可能执行后，后续冲突/失败不能覆盖 WRITE_UNKNOWN。确定未交付的失败才保持确定超时语义。正式 Get 与 Put 均经 RSM。

`cluster.Cluster` 串行执行 StartNode/StopNode/SetLinks/Reset/Close，节点目标状态操作可重复。每代共享集群有独立 context、网络、存储和 client；Reset 先禁止旧代请求、取消并等待请求及节点退出，再发布新 clusterId。请求结果保留原 clusterId 和独立 requestId，旧代迟到结果无法写入新代最近 20 条操作历史。HTTP 入口使用管理员会话与共用 admission.Executor，限制与边界见架构文档。

```bash
go test -race -timeout=180s ./internal/node/... ./internal/client/... ./internal/cluster/...
```

## 状态机快照恢复

节点在启动 Raft 工作循环之前，使用 Raft 一次成对读取的 InitialSnapshot 恢复 RSM 的 lastApplied/term 和 KV。包装快照包含格式、应用索引、边界任期与状态机字节；任一边界不匹配或解码失败均拒绝启动，不退回空 KV。

每次应用（含内部空操作）完成并确认 Raft 后，reader 在同一锁与应用边界检查 64 KiB 阈值并快照。日志达到 1024 条时也压缩已应用前缀，释放提案容量。收到 InstallSnapshot 后校验、恢复、确认应用索引，并释放被覆盖的等待者；过期快照不回退 KV。Raft 与 RSM 均提供建立/安装观测，节点重启保留存储，集群重置与进程重启清空数据。

```bash
go test -race -timeout=90s ./internal/rsm/... ./internal/cluster/...
```

## 一致性与资源回收验证

[架构说明](../docs/architecture.md)记录实际数据流、锁/事件边界、快照与代际恢复语义。测试使用 Porcupine v1.0.3 的非确定版本 KV 模型；结果未知写入保留为可能执行的待决操作，检查超时不视为通过。Raft/RSM 活跃任务、等待者、节点请求与网络调用具有独立计数；五节点稳定任务基线为 60，停止和退役代归零。

```bash
go test -race -timeout=180s ./...
go vet ./...
go mod verify
```

已覆盖并发/分区/重启/快照历史、已应用写入丢响应与超时后继续提交，以及连续 50 次节点停启和 20 次集群重置。课程测试与前端接入不计入核心测试范围；HTTP/SSE 由 internal/httpapi 测试独立验证。

## 管理员会话

运行时通过 `ADMIN_PASSWORD` 设置单密码，不配置时公开观察仍可用，管理接口返回 `ADMIN_UNAVAILABLE`。会话只在进程内保存（最多 256 个），绝对有效期 8 小时；Cookie 默认 Secure、HttpOnly、SameSite=Strict。仅本地 HTTP 开发时显式设置 `ALLOW_INSECURE_HTTP=true`。新增 `SESSION_SAME_SITE=strict|none`，默认 strict；跨站部署使用 none，必须保持 Secure Cookie；若配置了 `PUBLIC_ORIGIN` 则必须为 HTTPS，否则启动失败。登录和注销使用相同 Cookie 属性。

未设置或清空 `PUBLIC_ORIGIN` 时允许任意来源，包括 `Origin: null` 和无 Origin 请求；管理员密码与会话鉴权仍然生效。设置 `PUBLIC_ORIGIN=https://实际前端域名` 后，登录和变更请求必须携带精确匹配的 Origin，不带尾斜线；本地限制为单个前端时可设置 `http://localhost:5173`。现有实际 `.env` 不会被自动修改，需删除或清空旧值才能启用开放模式。不从任意客户端代理头推断协议。只有显式列入 `TRUSTED_PROXY_CIDRS` 的代理可以提供 X-Forwarded-For；从右到左遇到非信任地址即停止解析。登录限流每 IP 每分钟 5 次，最多保留 1024 个地址桶，超限拒绝新地址直至回收。

## HTTP、SSE 与共享操作额度

API 的 CORS 在 `PUBLIC_ORIGIN` 为空时回显任意非空请求 Origin，配置后仅允许指定的前端；返回凭据支持及 Vary: Origin，支持 JSON 与 Last-Event-ID 预检，覆盖错误与 SSE；合法预检无需登录并返回 204，非法预检返回 403。实际变更请求在配置 PUBLIC_ORIGIN 时校验 Origin。HTTP 层通过 `gin.New()` 注册公开路由与管理员路由组，处理器使用 `*gin.Context`，鉴权为路由组中间件。全局中间件管理请求登记、关闭拒绝、取消/期限、8 KiB 请求体限制和 JSON 审计日志；请求标识、集群标识及结果码存入 Gin Context，路由日志使用模板路径。入口仍使用 `http.Server` 管理连接与优雅退出，生产入口设置 Gin release 模式，使用 Zap v1.28.0 而不启用 Gin 默认访问日志。`httpapi.Options.Logger` 接收 `*zap.Logger`，未注入时使用静默的 `zap.NewNop()`。

JSON 编解码继续使用标准库，严格拒绝非法 UTF-8、未知字段及尾随 JSON，保留原有响应格式与错误码。GET 显式注册对应 HEAD；405 返回 Allow，未知路径返回 404，禁用自动尾斜线与大小写修正重定向。客户端 IP 和信任代理链仍由 auth.Manager 解析，Gin 不信任转发代理。静态页面由 NoRoute 转交 StaticHandler，保留资源检查与 SPA 回退。

SSE 通过 Gin Writer 发送既有事件帧，由 `http.ResponseController` 沿 Writer 的 Unwrap 链设置逐帧写入期限并刷新；继续监听请求 context 的断连与退出取消，不改变事件编码。

运行 `go run ./cmd/demo` 后，访客可使用 `/api/state`、`/api/events` 与 `/api/auth/session`。管理员登录后可操作 KV、节点、网络与重置；四个预设演示已实现，启动和取消均需管理员。所有请求体上限 8 KiB。`internal/admission.Executor` 为 HTTP 和演示共用的入口，通过 `httpapi.Options.KV` 注入，或复用构造后 `Server.KV`；每秒 5 次、突发 10 次、最多 16 在途。不得为演示另外创建额度或直接调用 Cluster.Execute 绕过准入。

状态每 200ms 采集；SSE 首帧包含完整 state，历史最多 500 条、连接最多 20 个、每连接队列 8 批次，慢写期限 2 秒，15 秒心跳。reset 会清空旧事件并结束旧订阅，客户端重连获取新代完整状态。正式 Get/Put 走 Raft，展示接口读取不追加日志。

stdout 输出 Zap production 格式的 JSON 审计日志：`ts` 为 Unix 秒数时间戳，`level` 为小写，`msg` 为消息，`caller` 为调用位置；Error 及以上级别附带 `stacktrace`。关闭日志采样以保留每次请求和控制操作，业务字段仍包含 requestId、clusterId、结果与整数毫秒 durationMs，不包含凭据或完整值。正常退出和异常退出前均调用 Sync，stdout 不支持同步时不改变退出码。SIGTERM 先拒绝新操作、取消请求和 SSE，再关闭集群，HTTP 退出期限 10 秒。进程重启清空全部数据与会话。

```bash
go test -race -timeout=180s ./...
go vet ./...
go mod verify
```


## 演示执行器

`Cluster.StartScenario` 原子占用共享控制权并创建新集群。运行器通过同一个 `admission.Executor` 执行正式 KV，使用私有 context 能力访问其捕获的一代集群；手动 KV 与节点/网络控制返回 SCENARIO_BUSY。选举复制、Leader 故障切换、网络分区和快照追赶均已接入。

每步最长 10 秒，等待真实角色、提交和副本应用；不跨步骤等待持有控制锁。取消、失败和完成都恢复网络和被停止节点，之后释放控制权。reset/Close 先取消并等待旧运行器，再销毁或更换集群。步骤提示队列最多 128 条，由 observer 接入现有 500 条时间线；完整运行状态来自集群快照。


分区演示通过同一 Executor 的 Diagnose 对隔离 Leader 作一次最长 1 秒的定向提交；必须观察追加但未提交与 WRITE_UNKNOWN，再通过正常客户端验证多数派继续服务。恢复只要求提交与 KV 收敛，允许未提交冲突日志被覆盖。

快照演示按每批最多 24 次、最多 8 批制造真实日志，值不超过 1 KiB；每次提交都使用共享限流。实际出现越过落后节点位置的自动快照后立即停止追加，恢复节点并检查 RSM 的 SnapshotsInstalled 计数、应用边界和副本，再进行新写入与正式 Get。不是仅依赖事件名称宣称快照成功。


管理员可依次 POST `/api/scenarios`，body 使用固定的演示 id；DELETE `/api/scenarios/current` 等待取消清理完成。GET `/api/state` 与 SSE 展示 runId、真实步骤/进度/失败原因。注销只撤销会话，不取消运行器；进程退出在关闭 Gate/observer 前取消并等待运行器。reset 先清理旧运行，再发布新 clusterId，旧能力 context 不可控制新代或写入其历史。

## 同源静态页面与本地打包

`STATIC_DIR` 为空时保持 API 开发模式。设置为前端构建目录后，启动时校验 `index.html`；Go 同源提供静态文件与客户端路由回退，缺失资源、目录列表及未知 API 不会返回首页。`/healthz` 始终独立于集群与静态页面。

从仓库根目录执行 `VITE_API_BASE_URL= make -C demo build`，覆盖前端 dotenv 中的旧 API base 以使用同源请求，输出无 CGO 的 `demo/build/demo` 与 `demo/build/web`，`make -C demo smoke` 验证页面、权限/KV、20 个真实 SSE、无多数派健康检查、SIGTERM 任务归零及新进程的 clusterId/会话清空。构建使用 Go 1.27.3；本地二进制已验证。也支持通过 `demo/Dockerfile` 与 `demo/docker-compose.yml` 一体部署，以非 root 用户运行相同 Go 服务；构建后执行 `python3 demo/scripts/smoke.py --compose` 验证容器。容器重启同样清空数据与会话。GitHub Actions 的 Backend 任务执行现有 race、vet、模块校验及启动脚本测试，Docker 任务执行容器冒烟；原生构建/启动脚本仍保留，Render Blueprint 已移除，原生平台服务需手动创建；配置步骤见[部署说明](../docs/deployment.md)，验证证据见[验收清单](../docs/acceptance.md)。

生产使用 `bash demo/scripts/render-start.sh`（从仓库根目录）：它保留 PUBLIC_ORIGIN 的缺失、空值或显式配置，不使用 RENDER_EXTERNAL_URL 补值；非空 PUBLIC_ORIGIN 要求 HTTPS，始终强制 Secure Cookie，设置静态目录并 exec Go。脚本已做本地实际启动验证，未执行 Render 上线。普通本地 HTTP 使用 `make -C demo dev` 或显式设置 STATIC_DIR / ALLOW_INSECURE_HTTP 的二进制启动方式。

## 独立 API 部署

`bash demo/scripts/render-build.sh backend` 只使用 Go 和 Make 构建；`bash demo/scripts/render-start.sh api` 清空 STATIC_DIR；PUBLIC_ORIGIN 可省略或留空以允许所有来源，显式设置时要求 HTTPS。后端只提供 `/healthz` 和 `/api/...`，页面与资源均为 404。前端构建时指定 `VITE_API_BASE_URL=https://后端域名`，浏览器直接访问后端。后端仅在配置 `PUBLIC_ORIGIN` 时限制来源；跨站 HTTPS 登录设置 `SESSION_SAME_SITE=none`，仍保留 HttpOnly/Secure。部署步骤与两个真实进程的 E2E 见[分离部署文档](../docs/split-deployment.md)。
