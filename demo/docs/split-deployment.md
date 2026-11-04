# 前后端分离部署到 Render

可以分别创建一个后端 Go Web Service 和一个前端 Static Site。后端仍是一个进程、三个 Raft 节点；前端由 Render CDN 提供，发布或重建前端不需要重启后端集群。原有单服务 [render.yaml](../../render.yaml) 继续可用；两服务模板为 [render.split.yaml](../../render.split.yaml)。本次交付配置、独立构建及本地验证，未创建线上服务。

## 请求与登录路径

```mermaid
flowchart LR
    B[浏览器：前端域名] -->|页面 / assets| F[Render Static Site]
    B -->|同源 /api + Cookie| F
    F -->|rewrite 转发请求 / SSE| A[Render Go API]
    A --> K[三节点 Raft / RSM / KV]
```

前端代码继续请求相对 `/api`。静态站点将该路径重写到后端的公开 HTTPS 地址，转发请求方法、查询、正文、Cookie 和 SSE；浏览器地址保持前端域名。Render 的重写规则支持完整公开 URL 作为目的地址；API 规则需要放在页面规则前面。[Render 重写规则](https://render.com/docs/redirects-rewrites)

这样保留现有 host-only、HttpOnly、Secure、SameSite=Strict 会话 Cookie：浏览器在前端域名接收并发送 Cookie，后端验证 Origin 为该前端地址。没有把会话 token 放到 localStorage、URL 或前端构建变量中，也没有开放任意来源的 CORS。

两个不同的默认 `*.onrender.com` 主机属于不同站点，不能直接依赖 Strict Cookie 做跨站 fetch；`onrender.com` 位于公共后缀列表。使用 `/api` 同源转发可避免第三方 Cookie 政策成为这条登录路径的依赖。[公共后缀列表](https://publicsuffix.org/list/public_suffix_list.dat)、[Cookie SameSite 规则](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie)

无需配置 VITE_API_URL。`DEMO_API_TARGET` 只供本地 Vite 开发/预览代理使用，设置它不会修改 Render 静态站点的路由；线上代理地址由站点的 rewrite 规则决定。

## 两个服务的配置

所有路径以仓库根目录为基准；两个服务都连接同一个仓库，但各自独立构建。

| 配置 | 后端 Web Service | 前端 Static Site |
|---|---|---|
| runtime | Go，free，单实例 | static，使用 CDN |
| 构建命令 | `bash demo/scripts/render-build.sh backend` | `bash demo/scripts/render-build.sh frontend` |
| 启动命令 | `bash demo/scripts/render-start.sh api` | 无常驻应用启动命令 |
| 发布目录 | 无静态发布目录 | `demo/frontend/dist` |
| 健康检查 | `/healthz` | 由静态站点托管 |
| 工具 | Go 1.27.3，不调用 Node/npm/pnpm | Node 20.19.2、pnpm 12.16.1，不调用 Go |
| 自动部署 | 关闭 | 关闭 |

后端变量：

- `PORT=10000`、`GOTOOLCHAIN=go1.27.3`。
- `ADMIN_PASSWORD`：仅后端运行时 secret，手工输入，无默认值。
- `PUBLIC_ORIGIN=https://实际前端域名`：必填，无尾斜线或路径。api 启动模式不会将后端外部 URL 当作前端地址。
- `ALLOW_INSECURE_HTTP=false`：生产启动脚本强制 Secure Cookie。
- 不需要 STATIC_DIR；api 模式会将它清空，即使环境中残留目录也不会提供页面或资源。

前端变量只有 `NODE_VERSION=20.19.2`、`SKIP_INSTALL_DEPS=true`；构建脚本按固定版本安装前端依赖，不需要管理员密码、Go 或后端源码构建。Static Site 的托管方式见[官方说明](https://render.com/docs/static-sites)。

## 首次部署顺序

以下由用户后续在 Render 操作，本次未实际执行。

1. 创建后端 Web Service，使用上表的后端构建/启动命令与运行时变量。若还不知道前端地址，可先使用模板中的保留 `example.invalid` 地址启动健康检查；在第 4 步替换前不能登录管理。复制 Render 实际分配的后端 HTTPS URL，不从服务名称猜测 URL。
2. 创建前端 Static Site，使用上表的前端构建命令、发布目录和变量。复制实际前端 HTTPS URL。
3. 在前端 Redirects/Rewrites 中按顺序设置下表规则；在 Headers 中为 `/api/*` 设置 `Cache-Control: no-store`。
4. 将后端 PUBLIC_ORIGIN 改为第 2 步的实际前端 origin，然后重新部署后端。此时进程重建会清空原有集群数据和会话。
5. 打开前端地址，匿名确认实时状态，再管理员登录、Put/Get、注销；另开独立访客窗口验证共享结果。

| 类型 | Source | Destination |
|---|---|---|
| rewrite | `/api/*` | `https://实际后端域名/api/*` |
| rewrite | `/api` | `https://实际后端域名/api` |
| rewrite | `/about` | `/index.html` |

只为现有页面 `/about` 添加页面回退，静态根路径自带首页；缺失 assets 和未知 API 保持 404。新增客户端路由时再为它增加规则。保留 API 路径、通配符以及查询参数，不能使用 redirect 代替 rewrite，否则浏览器会跳转到后端域名。

如果用 Blueprint 管理两个已确定地址的服务，先将 `render.split.yaml` 中一个前端 origin 和两个后端 destination 的 `replace-*.example.invalid` 替换为实际地址，再使用该 Blueprint 文件。模板保留域名只是配置占位符，schema 通过并不表示占位地址可以访问。Render 不支持在路由 destination 中插值环境变量。[Blueprint 字段及插值限制](https://render.com/docs/blueprint-spec)

服务重命名、域名变化或自定义域名接入后，同步修改后端 PUBLIC_ORIGIN 和前端两条 API rewrite；密码仍只在后端。前后端更新可以分别手动发布，后端重建的数据丢失、冷启动和回退语义见[部署运维](./deployment.md)。

## 本地复现与验收

```bash
make -C demo build-backend
make -C demo build-frontend
make -C demo test-e2e-split
make -C demo validate-render
```

`test-e2e-split` 自动启动真实 Go API（127.0.0.1:18080，STATIC_DIR 为空）及独立的已构建前端（localhost:4173），在本地预览中模拟上述 API 转发和 /about 重写。该预览仅用于测试，不作为 Render 前端的生产运行进程。测试密码随机生成，不保留会话文件、截图、视频或 trace。

验证覆盖：后端页面/资源 404、前端真实 assets 和 /about、缺失资源/未知 API 404、Cookie 归属前端 localhost、管理员/访客两个独立 context、KV 新建/读取/冲突、节点停止恢复、四个演示及故障阶段取消、SSE 首帧/实时更新/重置后重连和注销。

本地验证已经覆盖请求方法、正文/查询、Cookie 和流式 SSE 的代理路径；Render CDN 的实际转发、缓存和流刷新仍需首次上线时核对，不能把本地 Vite preview 等同平台网络验收。前端可静态访问不代表后端已冷启动完成，SSE 中断仍按已有逻辑重连。
