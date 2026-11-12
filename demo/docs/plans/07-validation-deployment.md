# 07 端到端测试与 Render 交付

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[06](./06-scenarios.md) 完成。阅读 [每步提交约定](./README.md)。本计划 4 步，每步验收后立即单独提交。

范围修订（2026-11-04）：按用户要求取消 Docker 实现、镜像构建和容器验收；保留本地打包、Render 原生 Go 部署配置与交付文档；按本轮用户指示取消 CI 工作流。原容器验收不再作为任何步骤的前置条件。

目标：交付可重复构建、本地验证通过并具备 Render 原生 Go 部署配置的演示项目。交付截至本地验收与部署文档，不创建 Render 服务、不执行线上部署或上线验证，不要求线上 URL、Render 账号或远程流水线执行结果。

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

## 07.2 本地打包与命令

- 前端构建使用 Node `20.19.2`、pnpm `12.16.1` 与 frozen lockfile；后端使用已验证的 Go `1.27.3` 精确版本，在文档记录工具版本。
- Go 使用无 CGO 构建，产物为可运行二进制和前端 dist；不打包源码、node_modules、浏览器或管理员密码。
- Go 静态文件服务支持非 API 页面路径回退到 index.html，静态资源缺失返回 404；未知 API 不回退页面，`/healthz` 始终由后端处理。
- 创建 Makefile，提供 dev/test/build/smoke：dev 管理前后端进程并在退出时清理，test 包含后端、组件与 E2E，build 输出二进制和静态产物，smoke 验证本地打包结果。
- 通过运行时环境变量传入 PORT、STATIC_DIR 和 ADMIN_PASSWORD；验证 SIGTERM、无多数派健康检查、进程重启后新 clusterId 和旧会话失效。

验收：`make -C demo build`、`make -C demo smoke` 和 `make -C demo test` 通过；在真实本地进程中测试页面、`/about` 直接访问、登录、KV、20 条 SSE、健康检查与停止，验证 dev 正常退出和启动失败后的进程清理。不要求容器或 Docker 工具。

提交标题：

```text
📦 build(demo): package the console and backend for local runs
```

## 07.3 Render Blueprint（CI 工作流已取消）

- 按用户要求不实现 CI 工作流；后端、前端、组件、E2E 和本地冒烟通过既有 Make 命令验收。已有测试入口继续保留。
- 仓库根目录创建 `render.yaml`：单个 web、`runtime: go`、`plan: free`、单实例、`healthCheckPath: /healthz`，不挂磁盘；显式声明原生构建与启动命令、STATIC_DIR，不配置容器字段。
- 原生构建需明确提供和校验上述 Node/pnpm/Go 版本，先构建前端，再编译后端；运行时只启动 Go 服务。验证跨语言构建所需工具可用性，不假设原生环境自动包含全部工具。[Render Blueprint 官方字段](https://render.com/docs/blueprint-spec)
- ADMIN_PASSWORD 为手工填写的非同步 secret，无默认值、不生成在前端；设置生产 Cookie 配置与 PORT 监听方式，关闭不必要的自动扩容。
- 使用 Render Blueprint schema 或官方验证工具检查配置；记录实际验证方式，不把 YAML 可解析等同平台配置有效。

验收：本地实际执行原生构建命令、打包冒烟与官方 JSON Schema 校验；复用已通过的本地测试记录。无需创建、验证或运行 CI 工作流。只提交配置和本地证据，不 push、不创建 Render 服务，不把线上结果列为验收条件。

提交标题：

```text
📦 build(demo): configure native Render deployment
```

## 07.4 交付文档与本地验收

- 完善 architecture/api/deployment 和两份 README，替换脚手架阶段状态，说明权限、限额、超时未知结果、单进程模拟网络和免费服务重置语义。
- 部署文档提供供用户后续自行使用的仓库接入、Blueprint 创建、管理员密码、日志排查、冷启动、手动部署和版本回退说明；本计划只编写说明，不执行这些线上操作，不要求用户提供 Render 区域或账号。
- 交付检查清单记录实际命令、工具版本和本地测试结果，不包含密钥；明确 Render 上线与线上验证不在当前交付范围。
- 核对 `src/` 未修改、没有课程模块 replace、没有构建产物/凭据进入 Git，全部子计划进度与实现匹配。

验收：检查文档相对链接与命令，并引用此前通过的本地后端、前端、E2E、本地打包冒烟及配置验证记录。本步骤核对原生部署配置及说明与实际命令一致，不再要求 Docker 验证；不重复运行未发生变化的全部重型测试；完成本地验收即可完成交付，不把未执行的 Render 上线或远程 CI 列为待完成步骤。

提交标题：

```text
📝 docs(demo): document deployment and local acceptance
```

全部完成后，在索引记录实际本地验收结果与已验证的源码版本，以“可部署交付完成”描述结果，不声称已上线；不自动 push，不执行 Render 上线验证。
