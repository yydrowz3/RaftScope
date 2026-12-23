# 前后端分离部署

前端静态站点与 Go API 可以分别部署。浏览器通过前端构建时的 `VITE_API_BASE_URL` 直接请求后端 HTTP 与 SSE，不需要静态站点的 `/api` rewrite。后端仍为单进程、五个 Raft 节点，内存数据和会话会在进程重启后清空。

## 请求与登录路径

```mermaid
flowchart LR
    B[浏览器] -->|页面 / assets| F[前端静态站点]
    B -->|HTTP / SSE + Cookie| A[Go API]
    A --> K[五节点 Raft / RSM / KV]
```

前端 `.env` 示例：

```dotenv
VITE_API_BASE_URL=https://api.example.com
```

分离部署且无同源 API 转发时必须配置该值；未设置、空字符串或纯空白时使用当前页面 origin 的 `/api/...`。非空值只能为 http(s) origin，不包含 `/api`、路径、查询、片段或用户凭据；末尾 `/` 会移除。Vite 的进程环境变量优先于 dotenv 文件，支持 `.env.local` 与对应 mode 文件。生产变量在构建时写入静态产物，修改后需要重新构建，不能仅修改后端运行时变量。

后端运行时配置：

```dotenv
PUBLIC_ORIGIN=https://console.example.com
ADMIN_PASSWORD=在后端设置实际密码
ALLOW_INSECURE_HTTP=false
SESSION_SAME_SITE=strict
STATIC_DIR=
```

`PUBLIC_ORIGIN` 是前端 origin，包含协议和必要端口，不带路径或尾斜线；`VITE_API_BASE_URL` 是后端 origin。PUBLIC_ORIGIN 可省略或清空来允许所有前端来源（包括 null 和无 Origin 请求）；显式设置后，CORS 以及登录和变更接口仅允许该前端。CORS 回显允许的非空 Origin 并支持凭据、JSON 和 SSE 重连的 Last-Event-ID，合法预检无需登录。管理员密码、会话和限流在两种模式下均生效。已有实际 `.env` 不会自动清空，需删除或清空旧值才能启用开放模式。Cookie 属于后端主机，保留 HttpOnly、Secure 与 8 小时绝对有效期。

同协议、同一可注册主域名下的子域名（如 console.example.com 和 api.example.com）可保留 Strict Cookie。若前后端属于不同站点，在后端设置：

```dotenv
SESSION_SAME_SITE=none
ALLOW_INSECURE_HTTP=false
PUBLIC_ORIGIN=https://实际前端域名
```

None 模式要求 Secure Cookie；PUBLIC_ORIGIN 可留空，非空时必须为 HTTPS，非法配置会阻止后端启动；后端公开地址也必须是 HTTPS。浏览器的第三方 Cookie 策略仍可能阻止跨站登录，推荐为前后端配置同一主域名下的 HTTPS 子域名。不要混用 localhost 与 127.0.0.1。Cookie 规则参见 [MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie)。密码只在后端设置。

## 独立构建与上线配置

当前不提供 Render Blueprint；在平台手动创建一个 Go API Web Service 和一个前端 Static Site。两者 Root Directory 均保持仓库根目录。

| 平台字段 | API Web Service | 前端 Static Site |
|---|---|---|
| Build Command | `bash demo/scripts/render-build.sh backend` | `bash demo/scripts/render-build.sh frontend` |
| Start Command | `bash demo/scripts/render-start.sh api` | 静态托管无需启动命令 |
| Publish Directory | 不适用，运行 `demo/build/demo` | `demo/frontend/dist` |
| Health Check Path | `/healthz` | 不适用 |
| 构建环境 | Go 工具链由脚本固定 | `NODE_VERSION=20.19.2`、`VITE_API_BASE_URL=https://实际后端域名` |
| 后端运行环境 | `ADMIN_PASSWORD`，按需设置 `PUBLIC_ORIGIN`、`SESSION_SAME_SITE`，端口使用平台提供值 | 不设置后端密码 |

保持一个后端实例以共享同一内存集群，套餐及自动部署策略在平台自行设置。工具准备规则和后端默认端口见[部署指南](./deployment.md#配置与运行时变量)；这些字段不是仓库已经应用到线上的配置。

如需在本地分别构建，在仓库根目录执行：

```bash
bash demo/scripts/render-build.sh backend
VITE_API_BASE_URL=https://实际后端域名 bash demo/scripts/render-build.sh frontend
```

后端使用 `bash demo/scripts/render-start.sh api` 启动，健康检查 `/healthz`；api 模式允许 PUBLIC_ORIGIN 缺失或为空，非空时须为 HTTPS；它不会从 RENDER_EXTERNAL_URL 补值，始终强制 Secure Cookie，清空 STATIC_DIR，不提供页面与资源。前端发布目录为 `demo/frontend/dist`，构建不需要 Go 或管理员密码。构建工具版本检查仍由脚本负责。

先取得后端的实际公开地址，再以该地址构建前端；后端 PUBLIC_ORIGIN 默认留空以允许所有来源，也可取得前端地址后配置为该前端 origin 来限制来源。独立站点同时配置 SESSION_SAME_SITE=none。在静态站点添加 `/about` → `/index.html` 的页面 rewrite，缺失 assets 返回 404；该直连模式删除旧 `/api` rewrite，API 和 SSE 直接访问后端 origin。已有部署迁移后，用户需要重新登录以获得后端主机的 Cookie。

域名变化时更新前端 VITE_API_BASE_URL；若已配置后端 PUBLIC_ORIGIN，也同步更新，重新构建前端并重启后端。前后端契约发生变化时协调发布。Go 一体部署仍受支持，此时删除或清空构建环境和 dotenv 中的 VITE_API_BASE_URL，前端使用同源 `/api/...`，无需绑定公开域名。

## Render 冷启动与排查

先发布后端，再发布前端。浏览器启动时向 `VITE_API_BASE_URL` 对应的后端发送不带凭据的 `GET /healthz`。跨域读取沿用 `PUBLIC_ORIGIN` 校验，旧版后端缺少该路径的 CORS 响应头。同源反向代理也要转发 `/healthz`，避免将它重写到首页。

前端仅在收到成功响应且 JSON 中的 `status` 为 `ok` 后才查询会话和建立 SSE。首个集群快照通过 SSE 到达。等待 3 秒后显示唤醒提示，单次探测最多 10 秒，失败后依次等待 2、4、8、10 秒，此后每次等待 10 秒。总计 120 秒后停止并显示重试按钮。探测成功后停止轮询，管理操作不会自动重放。进程重建会重置集群数据与登录会话。

对已使用 `demo/backend` 作为 Root Directory、直接构建并运行 `./app` 的服务，先保持现有命令，确认 Health Check Path 为 `/healthz`，记录提交和实例日志。按照 [Render 休眠规则](https://render.com/docs/free)，在 Free 实例停止接收入站流量至少 20 分钟后核实休眠事件。第一轮直接请求 `/healthz`，第二、三轮从前端打开控制台。每轮之间重新等待休眠，记录首次成功耗时、实例启动日志与页面恢复情况。提前访问健康检查会唤醒服务。

若同一提交在唤醒时再次出现 `runner.sh: cd: .../demo/backend: No such file or directory`，并且没有运行到 `./app`，可将 Root Directory 清空，Build Command 改为 `cd demo/backend && go build -tags netgo -ldflags '-s -w' -o ../../app ./cmd/demo`，Start Command 保持 `./app`。重新部署后重复三轮验证。若仍失败，保存部署与实例日志并排查平台运行目录，再评估独立 API 容器。若服务已启动且健康检查成功，优先检查前端请求的目标域名、跨域响应头和事件流。

## 本地验证

```bash
cp -n demo/frontend/.env.example demo/frontend/.env
make -C demo test-e2e
make -C demo test-e2e-split
(cd demo/frontend && pnpm test:e2e:same-origin)
```

三套测试串行运行，不复用已有服务，均不使用 API 代理：

| 测试 | 页面 / API | 构建时配置 |
|---|---|---|
| 普通 E2E | Vite 开发前端 `localhost:4173`，Go API `localhost:18080` | 显式后端 origin |
| split E2E | 已构建静态预览 `localhost:4173`，Go API `localhost:18080` | 显式后端 origin |
| same-origin E2E | Go 在 `localhost:18080` 同时提供页面、HTTP API 和 SSE | 显式空值，覆盖 dotenv |

预览只处理 `/about` 页面回退，不作为生产服务器。`make -C demo test` 只包含普通 E2E，另外两套需单独执行；以上命令是验证入口，不表示本次文档更新重新运行了这些测试。

普通和 split E2E 验证包括浏览器 HTTP/SSE 的实际目标 origin、登录和刷新后的会话、注销、匿名观察、KV 操作、节点控制、四个演示与取消、SSE 重连、静态 assets 与错误路径。测试密码随机生成，不保存会话文件、截图、视频或 trace。同源冒烟另检查 Go 页面、匿名 SSE、同源请求、登录刷新、KV 写入读取和注销。None/Secure Cookie 属性与配置约束由后端测试覆盖；本地 HTTP E2E 不等同于独立 HTTPS 站点或实际浏览器第三方 Cookie 策略验收。
