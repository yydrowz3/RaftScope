<a name="readme-top"></a>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/RaftScope.png" alt="Raft Scope" width="200" />
  </a>
</p>


<div align="center">

**Watch Raft reach consensus, lose a leader, and recover.**

**English** · [简体中文](./README.zh-CN.md) · [日本語](./README.ja.md) · [Official Site](https://raftscope.onrender.com) · [Feedback](https://github.com/yydrowz3/0.4856/issues) · [API reference](./demo/docs/api.md) · [Deployment](./demo/docs/deployment.md)

</div>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/raftscope-banner.png" alt="raft scope" />
  </a>
</p>

<p align="center">

RaftScope is an interactive Raft and key/value console built from the implementations in this MIT 6.5840 distributed systems lab repository. Explore a shared five-node cluster through live topology, conditional writes, replicated logs, and an event timeline. Administrators run experiments while anonymous visitors watch the same cluster in real time.

</p>


<p align="center">
  <a href="https://raftscope.onrender.com">
  <img alt="live-demo-badge" src="https://img.shields.io/badge/Live Demo-Render-000000?logo=render" />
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


## ✨ Features

- **Live topology:** inspect node roles, terms, connectivity, and commit/applied indexes; stop nodes and change network links.
- **Versioned KV:** create and update keys with version checks, then follow each operation through majority commit and state machine application.
- **Logs and events:** inspect each replica's log, snapshot boundaries, and the timeline streamed over Server-Sent Events (SSE).
- **Guided experiments:** run election and replication, leader failover, network partition, and snapshot catch-up against the actual cluster implementation.
- **Shared observation:** use an administrator session for controls and a separate visitor window to follow the results.
- **Display preferences:** switch between English, Simplified Chinese, and Japanese, with light, dark, and system themes.

![Architecture](./docs/img/architecture.png)

## 👀 Quick start

Use Linux or WSL with Bash, GNU Make, Python 3.9+, Go **1.27.3**, Node.js **20.19.2**, and pnpm **12.16.1**. These are the demo's documented toolchain versions; the course module has its own Go configuration.

Run from the repository root:

```bash
cp -n demo/backend/.env.example demo/backend/.env
# Edit demo/backend/.env and set ADMIN_PASSWORD.
make -C demo dev
```

Open [http://localhost:5173](http://localhost:5173) and sign in with your configured password. The command installs frontend dependencies from the lockfile, builds the backend, and starts both the Go API on port `8080` and Vite on port `5173`. Press Ctrl-C to stop both services. Without an administrator password, visitors can still observe the cluster, but administrator operations are unavailable.

For browser test setup, environment variables, packaged execution, and all build/test commands, see the [demo guide](./demo/README.md).

## 🛠️ How it works

One Go process hosts **five independent Raft/RSM/KV nodes**. Each node owns its consensus state, state machine, and in-memory storage. A cancellable in-memory RPC network simulates connectivity and partitions; a majority is three nodes.

```text
Administrator request → HTTP API → Leader discovery → RSM / Raft
                                                        ↓
                                               Majority commit
                                                        ↓
                                            Ordered KV application

Node state and events → SSE → All connected consoles
```

Both consistent Get and conditional Put operations go through the Raft log. Displayed replica state may lag, and node roles reflect local views during a partition. Simulated node restarts retain node storage; a cluster reset or process restart clears cluster data. All application data is visible to visitors, so use demonstration data.

The demo backend is a separate Go module. Its Raft and RSM/KV algorithms are adapted from the course implementations without importing the course RPC or test infrastructure. See the [architecture guide](./demo/docs/architecture.md) for request flow, snapshots, and lifecycle details.

## 📁 Repository layout

| Path | Contents |
| --- | --- |
| [`demo/`](./demo/) | RaftScope backend, frontend, scripts, and detailed documentation |
| [`src/`](./src/) | MIT 6.5840 course implementations, supporting libraries, and tests |
| [`docs/`](./docs/) | Lab instructions, Raft notes, commit conventions, and README images |
| [`lectures/`](./lectures/) | Lecture notes and FAQs |

## ⌨️ Course background

The course source covers MapReduce ([`mr`](./src/mr/)), a versioned key/value server and lock ([`kvsrv1`](./src/kvsrv1/)), Raft ([`raft1`](./src/raft1/)), replicated state machines and KV ([`kvraft1`](./src/kvraft1/)), and sharded KV ([`shardkv1`](./src/shardkv1/)). Lab instructions are organized under [`docs/Lab1`](./docs/Lab1/) through [`docs/Lab5`](./docs/Lab5/).

The course module declares Go `1.22`. Run its Makefile targets from `src/`; for example, from the repository root:

```bash
make -C src raft1
make -C src kvraft1
```

These targets build the corresponding course daemon and run tests with the race detector. A C compiler is required for race testing. Course tests and demo tests use separate Makefiles and Go modules.

## 📚 Documentation

- [Demo guide](./demo/README.md): setup, experiments, configuration, and validation commands.
- [Architecture](./demo/docs/architecture.md): consensus, snapshots, observability, and recovery.
- [HTTP and SSE API](./demo/docs/api.md): permissions, versions, limits, and error semantics.
- [Deployment and operations](./demo/docs/deployment.md) / [Split deployment](./demo/docs/split-deployment.md): same-origin and split deployment, manual Render setup, and operating requirements.
- [Acceptance records](./demo/docs/acceptance.md): historical validation results and their stated limitations.


Some detailed implementation documents are currently only available in Chinese.

Report ordinary bugs through [GitHub Issues](https://github.com/yydrowz3/0.4856/issues).

Report suspected vulnerabilities privately as described in [SECURITY.md](SECURITY.md).


## 🤝 Contributing

Contributions of all types are more than welcome; if you are interested in contributing code, feel free to check out our GitHub [Issues](https://github.com/yydrowz3/0.4856/issues) link to.

> \[!TIP]
>
> We are creating a technology-driven forum, fostering knowledge interaction and the exchange of ideas that may culminate in mutual inspiration and collaborative innovation.
>
> Help us make better. Welcome to provide product design feedback, user experience discussions directly to us.
>
> **Principal Maintainers:** [@yydrowz3](https://github.com/yydrowz3)


## ❤️ Sponsor

Every bit counts and your one-time donation sparkles in our galaxy of support! You're a shooting star, making a swift and bright impact on our journey. Thank you for believing in us – your generosity guides us toward our mission, one brilliant flash at a time.

## 📄 License

This Project is licensed as `MIT License`, refer to `LICENSE.md` for more information.

Copyright © 2026 [RaftScope](https://github.com/yydrowz3/0.4856).


<div align="right">

[![](https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square)](#readme-top)

</div>