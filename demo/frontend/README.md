# KVServer Web 前端

Lab 3/4 Raft 与 KV 可视化演示控制台的前端工程。已完成中文深色控制台、管理员会话、SSE 集群状态、拓扑控制、版本 KV、复制日志与事件时间线。所有生产数据来自真实 Go 后端；预设演示流程在子计划 06 接入。

完整实施范围见 [实施计划](../docs/implementation-plan.md)。依赖版本以 [package.json](./package.json) 和 `pnpm-lock.yaml` 为准。

## 技术配置

| 能力 | 当前配置 | 接入情况 |
|---|---|---|
| 基础框架 | React 19、TypeScript 7、Vite 8 | 已接入 |
| 编译优化 | React Compiler、Babel / Rolldown 插件 | 已在 Vite 中配置 |
| 路由 | TanStack Router、文件路由插件 | `/` 控制台、`/about` 架构与边界说明 |
| HTTP 请求状态 | TanStack Query | 管理会话与 HTTP mutation；401 自动刷新会话 |
| 共享状态 | Zustand 5 | SSE 快照、连接、500 条事件与日志选择 |
| 表单 | TanStack Form | 本地登录与 KV 表单；UTF-8 字节与版本校验 |
| 样式与组件 | Tailwind CSS 4、shadcn `base-nova`、Base UI | 现有深色变量、Button、可访问 Dialog |
| 图标与字体 | Lucide React、Geist Variable | 图标库已安装，字体已引入 |
| 样式辅助 | `cn`、class-variance-authority、tw-animate-css | 已用于样式工具与组件配置 |
| 静态检查与格式 | Oxlint、Oxfmt | 已配置脚本 |
| 浏览器测试 | Vitest 5、Playwright provider、vitest-browser-react、Chromium | 已统一 Chromium Browser Mode，包含会话、SSE、拓扑、KV、日志和时间线行为测试 |

`@vitest/browser-playwright` 为 Vitest 提供浏览器执行环境；独立的 `@playwright/test` 尚未安装，完整前后端 E2E 测试将在对应阶段补充。

## 环境与启动

沿用当前 **Node.js `20.19.2` 和 pnpm `12.16.1`**。先使用当前环境执行开发、构建与测试；只有实际运行出现 Node 兼容性错误时，再说明错误并提示更新，不仅凭依赖的 `engines` 声明要求提前升级。这一约定不表示所有构建和测试流程已经验证通过。

`packageManager` 已固定为 `pnpm@12.16.1`；CI 与 Docker 应使用相同版本。

从仓库根目录执行：

```bash
cd demo/frontend
pnpm install --frozen-lockfile
pnpm dev
```

访问终端显示的 Vite 开发地址。`/api` 已代理至 `http://127.0.0.1:8080`，保留原始 Host 与 Origin，SSE 可直接流式转发。后端在 `../backend` 启动：

```bash
ADMIN_PASSWORD=本地测试密码 ALLOW_INSECURE_HTTP=true PUBLIC_ORIGIN=http://localhost:5173 go run ./cmd/demo
```

浏览器统一访问 Vite 地址并使用相对 `/api` URL，fetch 沿用同源 Cookie，EventSource 使用 `/api/events`。Origin 的主机与端口须与实际 Vite 地址一致（若端口变化同步配置）。密码只用于本地进程环境，不写入前端变量或持久化。健康检查直接访问后端 `/healthz`。控制台已实现；预设演示流程将在子计划 06 接入。

只维护 `pnpm-lock.yaml`，不要混用 npm 或 Yarn 生成其他锁文件。新增依赖使用 `pnpm add`，开发依赖使用 `pnpm add -D`，并提交更新后的 manifest 和锁文件。

## 常用命令

以下命令均在 `demo/frontend` 下执行。

| 命令 | 用途 |
|---|---|
| `pnpm dev` | 启动 Vite 开发服务器 |
| `pnpm build` | 执行 `tsc -b` 类型检查并构建到 `dist/` |
| `pnpm preview` | 本地预览构建产物，不作为生产服务器 |
| `pnpm lint` | 使用 Oxlint 检查代码 |
| `pnpm format` | 使用 Oxfmt 格式化文件，会改写文件 |
| `pnpm format:check` | 只检查格式 |
| `pnpm test` | 启动 Vitest 测试，交互模式下通常保持监听 |
| `pnpm test --run --browser.headless` | 单次运行无头 Chromium 浏览器测试 |
| `pnpm test:browser` | 使用复用 Vite 配置的浏览器测试入口，支持相同的单次无头参数 |

当前环境已安装 Playwright 和 Chromium，直接使用现有安装执行测试，无需重复安装。以下命令仅用于新环境或浏览器缺失时：

```bash
pnpm exec playwright install chromium
```

新建 Linux CI 环境时，如需同时安装浏览器与系统依赖，可执行：

```bash
pnpm exec playwright install --with-deps chromium
pnpm test --run --browser.headless
```

`pnpm test` 与 `pnpm test:browser` 复用同一份 Vite 插件、`@/` 别名和显式 Chromium 实例。测试覆盖路由与 Query Provider、会话/权限、SSE 生命周期、KV 语义、集群控制、快照与日志、事件筛选/裁剪/暂停以及窄屏布局；运行 `pnpm test:browser --run --browser.headless` 可单次验收。组件测试使用现有 Vitest Browser Mode 与 vitest-browser-react；独立 E2E 测试需要后续添加 `@playwright/test` 和相应配置。

## 目录与约定

```text
src/
├── main.tsx                 # 创建 Router，挂载 RouterProvider
├── routeTree.gen.ts         # 路由插件生成，不手动编辑
├── index.css                # Tailwind、主题变量、字体与全局样式
├── routes/
│   ├── __root.tsx           # 根布局与 QueryClientProvider
│   ├── index.tsx            # 实时控制台
│   └── about.tsx            # 架构与演示边界
├── api/                     # fetch、SSE 与共享错误
├── app/                     # Provider、侧栏与顶部会话
├── stores/                  # 有界 SSE 状态
├── features/                # auth、cluster、kv、logs、timeline
├── test/                    # 仅测试使用的 mock 与 fixture
├── components/ui/           # shadcn / Base UI 基础组件
└── lib/utils.ts             # 导出 cn 工具
```

`src/types/api.ts` 对应[接口契约](../docs/api.md)。`features/` 实现生产面板，`api/` 使用原生 fetch/EventSource；`test/` 与 `*.test.tsx` 中的 mock 只用于可控边界测试，不会成为生产数据源。

- Vite 和 TypeScript 都已配置 `@/` 指向 `src/`；组件生成规则见 `components.json`。
- 文件路由插件负责生成路由树，并已启用自动代码分割；新增页面修改 `routes/`，不编辑生成文件。
- UI 沿用现有 Base UI、shadcn 和 Tailwind 配置。全局 CSS 包含明暗主题变量，应用根元素已启用 `.dark`，支持窄屏、键盘操作、焦点提示与减少动画偏好。

## 状态与通信分工

- **Zustand**：保存 SSE 集群展示快照、连接状态和有界事件历史；应用内统一维护一个 EventSource。不要将集群快照持久化到 localStorage。
- **TanStack Query**：处理登录会话查询及 HTTP 操作状态。SSE 集群快照只由 Zustand 管理，不在两个缓存中重复维护。
- **TanStack Form**：处理登录与 KV 表单的输入、校验和提交协调；密码不进入全局 store 或持久化存储。
- **组件状态**：处理筛选、弹窗和暂停滚动等局部交互。
- **原生 `fetch` / `EventSource`**：与 Go 后端通信。节点状态和权限以服务端为准，前端不自行推断请求已提交或管理员权限。

## 构建与 Render

目标部署方式为 Docker 多阶段构建：前端阶段沿用当前 Node.js `20.19.2` 和固定版本 pnpm，执行 `pnpm install --frozen-lockfile`、`pnpm build`，再将 `dist/` 与 Go 二进制打包，由 Go 同源提供页面、API 与 SSE。只有实际出现 Node 兼容性错误时，再提示更新并同步相关环境版本。当前 Docker 与 Render 配置尚待实施。

当前计划交付可部署版本及操作说明，验收在本地与容器中完成，不执行最终的 Render 上线验证。

生产静态文件服务需对非 API 页面路径回退到 `index.html`，保证直接访问或刷新 `/about` 等路由正常；未知 API 路径不能返回前端页面。

浏览器二进制只用于测试环境，不放入最终运行镜像。管理员密码通过后端运行时环境变量设置，不写入 `VITE_*`、前端代码或构建产物。

## 控制台行为与验证限制

- 应用只维护一个 EventSource，StrictMode 挂载/清理不会残留连接。断线保留快照并提示过期，完整 state 恢复后才显示实时状态；新 clusterId 清理旧事件、请求展示与日志选择。
- 集群角色按节点本地认知显示，允许多个 Leader。HTTP 控制完成后继续等待 SSE 状态确认，不乐观改变角色；reset 有确认弹窗。演示 running/cancelling 时禁用手动操作，保留 reset 入口。
- 正式 Get/Put 需要管理员并经过共识。版本始终保持字符串，长度按 UTF-8 字节校验。读取结果仅通过显式按钮填入版本，状态更新不覆盖草稿。WRITE_UNKNOWN 提供对原请求键重新读取的入口，不自动重写；浏览器丢失 Put 响应也保守报告结果未知。
- 所有人可查看最近 20 条操作及带有“可能滞后”说明的调试副本。日志按全局索引对齐，以 commitIndex/lastApplied 区分阶段；每节点展示最多 100 条，快照只显示边界和覆盖范围。
- 时间线按节点/类型筛选，节点 0 与集群事件分别处理；最多 500 条。暂停只暂停自动滚动，不暂停 SSE 或缓存裁剪。表格窄屏可键盘/触屏滚动。
- 已用真实 Chromium 经 Vite 代理验证登录、节点停止与恢复、KV 新建/读取/版本更新/冲突及访客同步；完整 E2E 测试套件、生产静态路由回退和容器验收属于 07，当前未声称完成。预设演示执行与 UI 属于 06。

当前 Node 20.19.2 可完成构建与测试，但 Vitest 5 的默认失败报告器可能因 `Map.groupBy` 不可用而遮挡原始错误。遇到该实际兼容问题时可先使用 JSON 报告诊断：

```bash
pnpm test:browser --run --browser.headless --reporter=json --outputFile=/tmp/raft-browser-results.json
```

未自动升级 Node 或安装浏览器；如失败报告器持续阻塞常规诊断，再更新工具链并同步版本记录。
