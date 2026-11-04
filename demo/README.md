# Lab 3/4 可视化演示项目

目标是把 Raft、RSM 和 KV 服务制作成可部署到 Render 的中文演示控制台：一个 Go 服务运行三个节点实例，管理员操作集群，访客同步观看。

## 当前状态

- 前端已完成中文深色控制台、架构说明、管理员会话、SSE 状态、SVG 拓扑与控制、版本 KV、复制日志和有界事件时间线；沿用既有 React / Router / Query / Form / Zustand / Tailwind / Base UI 体系。
- 已验证访客只读、管理员操作、断线恢复、结果未知、快照边界与窄屏行为。四个预设演示已接入真实状态推进、取消恢复和互斥控制；完整 E2E / Docker / CI / Render 配置在 07 实现。
- 独立 Go 后端已提供配置解析、`/healthz`、内存存储、可分区/可取消的模拟 RPC、Raft/RSM 与带版本 KV 三节点集群；已验证快照恢复、线性一致性与任务释放。已接入管理员会话、业务 HTTP/SSE 与 Vite 开发代理；已具备有界资源、结构化审计日志和优雅退出；Docker、Render 及完整前后端流程测试尚待实施。
- 原课程实现仍保留在仓库的 `src/` 目录。

## 文档入口

- [完整实施计划](./docs/implementation-plan.md)：项目结构、接口、状态分工、部署和验收要求。
- [子计划与执行进度](./docs/plans/README.md)：8 份子计划、31 个步骤；每步验收后单独提交，附英文提交标题。
- [后端架构](./docs/architecture.md)：请求数据流、锁边界、恢复与一致性验证。
- [后端开发说明](./backend/README.md)：存储、Gob 注册、网络生命周期与传输结果语义。
- [接口契约](./docs/api.md)：HTTP 路由、DTO、错误码与 SSE 事件。
- [前端开发说明](./frontend/README.md)：实际依赖配置、环境要求、pnpm 命令和测试方式。

## 启动前端

沿用当前 Node.js `20.19.2` 和 pnpm，从仓库根目录执行；只有实际启动、构建或测试出现 Node 兼容性错误时，再提示更新版本：

```bash
cd demo/frontend
pnpm install --frozen-lockfile
pnpm dev
```

当前环境已安装 Playwright 和 Chromium，无需重复安装。

## 启动后端

使用 Go `1.27.3`，模块 `kvserver-demo` 独立于课程模块：

```bash
cd demo/backend
go test ./...
go vet ./...
go run ./cmd/demo
```

默认监听 `0.0.0.0:8080`，可用 `PORT=10000 go run ./cmd/demo` 更改端口；PORT 仅接受 1–65535 的十进制整数。`GET /healthz` 返回 `200 {"status":"ok"}`，无需集群或管理员密码。业务 API 与前端代理已接入；登录与同源配置见[后端说明](./backend/README.md#管理员会话)和[前端联调说明](./frontend/README.md#环境与启动)。

Render 第一版使用免费单服务和内存存储；节点模拟重启保留该节点的内存持久化状态，整个服务重启后创建新集群。本轮交付包括本地验收、容器、CI / Render 配置和部署说明，不执行 Render 上线或最终线上验证。


## 运行演示

启动前后端后，管理员登录并在“预设演示”中选择流程。每次会新建集群并清空当前数据；访客同步观看真实进度。推荐依次运行选举复制、故障切换、网络分区、快照追赶，再尝试取消或确认重置。快照按批次共用 5/s 的写入额度，等待真实安装和副本追赶。

演示期间手动 KV、节点和网络控制返回 SCENARIO_BUSY；取消和失败会恢复网络/节点并保留已提交数据，管理员注销不终止演示。三个节点与可分区网络均在一个 Go 进程内模拟，平台进程重启会丢失全部数据与会话。详细操作见[前端说明](./frontend/README.md#演示操作顺序)。
