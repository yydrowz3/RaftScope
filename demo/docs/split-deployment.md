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

在仓库根目录执行：

```bash
bash demo/scripts/render-build.sh backend
VITE_API_BASE_URL=https://实际后端域名 bash demo/scripts/render-build.sh frontend
```

后端使用 `bash demo/scripts/render-start.sh api` 启动，健康检查 `/healthz`；api 模式允许 PUBLIC_ORIGIN 缺失或为空，非空时须为 HTTPS；它不会从 RENDER_EXTERNAL_URL 补值，始终强制 Secure Cookie，清空 STATIC_DIR，不提供页面与资源。前端发布目录为 `demo/frontend/dist`，构建不需要 Go 或管理员密码。构建工具版本检查仍由脚本负责。

先取得后端的实际公开地址，再以该地址构建前端；后端 PUBLIC_ORIGIN 默认留空以允许所有来源，也可取得前端地址后配置为该前端 origin 来限制来源。独立站点同时配置 SESSION_SAME_SITE=none。静态托管只需让 `/about` 回退到 `/index.html`，缺失 assets 返回 404；删除旧 `/api` rewrite。已有部署迁移后，用户需要重新登录以获得后端主机的 Cookie。

域名变化时更新前端 VITE_API_BASE_URL；若已配置后端 PUBLIC_ORIGIN，也同步更新，重新构建前端并重启后端。前后端契约发生变化时协调发布。Go 一体部署仍受支持，此时删除或清空构建环境和 dotenv 中的 VITE_API_BASE_URL，前端使用同源 `/api/...`，无需绑定公开域名。

## 本地验证

```bash
cp -n demo/frontend/.env.example demo/frontend/.env
make -C demo test-e2e
make -C demo test-e2e-split
```

两套测试串行运行，各自管理真实 Go API（localhost:18080）与前端（localhost:4173），均不使用 API 代理。普通 E2E 使用开发前端，split E2E 使用已构建静态产物；测试显式注入后端地址，不依赖开发者的本地 dotenv。预览只处理 /about 页面回退，不作为生产服务器。

验证包括浏览器 HTTP/SSE 的实际目标 origin、登录和刷新后的会话、注销、匿名观察、KV 操作、节点控制、四个演示与取消、SSE 重连、静态 assets 与错误路径。测试密码随机生成，不保存会话文件、截图、视频或 trace。None/Secure Cookie 属性与配置约束由后端测试覆盖；本地 HTTP E2E 不等同于独立 HTTPS 站点或实际浏览器第三方 Cookie 策略验收。
