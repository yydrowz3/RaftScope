# 部署与运维

交付采用原生 Go 单服务和内存数据，配置位于根目录 [render.yaml](../../render.yaml)。本次只完成本地验收与部署准备；以下平台操作留给用户后续执行，未创建服务、推送代码或进行线上验证。Docker 和 CI 工作流已按要求取消。

也可使用[前后端分离部署](./split-deployment.md)，分别创建 API Web Service 与前端 Static Site；模板见[render.split.yaml](../../render.split.yaml)。下文单服务模式继续保留。

## 本地先验收

在仓库根目录执行；工具版本与通过记录见[验收清单](./acceptance.md)。

```bash
cp -n demo/frontend/.env.example demo/frontend/.env
make -C demo test
VITE_API_BASE_URL= make -C demo render-build
make -C demo smoke
make -C demo validate-render
```

普通本地交互启动、密码输入与端口见[工程 README](../README.md#统一本地命令)。生产启动脚本允许 PUBLIC_ORIGIN 缺失或为空，非空时要求 HTTPS；本地 HTTP 开发使用普通二进制或 `make dev`。

`render-build.sh` 检查 Node 20.19.2、pnpm 12.16.1，并通过 `GOTOOLCHAIN=go1.27.3` 选择构建工具链，再调用 Make 生成二进制与静态文件。Render 的平台 Go 版本会变化，所以应用构建使用 Go 自身的工具链选择机制；缺少该工具链时 Go 可能需要联网下载。[Render 语言版本说明](https://render.com/docs/language-support)、[Go 工具链选择](https://go.dev/doc/toolchain)

Blueprint 设置 `NODE_VERSION=20.19.2`。新 Render 构建环境若 Node 不匹配，脚本在 `demo/.cache/render-tools/` 安装项目专用的固定 Node / pnpm；pnpm 缺失或不匹配时也在该目录准备。该缓存被忽略，不改变本地全局工具。当前环境版本已匹配，本次验证未执行新平台安装分支。Render 原生环境提供 Node、npm、Make 等工具，实际平台首次构建仍需检查日志。[原生运行环境](https://render.com/docs/native-runtimes)

## 配置与运行时变量

| 项目 | 当前配置 / 用法 |
|---|---|
| 服务 | 一个 `web`，`runtime: go`，`plan: free`，`numInstances: 1`；无磁盘、无自动扩容 |
| 构建 | 从仓库根目录执行 `bash demo/scripts/render-build.sh`；不要设置 rootDir 为 backend |
| 启动 | `bash demo/scripts/render-start.sh`，脚本切换到 demo，再 exec 唯一 Go 进程 |
| 自动部署 | `autoDeployTrigger: off`，后续由用户手动触发部署 |
| 健康 | `/healthz`，失去多数派仍返回 200 |
| `PORT` | Blueprint 为 `10000`，监听 `0.0.0.0:$PORT` |
| `STATIC_DIR` | `./build/web`，相对启动脚本选定的 demo 工作目录 |
| `ADMIN_PASSWORD` | `sync: false`，创建服务时手工输入；没有默认值，不生成到前端 |
| `PUBLIC_ORIGIN` | 默认未配置，允许所有来源；可选设置为前端 `https://域名` 以限制来源，无尾斜线；不从 RENDER_EXTERNAL_URL 补值 |
| `VITE_API_BASE_URL` | 前端构建时可选；未设置、空字符串或纯空白使用同源 `/api/...`，一体部署删除或清空（包括 dotenv 中的值）；分离部署填写实际后端 origin，无 `/api`，修改后重新构建 |
| `SESSION_SAME_SITE` | 默认 strict；跨站 HTTPS 部署使用 none，要求 Secure Cookie，非空 PUBLIC_ORIGIN 必须为 HTTPS |
| Cookie | 生产启动脚本强制 `ALLOW_INSECURE_HTTP=false`；Secure / HttpOnly，SameSite 由 SESSION_SAME_SITE 选择，8 小时绝对期限 |
| `TRUSTED_PROXY_CIDRS` | 默认空，忽略客户端转发 IP 头；只有确认实际代理网段后才显式配置 |

Render 提供的 HTTPS `RENDER_EXTERNAL_URL` 不再自动作为前端地址。PUBLIC_ORIGIN 未设置或为空时开放来源；设置时按前端实际 origin 精确匹配。已有实际 `.env` 保留原值，需删除或清空旧值才能启用开放模式。不要用任意请求的转发头推断公开地址。[平台环境变量](https://render.com/docs/environment-variables)

未配置可信代理网段时，代理后的用户可能共享同一个登录限速 IP：每分钟最多 5 次登录尝试。不得为绕过限制而盲目信任所有地址。密码或 Cookie 不写入源码、`VITE_*`、日志或截图。

## 用户后续创建 Blueprint

1. 用户将已验收提交推送到自己的 Git 仓库，授权 Render 读取该仓库。
2. 在 Render 新建 Blueprint，选择仓库与分支，确认使用根目录 `render.yaml`。
3. 检查单个免费 Go 服务和构建/启动命令，在提示处手动填写 `ADMIN_PASSWORD`，并删除或清空前端构建环境和 dotenv 中的 `VITE_API_BASE_URL`，使用同源 `/api`；无需提前把密钥写入仓库。
4. 确认创建会触发平台构建与部署。等待实际构建与健康检查通过，再打开 HTTPS 地址。
5. 匿名检查控制台与 `/about`，管理员登录后尝试 Put / Get，再开一个独立访客窗口观看共享结果。

配置字段与 `sync: false` 的交互以[Render Blueprint 官方说明](https://render.com/docs/blueprint-spec)为准。后续新增 secret 或更改已有 secret 时，在服务环境变量设置中手工更新；现有 Blueprint 同步不会重新提示该 secret。

## 冷启动、重新部署与数据

免费服务空闲 15 分钟可能休眠，再次访问通常需要约一分钟恢复；平台冷启动时会显示加载页。免费实例使用临时文件系统，重新部署、重启或休眠会失去本地文件。[免费服务边界](https://render.com/docs/free)

本应用即使没有文件系统变化也只使用内存：每次进程重建都会生成新的 clusterId，清空 KV、日志、历史和会话。浏览器按 clusterId 清理旧视图并重连；这与保留内存 Storage 的“节点模拟重启”不同。不要将 SSE 心跳当作平台永不休眠的保证。

手动发布时，在服务 Deploys 页面选择 Manual Deploy，部署最新提交或指定 SHA；构建缓存异常时可选择清除缓存后部署。环境变量更新后按平台要求重新部署；单纯重启可能沿用当前部署的配置。配置默认关闭自动部署，不依赖 CI。[手动部署与重启](https://render.com/docs/deploys)

回退时，在 Deploys 中选择仍保留产物的成功部署并执行 Rollback；没有可用产物时，可手动构建已知良好提交。免费服务的可回退历史有限。回退同样创建新进程，不能恢复本应用的 KV 或会话；同时核对当前环境变量是否适合该版本。[版本回退](https://render.com/docs/rollbacks)、[免费服务的回退限制](https://render.com/docs/free)

## 日志排查

| 现象 | 检查方向 |
|---|---|
| 构建失败 | 查看日志中实际 Node / pnpm / Go 版本、工具下载和 frozen lockfile 结果；不通过跳过类型或测试来发布 |
| 进程立即退出 | 确认 STATIC_DIR 中有 index.html、PORT 为 1–65535，生产 PUBLIC_ORIGIN 如非空须为 HTTPS 且无路径 |
| `/healthz` 正常但 KV 超时 | 查看节点与双向网络，是否失去多数派；正常健康检查不代表可提交 |
| 管理操作 401 | 核对 HTTPS Cookie、会话是否因重启失效、PUBLIC_ORIGIN 如已配置，是否与前端 origin 一致；跨站部署检查 SESSION_SAME_SITE=none 和浏览器第三方 Cookie 策略 |
| CORS / 无法连接 | 核对构建时 VITE_API_BASE_URL 和后端 PUBLIC_ORIGIN，二者分别是后端与前端地址，且都包含正确端口 |
| 503 ADMIN_UNAVAILABLE | 在运行时设置管理员密码后重新部署 |
| 429 | 按错误码检查登录次数、KV 5/s/突发 10、16 在途或 20 SSE 上限；关闭多余页面并等待预算恢复 |
| 演示中 SCENARIO_BUSY | 等待完成，或管理员取消并恢复；重置需确认且会清空共享数据 |
| WRITE_UNKNOWN | 写入可能已执行，正式 Get 核对值与版本，不直接重写 |
| SSE 中断 | 等待自动重连后的完整状态；检查平台冷启动与服务日志，过期视图不代表最新状态 |

stdout 为结构化 JSON，按 requestId、clusterId、route、code、status 和 durationMs 关联请求；正常 SIGTERM 有 `shutdown complete` 及归零的任务计数。日志不包含密码、Cookie 或完整 KV 值。共享数据公开，正式 Get/Put 仍需管理员，容量、期限和错误语义见[API](./api.md)。

## 配置验证的边界

`make validate-render` 下载 Render 官方 JSON Schema，使用 Ajv（2020-12）和 ajv-formats 检查单服务及分离部署模板 YAML 的结构、类型与约束，并输出 schema SHA-256。它还需要网络访问和临时 pnpm 工具缓存，不需要 Render 账号。

本地构建、生产启动命令、HTTPS Origin / Cookie 和真实进程冒烟均已验证。JSON Schema 通过不代表账号权限、区域容量、平台工具下载或线上运行已验证；这些属于用户实际创建服务后的检查，本次交付不包含线上结果。

## 五节点版本升级

本版本在一个后端进程内运行五个节点（0–4），网络矩阵为 5×5，多数派为 3。前后端必须一起构建并升级；旧三节点前端不兼容新版状态。分离部署时将两项部署作为同一次升级完成。后端重启创建新的集群并清空内存数据与会话，无需存储迁移；不提供节点数启动参数。
