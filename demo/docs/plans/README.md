# 子计划索引与执行约定

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

依据 [总计划](../implementation-plan.md) 拆分，提交格式参考 [commit-conventions.md](../../../docs/commit-conventions.md)。提交规范用于规定 message 格式；每步提交的授权来自用户本次要求。

子计划最初仅作为文档创建。用户指定某份子计划后，按该计划的步骤顺序执行，**每完成并验收一个步骤，就创建一次本地 Git 提交，再进入下一步**。不自动 push。

当前共 8 份子计划、31 个步骤。交付范围截止于本地测试与打包验收、Render 原生 Go 配置与部署文档；不执行最终 Render 上线或线上验证，也不以线上结果作为完成条件。

范围修订（2026-11-04）：用户取消 Docker 实现和容器验收，移除相应构建配置、命令及冒烟分支；保留原生 Go 部署配置和交付文档要求。CI 工作流已按后续用户指示取消。以下历史验证记录保留当时实际结果，旧的 Docker 阻塞不再生效。前次请求为计划修订与现状验收；本轮用户授权提交 07.2、取消 CI 并完成最终交付。

## 执行顺序

| 顺序 | 子计划 | 完成后的结果 |
|---|---|---|
| 00 | [工程基线与接口约定](./00-foundation.md) | 当前工作纳入 Git，工具链可验证，独立后端与接口契约就绪 |
| 01 | [内存存储与模拟网络](./01-storage-transport.md) | 可取消、可分区、可隔离旧实例的底层设施 |
| 02 | [Raft 核心提取](./02-raft.md) | 独立选举、复制、快照与可停止的 Raft |
| 03 | [RSM、KV 与集群生命周期](./03-rsm-kv-cluster.md) | 可读写、可故障恢复、可校验一致性的三节点集群 |
| 04 | [HTTP、权限与观测](./04-api-auth-observe.md) | 可供前端连接的完整受控 API 与 SSE |
| 05 | [可视化控制台](./05-frontend.md) | 管理员操作、访客观看的完整控制台 |
| 06 | [预设演示流程](./06-scenarios.md) | 四个基于真实状态推进的可重复演示 |
| 07 | [端到端测试与 Render 交付](./07-validation-deployment.md) | 本地测试与打包验收、Render 原生 Go 配置与部署说明 |

串行依赖为 `00 → 01 → 02 → 03 → 04 → 05 → 06 → 07`。不要提前执行后续子计划；只有用户明确指定的子计划属于本次执行范围。某个步骤的实现、验证与进度更新属于同一次提交，不把测试留到后面的单独补救提交。

## 每步工作流

1. 阅读该步骤和前置完成记录，检查 `git status --short`、当前分支及暂存区，不清理用户已有改动。
2. 实现本步骤范围，添加能验证对应行为的必要测试，同步相关文档。
3. 执行步骤规定的检查。依赖未实现、测试失败或工具不可用时，保留工作并报告原因；不得标记完成或创建声称验收通过的提交。
4. 在本索引勾选步骤，记录实际验证命令与结果。仅精确暂存本步骤文件及进度更新，审查 `git diff --cached --stat`、`git diff --cached` 和 `git diff --cached --check`。
5. 使用该步骤给定的英文标题提交；正文为英文，注明 `Plan-Step` 与真实验证结果。确认提交成功，报告短 SHA、已完成步骤及下一步。

提交正文示例：

```text
Plan-Step: 01.1

Why:
- preserve node state across simulated restarts

What:
- add atomic in-memory state and snapshot storage

Validation:
- go test -race ./internal/storage/... (passed)
```

标题遵循 `<emoji> <type>(<scope>): <description>`，英文祈使句、小写起始、无句号、不超过 72 个字符。禁止把不相关修改一并提交，禁止用 `git add .` 或 `git add -A` 掩盖提交范围；已有其他暂存修改时保留并隔离处理。没有实际文件变更时不要创建空提交，先检查该步骤是否已经由现有提交完成。

`src/` 课程代码保持不变。步骤 00.1 已将 `demo/` 与 `docs/commit-conventions.md` 纳入 Git。后续执行时重新检查实际状态，已经完成的基线不重复提交。

## 固定约束与跨计划接口

- 免费 Render 单服务、单进程、三个节点；共享集群，管理员操作、访客只读。平台重启清空数据，会话失效。
- 使用当前 Node.js `20.19.2`、pnpm `12.16.1` 和已安装的 Playwright / Chromium。仅实际出现 Node 兼容性错误时提示更新，不自动升级或重复安装。
- 前端继续使用现有 Router / Query / Form / Zustand / Tailwind / shadcn / Base UI。SSE 状态只存 Zustand；会话与 HTTP 操作状态使用 Query；密码不持久化。
- 后端模块为 `kvserver-demo`，与课程 `6.5840` 模块独立；禁止用 `replace` 或课程测试框架把演示模块重新耦合回 `src/`。
- 00.3 固定 HTTP/SSE DTO 和业务错误，后端与前端沿用该契约；后续确需变更时，同步契约、调用方、测试及文档。
- 节点 ID 为 `0/1/2`；每次进程启动/集群重置生成新的 `clusterId`，每次节点启动生成新的实例标识。节点角色是本地认知，不把多个 Leader 强行合并为一个。
- HTTP/SSE JSON 使用 camelCase；版本号用十进制字符串传输，Go 内部用 `uint64`，避免前端数字精度损失。索引与节点 ID 用数字。
- `GET /api/state`、事件与副本调试读取不能提交 Raft 日志；正式 Get/Put 必须经多数派提交并应用。
- 请求总期限 5 秒、单次尝试最多 1 秒。写入结果未知与确定失败分别报告，不把超时解释成未执行。
- 时间线 500 条、每节点日志展示 100 条、SSE 最多 20 个连接；KV 最多 100 键，键 256 字节、值 1 KiB；请求体 8 KiB；快照阈值 64 KiB；保留日志达到 1024 条停止接受新提案。
- KV 每秒 5 次、突发 10 次，全局最多 16 个进行中的 KV 操作；演示内部操作同样受限。容量检查在状态机内执行，副本结果必须一致。
- 测试等待实际条件并设置截止时间；不靠固定睡眠或前端动画断言共识完成。Render 上线与线上验证明确不在本轮范围，不将其列为阻塞交付的待验收项。

## 进度

勾选与对应步骤的实现放在同一次提交中；实际验证结果记录在下方。

### 00 工程基线

- [x] 00.1 保存现有工程和计划基线
- [x] 00.2 统一前端测试入口和工具版本记录
- [x] 00.3 建立独立后端与接口契约

### 01 存储与网络

- [x] 01.1 内存状态与快照存储
- [x] 01.2 可分区的内存 RPC
- [x] 01.3 取消与节点实例隔离

### 02 Raft

- [x] 02.1 选举、持久化与可停止循环
- [x] 02.2 日志复制、提交与应用
- [x] 02.3 快照压缩与安装
- [x] 02.4 故障与并发回归

### 03 RSM、KV 与集群

- [x] 03.1 带版本的 KV 状态机
- [x] 03.2 可取消的 RSM 提交
- [x] 03.3 集群生命周期与有期限客户端
- [x] 03.4 状态机快照与恢复
- [x] 03.5 一致性与任务释放验证

### 04 API、权限与观测

- [x] 04.1 管理员会话与权限
- [x] 04.2 状态采集与 SSE
- [x] 04.3 KV 与集群控制 API
- [x] 04.4 限制、日志与优雅退出

### 05 前端

- [x] 05.1 控制台布局与管理员会话
- [x] 05.2 SSE 状态与重连
- [x] 05.3 集群视图与控制
- [x] 05.4 KV 表单与请求结果
- [x] 05.5 日志与时间线

### 06 演示流程

- [x] 06.1 演示执行器、选举与故障切换
- [x] 06.2 分区与快照追赶
- [x] 06.3 演示 UI 与取消恢复

### 07 测试与部署

- [x] 07.1 完整前后端测试
- [x] 07.2 本地打包与命令
- [x] 07.3 Render Blueprint（CI 工作流已取消）
- [x] 07.4 交付文档与本地验收

## 验证记录

每完成一步，在本节追加一行；提交 SHA 由 Git 历史中的 `Plan-Step` 定位，避免在提交内引用自身尚未生成的 SHA。

| 步骤 | 实际验证命令或操作 | 结果与限制 |
|---|---|---|
| 00.1 | 审查未跟踪文件、相对链接、`git status --short`、暂存清单、`git diff --cached --check` 与 `src/` 隔离 | 通过；保留既有后端 go.mod（尚无代码），模块名在 00.3 修正；构建留至 00.2 |
| 00.2 | `pnpm install --frozen-lockfile`、`pnpm build`、`pnpm test:browser --run --browser.headless`、`pnpm test --run --browser.headless`；修改的 TS/TSX 用 Oxlint，TS/TSX/JSON 用 Oxfmt 检查 | 通过；两个入口均实际执行 2 个测试，含导航及 Query 根布局；Node 20.19.2 / pnpm 12.16.1；Vite 提示未来 native config loader 不支持既有 `__dirname`，当前构建测试通过 |
| 00.3 | 后端 `go test ./...`、`go vet ./...`；前端 `pnpm build` 与 DTO 文件 Oxlint/Oxfmt 检查；Go/TS 契约字段、类型、枚举核对；真实进程 PORT/healthz/SIGTERM 冒烟；文档相对链接与 `git diff --cached --check` | 通过；覆盖健康检查、PORT 边界、uint64 版本精度及节点 0/null；16 个 DTO、6 组枚举、3 种 SSE payload 一致；Go 1.27.3；业务集群尚未实现，无需运行 |
| 01.1 | `go test -race ./internal/storage/... ./internal/codec/...`；暂存审查与 `git diff --cached --check` | 通过；覆盖原子成对读取、输入/输出切片隔离、并发读写、存储复用/新建、命令注册及 Gob 编码错误；无课程代码改动 |
| 01.2 | `go test -race ./internal/transport/...`；暂存审查与 `git diff --cached --check` | 通过；覆盖三类 RPC、嵌套命令/快照复制、返回值隔离、双向断连/恢复、在途响应断链、非法注册/矩阵/编码及并发拓扑切换和计数 |
| 01.3 | `go test -race ./internal/storage/... ./internal/transport/...`、`go test -race ./...`、`go vet ./...`；相对链接、课程代码隔离和 `git diff --cached --check` | 通过；覆盖三类 RPC 前/中取消、父期限、源/目标注销并等待清理、编码中重启、迟到响应、旧句柄、并发关闭与注册/调用竞争、自调用及交付结果分类；在途任务归零，无固定睡眠断言 |
| 02.1 | `go test -race -timeout=60s ./internal/raft/...`；暂存审查与 `git diff --cached --check` | 通过；选举、竞争、少数派、Leader 停止重选、term/vote/快照成对恢复、损坏拒绝启动、并发 Stop、队列有界；测试记录 seed，失败输出 term/日志/索引 |
| 02.2 | `go test -race -timeout=90s ./internal/raft/...`；暂存审查与 `git diff --cached --check` | 通过；并发提案、命令/应用副本隔离、多数派提交、少数派冲突覆盖、当前任期空操作、commit 单调监控、容量拒绝/追赶/释放后恢复、单复制任务及阻塞应用 Stop |
| 02.3 | `go test -race -timeout=90s ./internal/raft/...`；暂存审查与 `git diff --cached --check` | 通过；压缩边界及释放容量、快照字节隔离、实际 InstallSnapshot 与后续复制、过期拒绝、阻塞命令/连续快照应用顺序、匹配/冲突后缀处理、重启及固定初始快照恢复 |
| 02.4 | `go test -race -timeout=90s ./internal/raft/...`；`go test -race -timeout=120s ./internal/raft/... -run '^TestFault' -count=5`；`go test -race -timeout=90s ./...`、`go vet ./...`；相对链接、课程代码隔离与暂存检查 | 全部通过；3 组新增组合各重复 5 次：分区/重启/快照及全体恢复、快照后 Leader 更替、成功旧任期响应迟到；夹具 seed 分实例记录，无课程 daemon 依赖 |
| 03.1 | `go test -race ./internal/kv/...`；暂存审查与 `git diff --cached --check` | 通过；创建/更新/版本冲突/无键、UTF-8 字节边界、键数与版本上限、快照校验/往返、View 隔离及并发条件更新；无课程代码改动 |
| 03.2 | `go test -race -timeout=40s ./internal/rsm/... ./internal/kv/...`；暂存审查与 `git diff --cached --check` | 通过；并发提交、Start 返回前已应用、取消/期限/换任期/Stop 清理、身份/索引/任期校验、空操作、未知命令失败及等待者上限；任务与等待者归零 |
| 03.3 | `go test -race -timeout=60s ./internal/node/... ./internal/client/... ./internal/cluster/...`；暂存审查与 `git diff --cached --check` | 通过；正式 Get/Put 走日志、故障切换、全部节点停启、无多数派超时/未知写入、期限与 Leader 缓存、重置中取消及旧代迟到结果隔离、实际丢失写入响应后的冲突语义 |
| 03.4 | `go test -race -timeout=90s ./internal/rsm/... ./internal/cluster/...`；暂存审查与 `git diff --cached --check` | 通过；同一应用边界快照、启动前恢复、覆盖等待者与旧快照拒绝、损坏/边界不匹配拒绝启动、真实自动压缩与 InstallSnapshot、后续写入及全体重启后读取一致 |
| 03.5 | `go test -race -timeout=90s ./internal/cluster/...`；`go test -race -timeout=120s ./...`、`go vet ./...`、`go mod verify`；相对链接、课程代码隔离与暂存审查 | 全部通过；Porcupine v1.0.3 非确定版本模型仅接受 Ok，未知写入保留；并发/分区/节点恢复/真实快照、丢响应与超时后提交均线性一致；50 次节点停启、20 次重置后主任务/等待者/调用计数归零，运行基线 24 个任务 |
| 04.1 | `go test -race ./internal/auth/... ./internal/httpapi/... ./internal/config/...`、`go vet ./internal/auth/... ./internal/httpapi/... ./internal/config/...`；暂存审查与 `git diff --cached --check` | 通过；覆盖会话/过期/注销/重启、常量时间摘要、登录与缓存上限、同源及代理信任、无密码模式；生产默认 Secure，本地需显式配置 |
| 04.2 | `go test -race -timeout=40s ./internal/observe/... ./internal/httpapi/...`、`go vet ./internal/observe/... ./internal/httpapi/...`；暂存审查与 `git diff --cached --check` | 通过；真实 HTTP 首帧与 flush、20 连接/断线释放、慢队列回收、500 条历史、重置清除并发送 reset、状态副本及无提案读取；心跳 15 秒，写入期限 2 秒 |
| 04.3 | `go test -race -timeout=90s ./internal/httpapi/... ./internal/cluster/...`、相关包 `go vet`；真实进程 `/healthz` 与 `/api/state` 冒烟；前端 `pnpm build`、代理配置 Oxlint/Oxfmt；暂存审查 | 全部通过；覆盖已实现路由/权限/输入/取消、真实写入丢响应的 WRITE_UNKNOWN、重置及无多数派健康检查；Vite 仅有既有未来 native loader 提示 |
| 04.4 | `go test -race -timeout=120s ./...`、`go vet ./...`、`go mod verify`、`go build`；真实进程 20 条 SSE + 登录/KV/全节点停止后 health/SIGTERM；文档链接、`src/` 隔离与暂存检查 | 全部通过；可控时钟验证 5/s/突发 10、屏障验证 16 在途、共享额度/取消释放、8 KiB/非法 UTF-8、汇总资源与日志脱敏；SIGTERM 小于 1 秒退出，订阅/请求/集群请求均归零；未执行后续 05–07 或线上部署 |
| 05.1 | 前端 `pnpm build`、`pnpm test:browser --run --browser.headless`（5 测试）；修改文件 Oxlint/Oxfmt；暂存审查 | 通过；覆盖中文深色布局、390px 窄屏、键盘登录/错误密码/注销、无密码与 401 会话失效；固定预优化依赖消除测试重载；Node 20 默认失败报告器有 Map.groupBy 兼容问题，诊断用 JSON reporter，最终正常入口通过，未升级工具链 |
| 05.2 | 前端 `pnpm build`、`pnpm test:browser --run --browser.headless`（8 测试）；修改文件 Oxlint/Oxfmt；暂存审查 | 通过；单一 EventSource、StrictMode/引用释放、初始状态/重连/过期视图、跨集群 reset、500 事件裁剪/去重、共享概览与登录草稿稳定；生产只消费真实 SSE，未持久化集群状态 |
| 05.3 | 前端 `pnpm build`、`pnpm test:browser --run --browser.headless`（12 测试）、修改文件 Oxlint/Oxfmt；真实 Chromium → Vite 代理 → Go 后端登录/停止节点 1/恢复节点 1；暂存审查 | 通过；SVG 双向拓扑、多 Leader/停止/过期、指标与分区、对称矩阵、只读/演示互斥、控制失败与 reset 确认；操作等待 SSE 实际状态，无乐观角色修改 |
| 05.4 | 前端 `pnpm build`、`pnpm test:browser --run --browser.headless`（21 测试）、修改文件 Oxlint/Oxfmt；暂存审查 | 通过；新建/Get/显式版本填写/条件更新、规范 uint64 字符串与中文字节边界、五类业务错误及 WRITE_UNKNOWN 核对、401/访客历史、SSE 下草稿稳定与 reset 清理；Put 响应丢失保守报告未知，不自动重写 |
| 05.5 | 前端 `pnpm build`、`pnpm test:browser --run --browser.headless` 和 `pnpm test --run --browser.headless`（各 26 测试）；修改源码 Oxlint/Oxfmt；真实 Chromium/Go 联调与桌面/390px 截图、减少动画检查；文档链接、课程隔离与暂存审查 | 通过；日志全局对齐/三阶段/快照覆盖/100 条截断/选择清理；节点 0 与集群事件、类型筛选、暂停仍接收并裁剪到 500；补充成功响应体截断保留 WRITE_UNKNOWN 回归；真实管理员 KV 与访客共享结果、无页面错误；未执行 06–07、部署或完整 E2E 套件 |
| 06.1 | `go test -race -timeout=90s ./internal/cluster/... ./internal/httpapi/... ./internal/observe/... ./internal/admission/...`、相关包 `go vet`；暂存审查 | 通过；真实选举/复制与故障切换、运行/集群 ID 隔离、后端控制互斥、共享额度不绕过、步骤超时、取消/reset 与任务归零、SSE 步骤/结束事件；分区与快照流程在 06.2 接入 |
| 06.2 | `go test -race -timeout=180s ./internal/cluster/... -run TestFaultScenario -v`（分区/快照各重复 3 次）、相关 Cluster/HTTP/admission race 测试与 `go vet`；暂存审查 | 通过；少数派明确目标诊断追加但不提交、正常客户端多数派写入/恢复收敛；1 KiB 值按每批至多 24 次、最多 8 批且共享 5/s 准入，提前观察真实自动快照后停止；落后节点实际 SnapshotsInstalled > 0、后续写读和三副本索引一致；两种故障阶段取消均恢复控制 |
| 06.3 | 后端 `go test -race -timeout=180s ./...`、`go vet ./...`、`go mod verify`、`go build`；前端 `pnpm build`、`pnpm test:browser --run --browser.headless`（34 测试）及修改文件 Oxlint/Oxfmt；真实 Chromium/Go 四流程、访客同步、取消与确认重置、390px/减少动画、运行中 SIGTERM；文档与暂存审查 | 全部通过；故障阶段超时/reset 恢复手动操作、旧 context 拒绝新代、注销不终止及退出取消；取消不清空共享速率预算，测试等待额度恢复后核对读取；运行中 SIGTERM 小于 1 秒，场景/请求/订阅均归零；07 与上线未执行 |
| 07.1 | 后端 `go test -race -timeout=180s ./...`、`go vet ./...`、`go mod verify`；前端 frozen install、`pnpm build`、Vitest Chromium（33 测试）、`pnpm test:e2e --repeat-each=2`（4/4 通过）；修改文件 Oxlint/Oxfmt、暂存检查 | 通过；真实 Go/Vite 双 browser context 验证管理员/匿名权限、KV/冲突/Get、节点停启、四流程/取消、断线与跨集群重连/注销；20 条真实 SSE 全部接收操作、第 21 条 429、关闭归零；补充 retry:1000 提示并允许浏览器退避；无工具升级/浏览器重装、凭据/trace 未入库；Docker 尚不可用，07.2 尚未验收 |
| 07.2（修订前记录） | `make -C demo build`、`make -C demo smoke`、完整串行 `make -C demo test`（后端 race/vet/verify、33 个组件测试、2 个 E2E）；dev 正常 SIGTERM/端口冲突清理、静态路由测试、`file`/`ldd`、Python 语法/文档链接/课程隔离检查；`make -C demo docker` | 本地验证通过，二进制为静态链接；页面/about/资源与 API 边界、登录/KV、20 SSE/第 21 条拒绝、无多数派 health、SIGTERM 与重启新集群/旧会话失效均通过；首轮并行开发验证期间 E2E 快照时间线断言超时，独立串行总入口复跑通过，未跳过用例；Docker 命令因 `docker: command not found` 失败（底层 exit 127），未运行容器，当时本步不勾选、不提交，07.3–07.4 未执行；该容器要求现已按用户指示移除 |
| 2026-11-04 范围修订后复验 | `make -C demo build smoke`、`make -C demo test`；Node/pnpm/Go/Python 版本、Python 语法、文档相对链接、`git diff --check`、`src/` 隔离、交付文件存在性检查 | 通过：Go race/vet/模块校验、前端类型/构建、33 个组件测试、2 个真实 E2E、本地进程冒烟；Node 20.19.2 / pnpm 12.16.1 / Go 1.27.3 / Python 3.13.5。已移除未提交 Docker 草稿、Make 目标和脚本镜像分支；Vite 仍有既有未来 native loader 提示，未升级工具链。整体交付尚未完成，缺项见下表；本轮未创建新提交 |
| 07.2 | 复用本会话已通过的 `make -C demo build smoke`、`make -C demo test`（33 组件 / 2 E2E）和 dev 清理验证；本轮 `make -C demo smoke`、代码/暂存审查与 `git diff --cached --check` | 通过；按用户要求提交本地打包实现与无 Docker 范围修订，未重复未变化的重型测试；无容器/CI/线上操作 |
| 07.3 | `make -C demo validate-render`（官方 2020-12 JSON Schema + Ajv 5.0.0 CLI / ajv-formats 2.1.1）；`make -C demo render-build smoke`；Shell 语法/版本拒绝；真实生产启动命令的 HTTPS Origin/Secure Cookie/KV/跨源拒绝/SIGTERM；暂存审查 | 通过；Schema SHA-256 `8a3fb8da6b4f55fe686fbefa790e011d3dd7895f013f355953c572a21ab6494a`；精确 Node/pnpm/Go 检查与本地构建通过。Render 新环境的隔离工具安装分支和平台实际运行未执行；Go 使用 GOTOOLCHAIN 选择构建版本。CI 按用户指示取消，无工作流/远程运行，不创建 Render 服务 |
| 07.4 | 最终 deployment/acceptance/README/architecture/api 文档；18 份 Markdown 的 81 个相对链接/锚点、21 个 Shell 示例，Python/Shell 语法、Make 命令、暂存审查；自 00.1 之前基线检查 src、模块依赖与产物/环境文件；引用已通过测试和 07.3 构建/启动/schema 记录 | 通过；本次仅文档收口，未重复未变化的重型测试。已验证可执行源码为 `622106c7177c3e48fc884e5faee99331b0de95fc`；可部署交付完成。Docker/CI 工作流已取消，未 push、未创建 Render 服务、未上线 |

## 2026-11-04 范围修订时验收结论（历史）

以下是前次现状验收快照；后续状态以进度勾选和新增验证记录为准。取消 Docker 后，本地应用功能与打包验证通过；CI、原生 Render 配置和最终交付文档仍属于当前计划。

| 范围 | 当前证据与结论 |
|---|---|
| 00–06、07.1 | 已有步骤提交与验证记录；本轮完整测试入口回归通过 |
| 07.2 本地打包与命令 | 工作区实现已具备，build/smoke/test 全部通过；原有 dev 正常退出/失败清理记录仍适用。尚未创建该步骤提交，故进度项保留未勾选 |
| 07.3 CI / Render | `.github/workflows/` 中无工作流，根目录 `render.yaml` 不存在；原生跨语言构建配置及 Blueprint 校验尚未实施 |
| 07.4 交付文档 | `demo/docs/deployment.md` 不存在；原生部署说明、最终文档状态清理与配置验收引用尚未收口 |

本轮验收对象为基于 `913cb99` 的当前工作区：包含先前保留的本地打包实现与本次无 Docker 范围修订。没有创建远程服务、push 或线上部署；课程 `src/` 未修改。实际本地命令见[工程 README](../../README.md#统一本地命令)。

## 最终交付结论

**可部署交付完成。** 00–07 的 31 个步骤已按修订范围验收并提交；07.3 保留原生 Render Blueprint，CI 工作流和 Docker 均按用户要求取消。07.2 提交为 `2f2bee5`，07.3 为 `622106c`；07.4 的实际提交通过 Git 历史 `Plan-Step: 07.4` 定位。

00–07 验收时的最后可执行源码/构建配置为 `622106c7177c3e48fc884e5faee99331b0de95fc`；最终文档未改变运行源码。完整命令、工具版本和本地结果见[交付验收](../acceptance.md)，交互启动见[工程说明](../../README.md#统一本地命令)，后续用户自行部署见[部署文档](../deployment.md)。未 push、未创建 Render 服务、未执行线上验证。

## 后续扩展：前后端分离部署

用户在 00–07 完成后追加分别部署前后端的要求。扩展保留原单服务方式，新增一个 Go API Web Service 与一个前端 Static Site 的两服务配置（历史文件 `render.split.yaml`，当前已移除）和[操作说明](../split-deployment.md)。API 通过前端同源 rewrite 转发，继续采用 host-only/Secure/Strict Cookie；不增加跨站 token 持久化或任意来源 CORS。

backend/frontend 独立构建、api-only 启动、静态前端与真实 API 的 2 个双会话 E2E、两个 Blueprint schema 及原有 `make -C demo test smoke` 回归（33 组件 / 2 个原有 E2E）已通过；完整记录见[扩展验收](../acceptance.md#后续扩展前后端分离部署)。扩展提交在 Git 历史中以 `Plan-Extension: split-deployment` 标识。Render 实际网络/服务创建未执行；Docker/CI 继续取消。
