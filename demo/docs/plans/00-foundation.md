# 00 工程基线与接口约定

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：阅读 [执行约定](./README.md) 与 [总计划](../implementation-plan.md)。本计划包含 3 个步骤，每步验收后立即单独提交。

目标：保存已有工作，验证当前工具链，固定后续后端与前端共同使用的契约。当前只有前端脚手架，后端目录为空。

## 00.1 保存现有工程和计划基线

改动范围：当前 `demo/` 下的前端源码、配置、锁文件、README、总计划、全部子计划，以及 `docs/commit-conventions.md`。

- 逐项审查未跟踪文件，把现有用户工作作为基线纳入 Git，不改写课程代码。
- 完善演示工程忽略规则，排除 node_modules、dist、日志、浏览器报告、临时构建和真实环境变量文件；需要示例变量时仅跟踪不含密钥的示例。
- 检查空后端目录尚无代码，不为占位引入无意义实现。
- 仅暂存上述已核实的源文件、配置和文档；不提交缓存、浏览器二进制或凭据。

验收：`git status --short` 和暂存清单吻合；文档相对链接有效；`git diff --cached --check` 通过；暂存区无 `src/` 改动。该步骤仅保存既有状态，功能构建在 00.2 验证。

提交标题：

```text
📦 build(demo): capture the initial demo baseline
```

## 00.2 统一前端测试入口和工具版本记录

- 保留 Node `20.19.2` 与已安装的 Playwright / Chromium，在 `packageManager` 中固定当前 pnpm `12.16.1`。
- 保留现有 React、Router、Query、Tailwind 与 Compiler 配置，不替换脚手架和组件体系。
- 让 `vitest.browser.config.ts` 复用 Vite 基础插件与别名，明确 Chromium 实例；`pnpm test` 和 `pnpm test:browser` 不再指向配置不一致的环境。
- 使用已安装的 vitest-browser-react 添加一个真实的基础页面导航测试，验证 `/`、`/about` 以及 Query 根布局；不以无测试成功代替。
- 同步前端 README 的命令说明；不要因为依赖引擎声明预先升级 Node。

验收：在 `demo/frontend` 执行 `pnpm install --frozen-lockfile`、`pnpm build`、`pnpm test:browser --run --browser.headless`；针对本步修改运行检查而不批量格式化用户源码。若出现实际 Node 兼容错误，报告失败命令和原始错误，提示更新，先不标记完成。

提交标题：

```text
🔧 chore(frontend): align browser tests and toolchain metadata
```

## 00.3 建立独立后端与接口契约

- 初始化 `demo/backend` 模块 `kvserver-demo`，使用 Go 标准库 HTTP；建立启动入口、配置解析、监听地址和独立于集群的 `/healthz`。默认监听 `0.0.0.0:8080`，Render 使用 `PORT`。
- 定义后端内部的 Peer、Storage、ApplyMsg、StateMachine、只读节点状态等最小接口，避免各包交叉依赖课程类型。Storage 成对保存 Raft 状态和快照；Peer 调用必须可取消。
- 创建 `demo/docs/api.md`，固定总计划已有的路由、请求/响应 DTO、状态码和 SSE 事件；前端建立对应类型，暂不实现业务请求。
- 状态契约含 `clusterId`、`nodes`、`network`、`recentOperations`、`scenario`。节点含本地角色、term、日志范围、commitIndex、lastApplied、快照边界、状态字节数、日志摘要与 KV 副本。事件含序号、时间、节点、类型、摘要；SSE 使用 `state`、`event`、`reset` 三种命名事件。
- 错误体为 `{code,message}`；固定 `UNAUTHORIZED`、`ADMIN_UNAVAILABLE`、`NO_KEY`、`VERSION_CONFLICT`、`WRONG_LEADER`、`TIMEOUT`、`WRITE_UNKNOWN`、`CAPACITY_EXCEEDED`、`RATE_LIMITED`、`SCENARIO_BUSY`、`INVALID_ARGUMENT`。版本号用十进制字符串传输。
- 定义 HTTP 结果：成功 `200`；无键 `404`；版本冲突及演示互斥 `409`；输入错误 `400`；未授权 `401`；管理员未配置 `503`；容量/限速 `429`；超时 `504`；写入结果未知 `504 + WRITE_UNKNOWN`。SSE 心跳仅注释，不改变集群状态。

验收：在 `demo/backend` 执行 `go test ./...` 与 `go vet ./...`，覆盖健康检查及 `PORT` 解析；前端 `pnpm build` 通过；前后端 DTO 与文档一致，不需要运行尚未实现的集群。

提交标题：

```text
✨ feat(bootstrap): add the backend scaffold and API contracts
```

完成后进入 [01 存储与网络](./01-storage-transport.md)。
