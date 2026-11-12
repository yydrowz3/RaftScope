<a name="readme-top"></a>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/RaftScope.png" alt="Raft Scope" width="200" />
  </a>
</p>


<div align="center">

**直观体验 Raft 如何达成共识、失去领导者并恢复运行。**

[English](./README.md) · **简体中文** · [日本語](./README.ja.md) · [官方网站](https://raftscope.onrender.com) · [反馈](https://github.com/yydrowz3/0.4856/issues) · [API 参考](./demo/docs/api.md) · [部署](./demo/docs/deployment.md)

</div>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/raftscope-banner.png" alt="raft scope" />
  </a>
</p>

<p align="center">

RaftScope 是一个交互式 Raft 与键值控制台，基于本仓库中 MIT 6.5840 分布式系统实验的实现构建。通过实时拓扑、条件写入、复制日志和事件时间线，探索共享的五节点集群。管理员运行实验，匿名访客则实时观察同一个集群。

</p>


<p align="center">
  <a href="https://raftscope.onrender.com">
  <img alt="在线演示徽章" src="https://img.shields.io/badge/Live Demo-Render-000000?logo=render" />
  </a>
</p>


<p align="center">
<img alt="Golang" src="https://img.shields.io/badge/-Go-00ADD8?style=flat-square&logo=go&logoColor=white" />
<img alt="React" src="https://img.shields.io/badge/-React-45b8d8?style=flat-square&logo=react&logoColor=white" />
<img alt="Gin" src="https://img.shields.io/badge/-Gin-008ECF?style=flat-square&logo=gin&logoColor=white" />
<img alt="TypeScript" src="https://img.shields.io/badge/-TypeScript-3178c6?style=flat-square&logo=typescript&logoColor=white" />
<img alt="TailwindCSS" src="https://img.shields.io/badge/-Tailwind CSS-06b6d4?style=flat-square&logo=tailwindcss&logoColor=white" />
<img alt="Node.js" src="https://img.shields.io/badge/-Node.js-5fa04e?style=flat-square&logo=node.js&logoColor=white" />
</p>

<p align="center">
<img alt="Vite" src="https://img.shields.io/badge/-Vite-646CFF?style=flat-square&logo=Vite&logoColor=white" />
<img alt="Oxc" src="https://img.shields.io/badge/-Oxc-00F7F1?style=flat-square&logo=oxc&logoColor=white" />
</p>


## ✨ 功能特色

- **实时拓扑：** 查看节点角色、任期、连通性，以及提交和已应用索引；停止节点并调整网络连接。
- **版本化 KV：** 通过版本检查创建和更新键，并跟踪每次操作从多数派提交到状态机应用的全过程。
- **日志与事件：** 查看各副本的日志、快照边界，以及通过服务器发送事件（SSE）实时推送的时间线。
- **引导式实验：** 在实际集群实现上运行选举与复制、领导者故障转移、网络分区和快照追赶实验。
- **共享观察：** 使用管理员会话进行控制，并通过独立的访客窗口跟踪结果。
- **显示偏好：** 支持英文、简体中文和日文，以及浅色、深色和跟随系统主题。

![架构](./docs/img/architecture.png)

## 👀 快速开始

请使用 Linux 或 WSL，并安装 Bash、GNU Make、Python 3.9+、Go **1.27.3**、Node.js **20.19.2** 和 pnpm **12.16.1**。这些是演示项目文档中指定的工具链版本；课程模块使用独立的 Go 配置。

在仓库根目录运行：

```bash
cp -n demo/backend/.env.example demo/backend/.env
# 编辑 demo/backend/.env 并设置 ADMIN_PASSWORD。
make -C demo dev
```

打开 [http://localhost:5173](http://localhost:5173)，使用配置的密码登录。该命令会根据锁文件安装前端依赖、构建后端，并启动监听 `8080` 端口的 Go API 和监听 `5173` 端口的 Vite。按 Ctrl-C 可停止这两个服务。未设置管理员密码时，访客仍可观察集群，但无法执行管理员操作。

浏览器测试环境配置、环境变量、打包运行方式及所有构建和测试命令，请参阅[演示指南](./demo/README.md)。

## 🛠️ 工作原理

一个 Go 进程承载**五个独立的 Raft/RSM/KV 节点**。每个节点拥有自己的共识状态、状态机和内存存储。支持取消的内存 RPC 网络模拟网络连通性与分区；三个节点构成多数派。

```text
管理员请求 → HTTP API → 领导者发现 → RSM / Raft
                                       ↓
                                  多数派提交
                                       ↓
                                  按序应用 KV 操作

节点状态与事件 → SSE → 所有已连接的控制台
```

保证一致性的 Get 和条件 Put 操作都经过 Raft 日志。界面显示的副本状态可能滞后，发生网络分区时，节点角色反映各节点的本地视角。模拟节点重启会保留节点存储；重置集群或重启进程则会清空集群数据。所有应用数据均对访客可见，因此请使用演示数据。

演示后端是一个独立的 Go 模块。其中的 Raft 与 RSM/KV 算法改编自课程实现，不引入课程的 RPC 或测试基础设施。有关请求流程、快照和生命周期的详细信息，请参阅[架构指南](./demo/docs/architecture.md)。

## 📁 仓库结构

| 路径 | 内容 |
| --- | --- |
| [`demo/`](./demo/) | RaftScope 后端、前端、脚本及详细文档 |
| [`src/`](./src/) | MIT 6.5840 课程实现、配套库及测试 |
| [`docs/`](./docs/) | 实验说明、Raft 笔记、提交规范及 README 图片 |
| [`lectures/`](./lectures/) | 课程笔记与常见问题 |

## ⌨️ 课程背景

课程源码涵盖 MapReduce（[`mr`](./src/mr/)）、版本化键值服务器与锁（[`kvsrv1`](./src/kvsrv1/)）、Raft（[`raft1`](./src/raft1/)）、复制状态机与 KV（[`kvraft1`](./src/kvraft1/)），以及分片 KV（[`shardkv1`](./src/shardkv1/)）。实验说明位于 [`docs/Lab1`](./docs/Lab1/) 至 [`docs/Lab5`](./docs/Lab5/) 目录中。

课程模块声明使用 Go `1.22`。请在 `src/` 目录下运行其 Makefile 目标；例如，也可在仓库根目录执行：

```bash
make -C src raft1
make -C src kvraft1
```

这些目标会构建对应的课程守护进程，并启用竞态检测器运行测试。竞态测试需要 C 编译器。课程测试与演示测试使用各自独立的 Makefile 和 Go 模块。

## 📚 文档

- [演示指南](./demo/README.md)：环境搭建、实验、配置及验证命令。
- [架构](./demo/docs/architecture.md)：共识、快照、可观测性与恢复。
- [HTTP 与 SSE API](./demo/docs/api.md)：权限、版本、限制及错误语义。
- [部署与运维](./demo/docs/deployment.md) / [分离部署](./demo/docs/split-deployment.md)：同源与分离部署、Render 手动配置及运行要求。
- [验收记录](./demo/docs/acceptance.md)：历史验证结果及其中说明的局限。


部分详细实现文档目前仅提供中文版。

普通缺陷请通过 [GitHub Issues](https://github.com/yydrowz3/0.4856/issues) 报告。

疑似安全漏洞请按照 [SECURITY.md](SECURITY.md) 中的说明私下报告。


## 🤝 参与贡献

欢迎各种形式的贡献；如果你有兴趣贡献代码，欢迎查看我们的 GitHub [Issues](https://github.com/yydrowz3/0.4856/issues)。

> \[!TIP]
>
> 我们正在打造一个由技术驱动的论坛，促进知识互动与思想交流，让彼此的启发汇聚为协作创新。
>
> 帮助我们做得更好。欢迎直接向我们提供产品设计反馈，或参与用户体验讨论。
>
> **主要维护者：** [@yydrowz3](https://github.com/yydrowz3)


## ❤️ 赞助

每一份支持都弥足珍贵，你的一次性捐赠也会在我们的支持者星河中闪耀！你如同一颗流星，为我们的旅程带来迅速而明亮的影响。感谢你的信任——你的慷慨如同点点星光，指引我们一步步实现使命。

## 📄 许可证

本项目采用 `MIT License` 许可证，详情请参阅 `LICENSE.md`。

版权所有 © 2026 [RaftScope](https://github.com/yydrowz3/0.4856)。


<div align="right">

[![](https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square)](#readme-top)

</div>
