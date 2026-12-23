# KVServer Web 前端

Lab 3/4 Raft 与 KV 可视化演示控制台的前端工程。已完成支持深浅主题及英文、简体中文、日文的控制台、管理员会话、SSE 集群状态、拓扑控制、版本 KV、复制日志与事件时间线。所有生产数据来自真实 Go 后端；四个预设演示已接入启动、进度、取消和失败恢复。

完整实施范围见 [实施计划](../docs/implementation-plan.md)。依赖版本以 [package.json](./package.json) 和 `pnpm-lock.yaml` 为准。

## 技术配置

| 能力           | 当前配置                                                      | 接入情况                                                                    |
| -------------- | ------------------------------------------------------------- | --------------------------------------------------------------------------- |
| 基础框架       | React 19、TypeScript 7、Vite 8                                | 已接入                                                                      |
| 编译优化       | React Compiler、Babel / Rolldown 插件                         | 已在 Vite 中配置                                                            |
| 路由           | TanStack Router、文件路由插件                                 | `/` 控制台、`/about` 架构与边界说明                                         |
| HTTP 请求状态  | TanStack Query                                                | 管理会话与 HTTP mutation；401 自动刷新会话                                  |
| 共享状态       | Zustand 5                                                     | SSE 快照、连接、500 条事件与日志选择                                        |
| 表单           | TanStack Form                                                 | 本地登录与 KV 表单；UTF-8 字节与版本校验                                    |
| 样式与组件     | Tailwind CSS 4、shadcn `base-nova`、Base UI                   | 明暗主题、Card、表单、Dialog、Sheet、Table 与状态组件                       |
| 图标与字体     | Lucide React、Geist Variable                                  | 图标库已安装，字体已引入                                                    |
| 样式辅助       | `cn`、class-variance-authority、tw-animate-css                | 已用于样式工具与组件配置                                                    |
| 静态检查与格式 | Oxlint、Oxfmt                                                 | 已配置脚本                                                                  |
| 浏览器测试     | Vitest 5、Playwright provider、vitest-browser-react、Chromium | 已统一 Chromium Browser Mode，包含会话、SSE、拓扑、KV、日志和时间线行为测试 |

`@vitest/browser-playwright` 提供组件测试环境；独立的 `@playwright/test` 固定为已安装浏览器匹配的 `1.64.1`，负责真实 Go 后端与独立 Vite 前端的 E2E。

## 环境与启动

沿用当前 **Node.js `20.19.2` 和 pnpm `12.16.1`**。先使用当前环境执行开发、构建与测试；只有实际运行出现 Node 兼容性错误时，再说明错误并提示更新，不仅凭依赖的 `engines` 声明要求提前升级。已验证结果与已知诊断限制见[验收清单](../docs/acceptance.md)。

`packageManager` 已固定为 `pnpm@12.16.1`；本地、原生部署与 GitHub Actions 使用相同版本。CI 的 Frontend 任务使用 Node `20.19.2`，完成类型/生产构建、Chromium 组件测试、三种部署模式 E2E，以及原生打包冒烟；步骤见[CI 运维说明](../docs/deployment.md#github-actions-ci)。

从仓库根目录执行：

```bash
cd demo/frontend
pnpm install --frozen-lockfile
cp -n .env.example .env
# 编辑 .env，设置 VITE_API_BASE_URL=http://localhost:8080
pnpm dev
```

访问 http://localhost:5173。浏览器直接连接 `.env` 中的后端地址，HTTP 与 SSE 共用该配置。后端切换到 `../backend` 目录后启动：

```bash
cp -n .env.example .env
# 编辑 .env，填写 ADMIN_PASSWORD
go run ./cmd/demo
```

`VITE_API_BASE_URL` 可选：未设置、空字符串或纯空白时，HTTP 与 SSE 使用同源 `/api/...`；非空时，值必须为后端 http(s) origin，不包含 `/api`、其他路径、查询、片段或用户凭据，末尾 `/` 会移除。非法非空值阻止开发启动和构建。Vite 自动加载 `.env`、`.env.local` 和对应 mode 文件，进程环境变量优先；修改后重启开发服务，生产地址变更需要重新构建。

页面首次加载时先请求后端 `/healthz`，不携带凭据。等待 3 秒后显示唤醒提示，2 分钟后可手动重试。健康检查成功后才会查询会话和连接 SSE。分离部署请先更新后端，确保浏览器可以跨域读取健康检查结果，详见[冷启动与排查](../docs/split-deployment.md#render-冷启动与排查)。

业务请求使用 `credentials: "include"`，EventSource 使用 `withCredentials: true`，未配置后端地址时访问同源 `/api/...`，配置时访问 `${VITE_API_BASE_URL}/api/...`。后端 `PUBLIC_ORIGIN` 未设置或为空时允许任意前端来源；若配置则必须与前端实际 origin 一致，例如 `http://localhost:5173`。管理员登录权限不受来源开放模式影响。本地前后端统一使用 localhost，不混用 127.0.0.1。独立站点 HTTPS 部署在后端设置 `SESSION_SAME_SITE=none`，详见[分离部署](../docs/split-deployment.md)。密码只由后端 dotenv 加载，不写入前端变量；真实 `.env` 已被 Git 忽略。

只维护 `pnpm-lock.yaml`，不要混用 npm 或 Yarn 生成其他锁文件。新增依赖使用 `pnpm add`，开发依赖使用 `pnpm add -D`，并提交更新后的 manifest 和锁文件。

## 常用命令

以下命令均在 `demo/frontend` 下执行。

| 命令                                 | 用途                                                        |
| ------------------------------------ | ----------------------------------------------------------- |
| `pnpm dev`                           | 启动 Vite 开发服务器                                        |
| `pnpm build`                         | 执行 `tsc -b` 类型检查并构建到 `dist/`                      |
| `pnpm preview`                       | 本地预览构建产物，不作为生产服务器                          |
| `pnpm lint`                          | 使用 Oxlint 检查代码                                        |
| `pnpm format`                        | 使用 Oxfmt 格式化文件，会改写文件                           |
| `pnpm format:check`                  | 只检查格式                                                  |
| `pnpm test`                          | 启动 Vitest 测试，交互模式下通常保持监听                    |
| `pnpm test --run --browser.headless` | 单次运行无头 Chromium 浏览器测试                            |
| `pnpm test:e2e:split`                | 构建 dist 后运行独立静态前端 + Go API 的双会话 E2E          |
| `pnpm test:e2e`                      | 自动启动独立后端和 Vite，运行真实双会话 E2E，结束时清理进程 |
| `pnpm test:browser`                  | 使用复用 Vite 配置的浏览器测试入口，支持相同的单次无头参数  |

当前环境已安装 Playwright 和 Chromium，直接使用现有安装执行测试，无需重复安装。以下命令仅用于新环境或浏览器缺失时：

```bash
pnpm exec playwright install chromium
```

新建 Linux 测试环境时，如需同时安装浏览器与系统依赖，可执行：

```bash
pnpm exec playwright install --with-deps chromium
pnpm test --run --browser.headless
```

`pnpm test` 与 `pnpm test:browser` 复用同一份 Vite 插件、`@/` 别名和显式 Chromium 实例。测试覆盖路由与 Query Provider、会话/权限、SSE 生命周期、KV 语义、集群控制、快照与日志、事件筛选/裁剪/暂停以及窄屏布局；运行 `pnpm test:browser --run --browser.headless` 可单次验收。组件测试使用现有 Vitest Browser Mode 与 vitest-browser-react；组件测试仅匹配 `src/**/*.test.{ts,tsx}`；独立 E2E 仅匹配 `e2e/**/*.spec.ts`，并参与 `pnpm build` 类型检查。

## 目录与约定

```text
src/
├── main.tsx                 # 创建 Router，挂载 RouterProvider
├── routeTree.gen.ts         # 路由插件生成，不手动编辑
├── index.css                # Tailwind 导入、主题变量、字体与基础设置
├── routes/
│   ├── __root.tsx           # 根布局与 QueryClientProvider
│   ├── index.tsx            # 实时控制台
│   └── about.tsx            # 架构与演示边界
├── api/                     # fetch、SSE 与共享错误
├── app/                     # Provider、侧栏与顶部会话
├── stores/                  # 有界 SSE 状态
├── features/                # auth、cluster、kv、logs、timeline、scenarios
├── test/                    # 仅测试使用的 mock 与 fixture
├── components/ui/           # shadcn / Base UI 基础组件
└── lib/utils.ts             # 导出 cn 工具
```

`src/types/api.ts` 对应[接口契约](../docs/api.md)。`features/` 实现生产面板，`api/` 使用原生 fetch/EventSource；`test/` 与 `*.test.tsx` 中的 mock 只用于可控边界测试，不会成为生产数据源。

- Vite 和 TypeScript 都已配置 `@/` 指向 `src/`；组件生成规则见 `components.json`。
- 文件路由插件负责生成路由树，并已启用自动代码分割；新增页面修改 `routes/`，不编辑生成文件。
- UI 沿用 Base UI、shadcn `base-nova` 和 Tailwind CSS 4。布局、响应式、状态和控件样式直接写在组件的 `className` 中；复用 `cn` 与组件 variants。`index.css` 仅保留框架导入、主题变量和基础设置，不添加业务选择器或业务 `@apply` 样式集合。
- 顶栏主题菜单提供浅色、深色和跟随系统，首次跟随系统。主题偏好持久化到 `raft-lab-theme`；存储被禁用时切换仍然生效。HTML 入口在应用模块加载前恢复主题，ThemeProvider 统一管理 `html.dark` 与 `color-scheme`，Portal 弹窗跟随主题。
- 桌面侧栏在小于 768px 时变为 Sheet 导航；小于 1280px 时业务面板单列。日志表与时间线独立滚动，支持键盘焦点与减少动画偏好。主题切换保留表单、会话、Query 缓存和 SSE 连接。
- 基础组件优先使用 `components/ui` 中的 shadcn 实现；拓扑 SVG 保留业务绘制。新增动态 Tailwind 状态使用完整类名映射，不拼接类名片段。

## 国际化

- 使用 `i18next` / `react-i18next`，三份词典在 `src/i18n/` 中随应用加载。固定文案以英文文本为 key；后端动态描述使用稳定的 `backend.*` key。默认及缺失翻译回退均为英文。
- 顶栏提供 English、简体中文、日本語。首次默认英文，不检测浏览器语言；保存有效选择到 `raft-lab-language`，无效值回退英文，存储不可用时保留内存选择。同步更新 HTML `lang`、标题和 description。
- 组件通过 `useTranslation()` 订阅语言变化。给 `localizedMessage` / `errorMessage` 显式传入当前 `t`，确保 React Compiler 的缓存会随语言变化失效。校验返回 key，在显示时翻译；不要把翻译后的消息存入表单、mutation 或集群 store。
- 动态消息兼容接口中的原始文本，具体字段见[接口文档](../docs/api.md)。语言切换不重建 QueryClient、表单、会话或 EventSource；历史事件也立即重新翻译。KV 内容、版本号、节点和日志索引保持原值。
- 新增文案时同时补齐三份词典；句子使用完整模板和插值。词典测试检查 key 和插值参数一致，后端契约测试检查所有 Go 消息 key 均存在三语翻译。
- `e2e/i18n.spec.ts` 覆盖首次英文、选择恢复、存储失败及三语在 320/768/1440px 下的导航、页面和登录布局；组件测试覆盖动态步骤、失败原因、已有错误、校验与历史事件的切换，以及表单和 SSE 状态保留。

## 状态与通信分工

- **Zustand**：保存 SSE 集群展示快照、连接状态和有界事件历史；应用内统一维护一个 EventSource。不要将集群快照持久化到 localStorage。
- **TanStack Query**：处理登录会话查询及 HTTP 操作状态。SSE 集群快照只由 Zustand 管理，不在两个缓存中重复维护。
- **TanStack Form**：处理登录与 KV 表单的输入、校验和提交协调；密码不进入全局 store 或持久化存储。
- **组件状态**：处理筛选、弹窗和暂停滚动等局部交互。
- **原生 `fetch` / `EventSource`**：与 Go 后端通信。节点状态和权限以服务端为准，前端不自行推断请求已提交或管理员权限。

## 构建、Docker 与 Render

从仓库根目录执行 `VITE_API_BASE_URL= make -C demo build`，使用 Node.js `20.19.2`、pnpm `12.16.1` 与 Go `1.27.3` 构建前端 dist 和无 CGO 后端二进制，Go 可同时提供页面、API 与 SSE；同源部署时删除或清空 `VITE_API_BASE_URL`，包括本地 dotenv 中的配置，无需预先知道公开域名。前端构建执行 frozen install 和 `pnpm build`；只有实际出现 Node 兼容性错误时，再提示更新并同步版本。

也可从仓库根目录执行 `ADMIN_PASSWORD='choose-your-own-password' docker compose -f demo/docker-compose.yml up --build -d`，打开 `http://localhost:8080`。Docker 构建显式清空 `VITE_API_BASE_URL`，前端、API 和 SSE 由同一个非 root Go 进程提供，无需宿主机 Node/Go。真实 dotenv 不进入镜像，管理员密码通过容器运行环境传入；容器重启会清空数据与会话。

原生构建/启动脚本仍保留，Render Blueprint 已移除。Demo CI 自动验证前端、后端和 Docker；原生平台部署仍需手动创建服务并配置环境、静态路由。Docker 端口和 HTTPS 配置见[部署文档](../docs/deployment.md)。测试通过不代表当前线上服务配置。

生产静态文件服务对非 API 页面路径回退到 `index.html`，保证直接访问或刷新 `/about` 等路由正常；未知 API 路径不能返回前端页面。

浏览器二进制只用于测试环境，不包含在运行产物中。管理员密码通过后端运行时环境变量设置，不写入 `VITE_*`、前端代码或构建产物。

## 控制台行为与验证限制

- 应用只维护一个 EventSource，StrictMode 挂载/清理不会残留连接。断线保留快照并提示过期，完整 state 恢复后才显示实时状态；新 clusterId 清理旧事件、请求展示与日志选择。
- 集群角色按节点本地认知显示，允许多个 Leader。HTTP 控制完成后继续等待 SSE 状态确认，不乐观改变角色；reset 有确认弹窗。演示 running/cancelling 时禁用手动操作，保留 reset 入口。
- 正式 Get/Put 需要管理员并经过共识。版本始终保持字符串，长度按 UTF-8 字节校验。读取结果仅通过显式按钮填入版本，状态更新不覆盖草稿。WRITE_UNKNOWN 提供对原请求键重新读取的入口，不自动重写；浏览器丢失 Put 响应也保守报告结果未知。
- 所有人可查看最近 20 条操作及带有“可能滞后”说明的调试副本。日志按全局索引对齐，以 commitIndex/lastApplied 区分阶段；每节点展示最多 100 条，快照只显示边界和覆盖范围。
- 时间线按节点/类型筛选，节点 0 与集群事件分别处理；最多 500 条。暂停只暂停自动滚动，不暂停 SSE 或缓存裁剪。表格窄屏可键盘/触屏滚动。
- 真实 Chromium E2E 直接连接后端，覆盖登录、节点停止与恢复、KV 新建/读取/版本更新/冲突及访客同步；完整 E2E 已覆盖这些流程，生产静态路由回退已在 07.2 实现并通过本地二进制验证；本地打包不再要求容器验收。四个演示已通过真实页面联调，演示执行与 UI 已完成。

当前 Node 20.19.2 可完成构建与测试，但 Vitest 5 的默认失败报告器可能因 `Map.groupBy` 不可用而遮挡原始错误。遇到该实际兼容问题时可先使用 JSON 报告诊断：

```bash
pnpm test:browser --run --browser.headless --reporter=json --outputFile=/tmp/raft-browser-results.json
```

CI 固定使用该 JSON reporter，报告写入 runner 临时目录；文件存在时上传为 `demo-component-results` artifact，保留 7 天。组件测试退出码仍决定步骤是否失败。

未自动升级 Node 或安装浏览器；如失败报告器持续阻塞常规诊断，再更新工具链并同步版本记录。

## 演示操作顺序

1. 启动 Go 后端与 Vite，匿名页面可直接观看；管理员登录后选择“预设演示”入口。
2. 每次运行创建新集群，清空当前 KV、日志和事件，所有访客共享同一次运行。可依次选择选举复制、Leader 故障切换、网络分区和快照追赶。
3. 观察步骤、进度、拓扑、提交/应用索引、日志与时间线。快照流程使用 1 KiB 值分批制造日志，并共用每秒 5 次限流；快照安装必须发生在真实节点上。
4. 运行或清理期间不能手动 Get/Put、启停节点或切换链路；可“取消并恢复”，或通过确认弹窗重置。清理恢复网络和被停止节点，保留已提交数据，然后释放控制权。
5. 管理员注销不会终止演示，访客继续观察；取消/重置仍需要管理员。平台进程退出会取消任务并清空内存数据。

这里的五个节点是一个 Go 进程内的独立 Raft/RSM 实例。双向断链由内存 RPC 矩阵模拟，节点停止不是杀掉独立操作系统进程；这些边界也显示在 About 页面。

## 真实端到端测试

在本目录执行 `pnpm test:e2e`。配置不复用现有服务，独占 `localhost:18080`（Go API）和 `localhost:4173`（Vite），单 worker 串行操作共享集群。不要同时运行另一套 E2E。测试显式注入 `VITE_API_BASE_URL=http://localhost:18080`，浏览器直连该地址；Vite 开发与预览均不提供 API 代理。

每次运行随机生成临时测试密码，只传给测试 worker 与测试后端。测试通过真实登录表单获得 Cookie，不保存 storageState；trace、截图和视频均关闭，避免凭据写入报告。`test-results/` 和浏览器报告已忽略。后端与 Vite 都由 Playwright 管理，收到 SIGTERM 后退出。

两个独立 browser context 覆盖管理员/访客共享结果、匿名管理接口拒绝、KV 创建/Get/版本冲突、节点停止/恢复、SSE 真实断线重连、跨 clusterId 清理、注销、四个演示的实际完成以及故障阶段取消。Chromium 离线开关不保证关闭既有 SSE socket，测试通过集群重置关闭旧流，再在离线期间阻断重连。等待均观察 UI 或真实后端状态并设截止时间。

## 独立静态部署

前端可独立发布为 Render Static Site，构建命令 `bash demo/scripts/render-build.sh frontend`（仓库根目录），发布目录 `demo/frontend/dist`。它不调用 Go，也不需要管理员密码。构建时设置 `VITE_API_BASE_URL=https://实际后端域名`，后端选择是否用 `PUBLIC_ORIGIN` 限制来源，并配置 Cookie 策略，不需要 `/api` rewrite。具体配置见[分离部署](../docs/split-deployment.md)。

`pnpm test:e2e:split` 复用真实流程用例；前端改为 localhost:4173 的已构建静态预览，后端仍为 localhost:18080 且不提供页面。预览仅重写 /about，缺失 assets 返回 404，与当前静态托管规则一致。不能与普通 E2E 同时运行，也不要在 E2E 进行时修改前端文件或启动另一套构建。

## 同源部署验证

在本目录执行 `pnpm test:e2e:same-origin`。测试显式清空构建时 `VITE_API_BASE_URL`，使用真实 Go 服务同时提供前端 dist、HTTP API 与 SSE；覆盖匿名连接、登录、刷新后的会话、KV 写入读取和请求目标 origin。与其他 E2E 串行运行。

`make -C demo dev` 在变量缺失时仍自动注入本地后端地址，维持双端口开发。直接启动 Vite 且配置为空时只会请求 Vite 所在 origin；Vite 不代理 API，双端口开发应填写后端地址。
