# 05 可视化控制台

> 部署历史说明：文中的 Blueprint、API rewrite 和后端地址必填规则属于当时方案，当前已由可选 API base 的同源/直连模式替代；Render Blueprint 已移除。当前操作以[API 文档](../api.md#前端请求地址与凭据)及[部署指南](../deployment.md)为准，历史步骤与测试结果保留。

> 历史计划：其中三节点范围已由默认五节点方案替代；当前实现见[架构说明](../architecture.md)，五节点验证结果见[验收记录](../acceptance.md)。原始计划与步骤记录保留。

前置：[04](./04-api-auth-observe.md) 完成。阅读 [每步提交约定](./README.md)。本计划 5 步，每步验收后立即单独提交。

目标：沿用已安装的前端体系实现真实数据控制台，不重新搭建工程或增加另一套 UI、路由或状态框架。

所有步骤使用当前 Node 和现有浏览器。前端检查在 `demo/frontend` 执行 `pnpm build` 及本步相关的 `pnpm test:browser --run --browser.headless`；前置步骤 00.2 已保证浏览器配置可用。测试关注用户行为，浏览器 mock 用于可控错误和边界场景，真实后端跨进程验证在 07.1 完成。

## 05.1 控制台布局与管理员会话

- 用中文深色控制台替换示例主页，根布局启用现有 `.dark` 变量；保留既有 Query Provider 与文件路由模式。
- `/` 为控制台，`/about` 改为项目架构和演示边界说明；浏览器刷新路由的生产服务处理在 07.2 实现。
- 顶部显示连接状态、管理员/只读身份、数据公开及平台重启重置提示。
- TanStack Query 查询会话，TanStack Form 实现登录弹窗，使用原生 fetch 与同源 Cookie；注销或 401 后更新会话，密码提交后不保留在全局状态。
- 访客看到禁用的管理控件及权限说明，不能仅依靠界面隐藏保证鉴权。

验收：布局、窄屏、键盘登录、错误密码、无管理员配置、会话失效与注销测试；构建和相关浏览器测试通过。

提交标题：

```text
✨ feat(frontend): add the console shell and admin session UI
```

## 05.2 SSE 状态与重连

- 建立 `api/` HTTP 封装和共享错误模型，在 Zustand 中保存 clusterId、集群快照、事件、连接状态。
- 应用生命周期只创建一个 EventSource，React StrictMode 的挂载/清理不会泄漏连接；卸载时关闭。
- 处理 state/event/reset；clusterId 变化时清空旧事件、请求展示和选中日志，使用新状态重建。
- 断开时保留旧视图并标记过期，重连后用服务端完整状态替换；对重复事件按集群 ID 与序号去重。
- 事件缓存上限 500；合理使用 selector 与稳定引用，不让表单被每 200 毫秒更新重置。不使用 localStorage persist 集群数据。

验收：首次连接、重复事件、断开重连、StrictMode 清理、reset 与缓存上限；mock 事件更新能驱动多个面板且不重置表单。

提交标题：

```text
✨ feat(frontend): synchronize cluster state over SSE
```

## 05.3 集群视图与控制

- 使用 SVG 展示三个节点及双向连线，角色颜色之外同时显示文字，断开、停止、过期状态可区分。
- 展示每节点 term、commitIndex、lastApplied、快照边界与状态字节数；允许多个自认为 Leader 的节点同时显示。
- 管理员通过 Query mutation 执行 start/stop、链路切换、恢复全部连通和 reset；操作结果等待后端状态确认，不乐观修改算法角色。
- 重置需要确认，进行中的操作显示状态；访客无法发起控制请求。演示互斥状态预留由 SSE scenario 决定。

验收：节点状态映射、分区、多 Leader、只读行为、控制失败与 reset 确认；前端相关测试通过，并连接实际后端手动验证停止与恢复。

提交标题：

```text
✨ feat(frontend): visualize and control the Raft cluster
```

## 05.4 KV 表单与请求结果

- TanStack Form 实现 Get/Put，版本保持十进制字符串；输入长度按 UTF-8 字节校验，与后端边界一致。
- TanStack Query 管理请求状态，正式请求走已有管理员 API；更新后可用最新读取结果填写版本，但不能静默覆盖用户正在编辑的表单。
- 分别展示成功、无键、版本冲突、结果未知、超时、限流与容量不足；结果未知明确提供重新读取核对的入口，不自动无限重写。
- 管理员和访客均可查看 SSE 提供的最近操作摘要与耗时，访客不能发起正式 Get 或 Put。
- 浏览器中只展示调试副本时标明可能滞后，不将其当作一致性读取结果。

验收：新建、条件更新、冲突、版本字符串边界、中文长度、未知结果、401 与访客只读；构建与相关测试通过。

提交标题：

```text
✨ feat(frontend): add versioned KV forms and operation results
```

## 05.5 日志与时间线

- 按节点与全局索引对齐日志，区分未提交、已提交、已应用，快照范围使用边界标记而不是伪造已被压缩的日志内容。
- 时间线支持节点/类型过滤和暂停自动滚动；暂停滚动不暂停连接或缓存裁剪。
- 最近 100 条日志与 500 条事件达到边界时提示截断；集群切换清理过期选择状态。
- 完成窄屏布局、可访问名称、焦点状态和动画降级；动画仅依据已收到的真实状态。
- 更新前端 README，明确已完成面板与尚未完成的演示流程，不把 mock 当作生产数据源。

验收：日志提交/应用边界、快照、事件过滤与裁剪、暂停滚动及 reset；执行前端构建与全部已有浏览器测试。

提交标题：

```text
✨ feat(frontend): display replicated logs and event history
```

完成后进入 [06 演示流程](./06-scenarios.md)。
