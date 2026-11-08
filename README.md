# RaftScope

![RaftScope banner](./docs/img/raftscope-banner.png)

**Watch Raft reach consensus, lose a leader, and recover.**

RaftScope is an interactive Raft and key/value console built from the implementations in this MIT 6.5840 distributed systems lab repository. Explore a shared five-node cluster through live topology, conditional writes, replicated logs, and an event timeline. Administrators run experiments while anonymous visitors watch the same cluster in real time.

![RaftScope console showing cluster topology, replicated logs, and the event timeline](./docs/img/RaftScope.png)

[Demo guide](./demo/README.md) · [Architecture](./demo/docs/architecture.md) · [API reference](./demo/docs/api.md) · [Deployment](./demo/docs/deployment.md)

## Explore consensus

- **Live topology:** inspect node roles, terms, connectivity, and commit/applied indexes; stop nodes and change network links.
- **Versioned KV:** create and update keys with version checks, then follow each operation through majority commit and state machine application.
- **Logs and events:** inspect each replica's log, snapshot boundaries, and the timeline streamed over Server-Sent Events (SSE).
- **Guided experiments:** run election and replication, leader failover, network partition, and snapshot catch-up against the actual cluster implementation.
- **Shared observation:** use an administrator session for controls and a separate visitor window to follow the results.
- **Display preferences:** switch between English, Simplified Chinese, and Japanese, with light, dark, and system themes.

## Quick start

Use Linux or WSL with Bash, GNU Make, Python 3.9+, Go **1.27.3**, Node.js **20.19.2**, and pnpm **12.16.1**. These are the demo's documented toolchain versions; the course module has its own Go configuration.

Run from the repository root:

```bash
cp -n demo/backend/.env.example demo/backend/.env
# Edit demo/backend/.env and set ADMIN_PASSWORD.
make -C demo dev
```

Open [http://localhost:5173](http://localhost:5173) and sign in with your configured password. The command installs frontend dependencies from the lockfile, builds the backend, and starts both the Go API on port `8080` and Vite on port `5173`. Press Ctrl-C to stop both services. Without an administrator password, visitors can still observe the cluster, but administrator operations are unavailable.

For browser test setup, environment variables, packaged execution, and all build/test commands, see the [demo guide](./demo/README.md).

## How it works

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

## Repository layout

| Path | Contents |
| --- | --- |
| [`demo/`](./demo/) | RaftScope backend, frontend, scripts, and detailed documentation |
| [`src/`](./src/) | MIT 6.5840 course implementations, supporting libraries, and tests |
| [`docs/`](./docs/) | Lab instructions, Raft notes, commit conventions, and README images |
| [`lectures/`](./lectures/) | Lecture notes and FAQs |
| [`render.yaml`](./render.yaml) | Combined backend and frontend deployment configuration |
| [`render.split.yaml`](./render.split.yaml) | Separate API service and static frontend configuration |

## Course background

The course source covers MapReduce ([`mr`](./src/mr/)), a versioned key/value server and lock ([`kvsrv1`](./src/kvsrv1/)), Raft ([`raft1`](./src/raft1/)), replicated state machines and KV ([`kvraft1`](./src/kvraft1/)), and sharded KV ([`shardkv1`](./src/shardkv1/)). Lab instructions are organized under [`docs/Lab1`](./docs/Lab1/) through [`docs/Lab5`](./docs/Lab5/).

The course module declares Go `1.22`. Run its Makefile targets from `src/`; for example, from the repository root:

```bash
make -C src raft1
make -C src kvraft1
```

These targets build the corresponding course daemon and run tests with the race detector. A C compiler is required for race testing. Course tests and demo tests use separate Makefiles and Go modules.

## Further reading

- [Demo guide](./demo/README.md): setup, experiments, configuration, and validation commands.
- [Architecture](./demo/docs/architecture.md): consensus, snapshots, observability, and recovery.
- [HTTP and SSE API](./demo/docs/api.md): permissions, versions, limits, and error semantics.
- [Deployment and operations](./demo/docs/deployment.md) / [Split deployment](./demo/docs/split-deployment.md): the existing Render configurations and their operating requirements.
- [Acceptance records](./demo/docs/acceptance.md): historical validation results and their stated limitations.

Detailed supporting documentation is primarily in Chinese.
