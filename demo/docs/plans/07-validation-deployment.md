# 07 端到端测试与 Render 交付

前置：[06](./06-scenarios.md) 完成。阅读 [每步提交约定](./README.md)。本计划 4 步，每步验收后立即单独提交。

目标：交付可重复构建、本地验证通过并具备 Render 部署配置的演示项目。交付截至本地验收与部署文档，不创建 Render 服务、不执行线上部署或上线验证，不要求线上 URL、Render 账号或远程流水线执行结果。

## 07.1 完整前后端测试

- 添加开发依赖 `@playwright/test` 与独立配置，复用已安装浏览器；与 Vitest 组件测试区分文件匹配规则，避免互相执行对方用例。
- 测试启动真实 Go 后端与 Vite，通过开发代理访问 API，使用隔离测试密码；报告与 trace 不包含凭据，测试产物被忽略。
- 验证匿名观看、管理员登录/注销、KV 创建/冲突、节点停止/恢复、四个演示、重连及 clusterId 重置。
- 使用两个独立 browser context 验证管理员操作能被匿名访客实时看到，匿名不能调用受保护接口。
- 补充后端最多 20 个 SSE 客户端下的操作与清理测试；用真实连接验证，不把超出限制的连接算成支持人数。

验收：后端 `go test -race ./...`、前端 `pnpm build`、Vitest 浏览器测试、独立 E2E 全部通过。Node 发生实际兼容错误时先报告并提示更新；禁止静默升级、跳过失败或把 engine warning 本身当作运行失败。

提交标题：

```text
✅ test(e2e): verify admin viewer and recovery workflows
```

## 07.2 容器与本地命令

- 创建 `demo/Dockerfile` 和 `.dockerignore`，前端构建使用 Node `20.19.2`、pnpm `12.16.1` 与 frozen lockfile，Go 构建使用执行时当前已验证的 Go 工具链精确版本并在文档记录。
- 使用多阶段构建；最终镜像仅 Go 二进制和前端 dist，以非 root 运行，不包含源码、node_modules、浏览器或管理员密码。Go 使用无 CGO 构建，运行层提供正常启动所需系统文件。
- Go 静态文件服务支持非 API 页面路径回退到 index.html，静态资源缺失返回 404；未知 API 不回退页面，`/healthz` 始终由后端处理。
- 创建 Makefile，提供 dev/test/build/docker：dev 管理前后端进程并在退出时清理，test 包含后端、组件与 E2E，build 输出可运行文件和静态产物。
- Docker 在运行时传入 PORT 和 ADMIN_PASSWORD；验证 SIGTERM、无多数派健康检查和进程重启后新 clusterId。

验收：实际构建并运行容器，测试页面、`/about` 直接访问、登录、KV、SSE、健康检查与停止。若 Docker 不可用，保留本步待验收，在可用环境运行后再标记完成和提交。

提交标题：

```text
📦 build(demo): package the console and backend in one image
```

## 07.3 CI 与 Render Blueprint

- 添加仅对演示、相关文档和构建配置变化触发的 CI；不把原课程所有实验构建混入演示流水线。
- 流水线分后端 race、前端类型/构建、Vitest Chromium、E2E 与 Docker 冒烟检查，缓存键包含锁文件与工具版本。
- CI 复现当前 Node/pnpm；全新 runner 按需安装浏览器与系统依赖，不改变本地安装。实际 Node 不兼容时按用户约定报告，再确定版本变更。
- 仓库根目录创建 `render.yaml`：单个 web、runtime=docker、plan=free、单实例、dockerContext=demo、dockerfilePath=demo/Dockerfile、healthCheckPath=/healthz，不挂磁盘。
- ADMIN_PASSWORD 为手工填写的非同步 secret，无默认值、不生成在前端；设置生产 Cookie 配置与 PORT 监听方式，关闭不必要的自动扩容。
- 使用 Render Blueprint schema 或官方验证工具检查配置；记录实际验证方式，不把 YAML 可解析等同平台配置有效。

验收：在本地实际运行流水线对应检查并通过，工作流语法与 Blueprint 验证通过，即可提交本步骤的 CI 配置。当前不自动 push，远程流水线运行不属于本计划验收条件；记录实际本地结果，不编造远程执行结果，也不因未运行远程 CI 阻塞本步骤完成。

提交标题：

```text
👷 ci(demo): validate builds and configure Render deployment
```

## 07.4 交付文档与本地验收

- 完善 architecture/api/deployment 和两份 README，替换脚手架阶段状态，说明权限、限额、超时未知结果、单进程模拟网络和免费服务重置语义。
- 部署文档提供供用户后续自行使用的仓库接入、Blueprint 创建、管理员密码、日志排查、冷启动、手动部署和版本回退说明；本计划只编写说明，不执行这些线上操作，不要求用户提供 Render 区域或账号。
- 交付检查清单记录实际命令、工具版本和本地测试结果，不包含密钥；明确 Render 上线与线上验证不在当前交付范围。
- 核对 `src/` 未修改、没有课程模块 replace、没有构建产物/凭据进入 Git，全部子计划进度与实现匹配。

验收：检查文档相对链接与命令，并引用此前通过的本地后端、前端、E2E、容器及配置验证记录。本步骤不重复运行未发生变化的全部重型测试；完成本地验收即可完成交付，不把未执行的 Render 上线或远程 CI 列为待完成步骤。

提交标题：

```text
📝 docs(demo): document deployment and local acceptance
```

全部完成后，在索引记录实际本地验收结果与已验证的源码版本，以“可部署交付完成”描述结果，不声称已上线；不自动 push，不执行 Render 上线验证。
