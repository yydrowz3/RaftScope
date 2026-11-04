# KVServer Web 前端

Lab 3/4 Raft 与 KV 可视化演示控制台的前端工程。当前已完成路由、UI、数据请求和测试工具配置，已接入中文深色控制台布局、架构说明和管理员会话；实时集群面板、SSE 与 KV 操作在后续步骤实现。

完整实施范围见 [实施计划](../docs/implementation-plan.md)。依赖版本以 [package.json](./package.json) 和 `pnpm-lock.yaml` 为准。

## 技术配置

| 能力 | 当前配置 | 接入情况 |
|---|---|---|
| 基础框架 | React 19、TypeScript 7、Vite 8 | 已接入 |
| 编译优化 | React Compiler、Babel / Rolldown 插件 | 已在 Vite 中配置 |
| 路由 | TanStack Router、文件路由插件 | 已有 `/`、`/about` 与根布局 |
| HTTP 请求状态 | TanStack Query | 根布局已挂载 QueryClientProvider，业务请求待实现 |
| 共享状态 | Zustand 5 | 已安装，业务 store 待实现 |
| 表单 | TanStack Form | 已安装，业务表单待实现 |
| 样式与组件 | Tailwind CSS 4、shadcn `base-nova`、Base UI | 已接入样式，已有 Button 组件 |
| 图标与字体 | Lucide React、Geist Variable | 图标库已安装，字体已引入 |
| 样式辅助 | `cn`、class-variance-authority、tw-animate-css | 已用于样式工具与组件配置 |
| 静态检查与格式 | Oxlint、Oxfmt | 已配置脚本 |
| 浏览器测试 | Vitest 5、Playwright provider、vitest-browser-react、Chromium | 已统一 Chromium Browser Mode，包含基础导航与 Query 根布局测试 |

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

浏览器统一访问 Vite 地址并使用相对 `/api` URL，fetch 沿用同源 Cookie，EventSource 使用 `/api/events`。Origin 的主机与端口须与实际 Vite 地址一致（若端口变化同步配置）。密码只用于本地进程环境，不写入前端变量或持久化。健康检查直接访问后端 `/healthz`。前端业务页面在子计划 05 实现。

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

`pnpm test` 与 `pnpm test:browser` 复用同一份 Vite 插件、`@/` 别名和显式 Chromium 实例。基础测试验证首页、About 的链接导航与根布局 Query Provider；运行 `pnpm test:browser --run --browser.headless` 可单次验收。组件测试使用现有 Vitest Browser Mode 与 vitest-browser-react；独立 E2E 测试需要后续添加 `@playwright/test` 和相应配置。

## 目录与约定

```text
src/
├── main.tsx                 # 创建 Router，挂载 RouterProvider
├── routeTree.gen.ts         # 路由插件生成，不手动编辑
├── index.css                # Tailwind、主题变量、字体与全局样式
├── routes/
│   ├── __root.tsx           # 根布局与 QueryClientProvider
│   ├── index.tsx            # 当前首页示例
│   └── about.tsx            # 当前 About 示例
├── components/ui/           # shadcn / Base UI 基础组件
└── lib/utils.ts             # 导出 cn 工具
```

`src/types/api.ts` 已对应[接口契约](../docs/api.md)定义 HTTP/SSE DTO，目前不发送业务请求。后续新增 `features/` 组织集群、KV、日志和时间线业务，`api/` 封装 HTTP 与 SSE，`stores/` 存放 Zustand store。

- Vite 和 TypeScript 都已配置 `@/` 指向 `src/`；组件生成规则见 `components.json`。
- 文件路由插件负责生成路由树，并已启用自动代码分割；新增页面修改 `routes/`，不编辑生成文件。
- UI 沿用现有 Base UI、shadcn 和 Tailwind 配置。全局 CSS 包含明暗主题变量，目标控制台启用深色主题仍需在应用根元素设置 `.dark`。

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
