# Raft / KV 可视化演示

一个 Go 进程运行五个独立的 Raft / RSM / 版本 KV 节点，通过可分区的内存 RPC 通信。支持英文、简体中文和日文的控制台提供实时拓扑、KV、复制日志、事件时间线和四个真实演示；管理员操作同一个共享集群，匿名访客同步观看。

按修订后的 00–07 计划完成本地实现、验收与原生 Render 配置，交付为**可部署版本**。Docker 与 CI 工作流按用户要求取消；本次未创建 Render 服务、未上线、未 push。验证证据及范围见[交付验收](./docs/acceptance.md)。课程 `src/` 保持不变。

还支持[前后端分离部署](./docs/split-deployment.md)：一个 Render Go Web Service + 一个 Static Site，前端同源 `/api` 转发到独立后端。两服务模板见[render.split.yaml](../render.split.yaml)，需要填写实际前后端地址。

## 环境

使用 Linux / WSL、Bash、GNU Make、Python 3.9+，以及已验证的 Go **1.27.3**、Node **20.19.2**、pnpm **12.16.1**。Go race 测试需要可用的 C 编译器。当前环境已安装 Playwright 1.64.1 / Chromium，无需重复安装；新环境安装方法见[前端说明](./frontend/README.md#常用命令)。

## 统一本地命令

以下命令从仓库根目录执行。首次启动时复制配置模板，在 `demo/backend/.env` 中填写 `ADMIN_PASSWORD`：

```bash
cp -n demo/backend/.env.example demo/backend/.env
# 编辑 demo/backend/.env，填写 ADMIN_PASSWORD
make -C demo dev
```

访问 [http://localhost:5173](http://localhost:5173)。登录使用 `.env` 中的密码；不设置密码时页面可匿名观察，管理员功能不可用。后端通过 dotenv 加载工作目录下的 `.env`，已设置的进程环境变量优先；文件不存在时仍可直接使用环境变量启动。真实 `.env` 已被 Git 忽略。开发命令同时管理后端 8080 和 Vite 5173，Ctrl-C / SIGTERM 或任一服务退出时清理两个进程组。开发脚本统一设置端口、Origin、HTTP Cookie 和 API 模式，可用 shell 环境变量 `PORT` / `WEB_PORT` 设置其他不同端口；仍按终端打印的 localhost 地址访问。

| 命令 | 行为 |
|---|---|
| `make -C demo test` | 串行运行后端 race/vet/模块校验、前端类型与构建、组件测试与真实双会话及响应式 E2E |
| `make -C demo test-e2e-split` | 已构建前端与 API 两个独立进程的真实双会话 E2E |
| `make -C demo build-backend` / `build-frontend` | 分别只构建后端 / 前端 |
| `make -C demo build` | frozen install 后构建 `demo/build/demo` 与 `demo/build/web/` |
| `make -C demo smoke` | 测试已构建产物的页面、权限/KV、20 SSE、无多数派健康、退出及重启 |
| `make -C demo render-build` | 执行 Render 原生构建脚本，检查精确工具版本 |
| `make -C demo validate-render` | 下载官方 JSON Schema，以 Ajv 校验单服务与分离部署两个 Blueprint，需要网络与 curl |

只运行打包后的单进程服务：

```bash
make -C demo build
(cd demo/backend && STATIC_DIR=../build/web PUBLIC_ORIGIN=http://localhost:8080 ALLOW_INSECURE_HTTP=true ../build/demo)
```

访问 [http://localhost:8080](http://localhost:8080)；使用 `.env` 中的管理员密码。`STATIC_DIR` 为空时为 API 开发模式；设置后目录必须包含 `index.html`。`/about` 可直接访问或刷新，缺失资源及未知 API 返回 404。默认监听 `0.0.0.0:8080`，可通过 `PORT` 改变端口；`/healthz` 与 Leader / 多数派无关。

## 界面语言

首次访问默认英文，不跟随浏览器语言。顶栏语言菜单提供 English、简体中文和日本語，选择保存在 `raft-lab-language`，刷新后恢复；存储不可用时仍可在当前页面切换。语言切换即时更新页面、校验、错误、演示步骤与历史事件，不清空表单、不更换会话或 SSE 连接。用户输入和预设演示实际写入的 KV 数据保持原样。

## 演示与结果语义

管理员依次运行“选举与复制”“Leader 故障切换”“网络分区”“快照追赶”。每次演示会创建新集群并清空数据，所有访客共享进度。快照流程按批次共用每秒 5 次操作额度，等待实际快照安装与五副本追赶，不能把动画当作完成依据。

演示期间手动 KV / 节点 / 网络控制互斥，保留取消和确认重置。取消或失败恢复网络和停止节点，保留已提交数据；注销不终止演示。节点模拟重启保留该节点内存状态；集群重置清空业务数据；进程重启还清空管理员会话。这里的节点与断链均在同一进程内模拟。

正式 Get / Put 均需管理员并经多数派提交、应用。新建版本为字符串 `"0"`，成功后为 `"1"`，更新须匹配当前版本。`WRITE_UNKNOWN` 表示写入可能已执行，应重新 Get 核对；不应直接重写。调试副本可能滞后，不能代替一致性 Get。

所有数据公开给访客，请只使用演示数据。KV 上限 100 键、键 256 UTF-8 字节、值 1 KiB；每秒 5 次、突发 10、最多 16 个在途操作。SSE 最多 20 个连接，事件 500 条，节点展示日志 100 条；请求最长 5 秒。完整边界见[接口契约](./docs/api.md)。

## 文档入口

- [架构](./docs/architecture.md)：数据流、锁、快照、代际隔离及单进程边界。
- [接口](./docs/api.md)：权限、DTO、版本、限额、业务错误与 SSE。
- [分离部署](./docs/split-deployment.md)：两个服务的构建、路由、域名与本地复现。
- [部署与运维](./docs/deployment.md)：原生 Render 配置、密码、冷启动、日志与版本回退。
- [验收记录](./docs/acceptance.md)：源码版本、实际命令、结果与验证限制。
- [前端](./frontend/README.md) / [后端](./backend/README.md)：开发与测试入口。
- [实施计划](./docs/implementation-plan.md) / [步骤进度](./docs/plans/README.md)：修订范围与每步提交记录。
