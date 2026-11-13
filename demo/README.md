# RaftScope Demo

RaftScope runs five independent Raft/RSM/versioned-KV nodes inside one Go process and exposes them through an interactive web console. Administrators control one shared cluster; anonymous visitors follow its topology, logs, KV replicas, and event timeline through Server-Sent Events (SSE).

![RaftScope console](../docs/img/RaftScope-full.png)

[Project overview](../README.md) · [Architecture](./docs/architecture.md) · [API reference](./docs/api.md)

## Requirements

For Docker deployment, only Docker Engine with BuildKit and Docker Compose v2 are needed; see [Docker deployment](#docker-deployment). The host toolchains below are for native development and testing. The optional container smoke test also needs Python 3.9+.

Use Linux or WSL with Bash, GNU Make, and Python **3.9+**. The project uses the following toolchain versions:

| Tool | Version | Source |
| --- | --- | --- |
| Go | `1.27.3` | Backend module and Render build script |
| Node.js | `20.19.2` | Render configuration and build script |
| pnpm | `12.16.1` | Frontend `packageManager` and build script |
| Playwright | `1.64.1` | Frontend development dependency |

Go race tests also require a C compiler and CGO support. The frontend uses React, TypeScript, Vite, TanStack Router/Query/Form, Zustand, and Tailwind CSS; the backend is the independent `kvserver-demo` Go module with a Gin HTTP API. Dependency versions are recorded in [`frontend/package.json`](./frontend/package.json), its lockfile, and [`backend/go.mod`](./backend/go.mod).

On a fresh machine, install frontend dependencies and Chromium before running browser tests. Run from the repository root:

```bash
make -C demo deps
(cd demo/frontend && pnpm exec playwright install chromium)
```

For a fresh Linux environment that also needs browser system libraries, use `pnpm exec playwright install --with-deps chromium` from `demo/frontend` instead. Existing working browser installations can be reused.

<a id="统一本地命令"></a>

## Local development

Run from the repository root:

```bash
cp -n demo/backend/.env.example demo/backend/.env
cp -n demo/frontend/.env.example demo/frontend/.env
# Edit demo/backend/.env and set ADMIN_PASSWORD.
make -C demo dev
```

Open [http://localhost:5173](http://localhost:5173). Sign in with the password from `.env` to enable administrator operations, or open a separate browser session to observe anonymously. With no password configured, observation remains available and administrator operations are disabled.

The development command installs frontend dependencies using the frozen lockfile, builds the backend, and manages the API (`8080`) and Vite (`5173`) together. The browser connects directly to the backend configured by `VITE_API_BASE_URL`; HTTP and SSE use credentialed cross-origin requests. Ctrl-C, SIGTERM, or either service exiting triggers cleanup of both process groups.

To use different ports, run from the repository root:

```bash
PORT=8081 WEB_PORT=5174 VITE_API_BASE_URL=http://localhost:8081 make -C demo dev
```

The ports must be different. Use the printed `localhost` console URL: the script sets local HTTP cookies and API-only backend mode to match those ports. It preserves `PUBLIC_ORIGIN` from the environment or backend dotenv; leave it empty to allow all frontend origins, or update an explicit origin when changing the frontend port. The backend URL uses Vite dotenv/environment precedence; only when absent does the launcher inject `http://localhost:$PORT`. Explicitly empty values select same-origin requests; Vite does not proxy the API, so dual-port development needs a backend origin. Port overrides for this command come from shell environment variables.

### Run the packaged application

After creating `.env` and setting the password as above, run from the repository root:

```bash
VITE_API_BASE_URL= make -C demo build
(cd demo/backend && STATIC_DIR=../build/web PUBLIC_ORIGIN=http://localhost:8080 ALLOW_INSECURE_HTTP=true ../build/demo)
```

Open [http://localhost:8080](http://localhost:8080). The build produces `demo/build/demo` and `demo/build/web/`; one Go process serves the API and frontend. Running from `demo/backend` lets the executable load the same `.env`. The explicit origin and static path override the development defaults in that file. The empty build-time API base overrides frontend dotenv settings and keeps browser requests on the Go service origin.

`/about` supports direct navigation and refresh. Missing assets and unknown API routes return 404. [http://localhost:8080/healthz](http://localhost:8080/healthz) checks HTTP service liveness independently of the leader, majority, or administrator configuration.

## Configuration

The backend loads an optional `.env` from its **current working directory** before validating configuration. Existing process environment variables take precedence, including explicitly empty values. A missing file is allowed; an unreadable or malformed file prevents startup. The real `.env` is ignored by Git; the template is [`backend/.env.example`](./backend/.env.example).

| Variable | Default / purpose |
| --- | --- |
| `ADMIN_PASSWORD` | No default password. Enables administrator login when set. Keep it in backend runtime configuration. |
| `PORT` | `8080`; the backend listens on `0.0.0.0:$PORT`. |
| `PUBLIC_ORIGIN` | Optional frontend origin, including scheme and port, without a path or trailing slash. Unset or empty allows all origins; a configured value restricts browser access to that origin. The template leaves it empty. |
| `ALLOW_INSECURE_HTTP` | Secure cookies by default; set `true` for local HTTP. The local template and development script enable it. |
| `TRUSTED_PROXY_CIDRS` | Empty by default; only explicitly trusted proxy networks may supply forwarded client IPs. |
| `STATIC_DIR` | Empty for API-only mode. Otherwise a path relative to the working directory, containing the frontend `index.html`. |
| `WEB_PORT` | Development launcher only; defaults to `5173`. |
| `VITE_API_BASE_URL` | Optional frontend build/dev setting: unset, empty, or whitespace uses same-origin `/api/...`; otherwise use a backend http(s) origin without `/api`, e.g. `http://localhost:8080`. Invalid nonempty values fail startup/build. Trailing slashes are removed. Rebuild after changing it. |
| `SESSION_SAME_SITE` | Backend setting: `strict` (default) or `none`. Cross-site HTTPS deployments use `none`, which requires secure cookies and, if configured, an HTTPS `PUBLIC_ORIGIN`. |

Administrator sessions use HttpOnly cookies, SameSite=Strict by default, Secure outside local HTTP, with an eight-hour absolute lifetime. Mutating endpoints validate the browser origin only when `PUBLIC_ORIGIN` is configured. Passwords belong in backend configuration; frontend fetch and EventSource use same-origin `/api/...` when the backend address is empty, or connect directly to `${VITE_API_BASE_URL}/api/...` when configured, with credentials. When `PUBLIC_ORIGIN` is empty, CORS echoes any nonempty request Origin with credentials; a configured value permits only that frontend. Password and session checks apply in both modes. Cross-site HTTPS deployments can set `SESSION_SAME_SITE=none`; browser third-party-cookie policies may still restrict login.

## Using the console

### Access and display preferences

Visitors can inspect the shared state and timeline. Administrators can additionally submit consistent Get/Put operations, start and stop nodes, change network links, reset the cluster, and run or cancel experiments. All application data is public to visitors; use demonstration data.

English is the initial language. The language menu also offers Simplified Chinese and Japanese, and saves the selection under `raft-lab-language`. Switching languages updates labels, errors, scenario steps, and historical event messages without clearing forms or replacing the session or SSE connection. User-entered values and scenario KV payloads stay unchanged.

Themes support light, dark, and system settings. The initial theme follows the system; the selection is stored under `raft-lab-theme`. If browser storage is unavailable, language and theme selections still work for the current page.

### Guided experiments

| Experiment | What to observe |
| --- | --- |
| Election and replication | Leader election, log replication, and majority commit/application |
| Leader failover | Stopping the leader, electing a replacement, and recovering the stopped node |
| Network partition | Isolating the old leader and observing progress on the majority side |
| Snapshot catch-up | A lagging replica receiving a real snapshot and catching up with the cluster |

1. Sign in and select a guided experiment. **Every run creates a new cluster and clears current cluster data.** All connected visitors share its progress.
2. Follow the steps alongside topology, commit/applied indexes, logs, and events. Completion follows actual cluster conditions. Snapshot batches share the normal five-operations-per-second budget and take longer.
3. Manual KV, node, and network controls are blocked while an experiment runs or recovers. An administrator can cancel and recover, or confirm a cluster reset.
4. Cancellation or failure restores connectivity and nodes stopped by the experiment, retains committed data, and releases manual controls. Signing out does not stop an experiment.

### Versioned KV and write outcomes

Both consistent Get and conditional Put operations require an administrator and go through RSM/Raft majority commit and ordered state machine application. Displayed replica maps are debug views that may lag; use a consistent Get to verify a value.

Versions are decimal strings. Create a key with expected version `"0"`; success returns version `"1"`. Further writes must match the current version and increment it on success. For example, a create request uses:

```json
{"key":"hello","value":"world","version":"0"}
```

`VERSION_CONFLICT` reports a mismatched expected version. `WRITE_UNKNOWN` means a write may already have executed but its result could not be confirmed. Perform a consistent Get and check the value and version before deciding what to do next.

## Architecture and operating limits

Each node owns Raft, RSM, KV, and in-memory storage. The nodes exchange encoded RPCs through a cancellable in-memory network; link changes simulate partitions. A majority is **three of five nodes**. Start/stop controls affect node instances inside the process.

The request path is HTTP API → bounded client with leader discovery → RSM → Raft majority commit → ordered KV application → response. Observations and SSE read replica state without committing log entries. Roles reflect each node's local view, so a partition may show multiple nodes claiming leadership.

| Action | Data and recovery behavior |
| --- | --- |
| Stop and restart a node | Retains its in-memory Raft state and snapshot; the new node instance restores and catches up. |
| Reset the cluster | Creates a new cluster ID and fresh node storage; clears KV, logs, events, and operation history. |
| Restart the Go process | Clears all cluster data and administrator sessions. |

There is no disk persistence. The backend has fixed membership of five nodes and no startup option for changing the node count.

| Resource | Limit |
| --- | --- |
| KV capacity | 100 keys; nonempty keys up to 256 UTF-8 bytes; values up to 1 KiB |
| KV admission | 5 operations/second, burst 10, up to 16 in flight; shared with guided experiments |
| Request deadline | Up to 5 seconds for ordinary requests; node attempts up to 1 second |
| SSE clients | Up to 20 connections |
| Display history | 500 events, 100 log entries per node, 20 recent operations |
| Snapshot / retained log | Automatic snapshot threshold of 64 KiB Raft state; 1,024-entry retained-log cap |

See the [API contract](./docs/api.md) for detailed limits, errors, and SSE reconnection behavior, and the [architecture guide](./docs/architecture.md) for snapshots, lifecycle isolation, and consistency validation.

## Build and validation commands

All commands in this table run from the **repository root**. Install frontend dependencies and Chromium as described above before browser/E2E tests. Run test suites serially because they operate on shared clusters and fixed ports.

| Command | Purpose |
| --- | --- |
| `make -C demo deps` | Install frontend dependencies using the frozen lockfile. |
| `make -C demo dev` | Start the API and Vite development servers together. |
| `make -C demo test` | Run backend race/vet/module checks, frontend type checking/build, browser component tests, and real E2E tests in order. |
| `make -C demo test-backend` | Run Go race tests, `go vet`, `go mod verify`, and launcher configuration regression tests. |
| `make -C demo test-frontend` | Install frontend dependencies, type-check, and build. |
| `make -C demo test-browser` | Run component tests in headless Chromium. |
| `make -C demo test-e2e` | Run Playwright against a real Go backend and Vite. |
| `make -C demo test-e2e-split` | Build the frontend and run E2E against its static preview and a separate API process. |
| `make -C demo build-backend` | Build the backend executable at `demo/build/demo`. |
| `make -C demo build-frontend` | Build and copy frontend assets to `demo/build/web/`. |
| `make -C demo build` | Build both packaged artifacts. |
| `make -C demo smoke` | Check existing build artifacts: pages, permissions/KV, SSE capacity, health without a majority, shutdown, and restart. Run `build` first. |
| `make -C demo render-build` | Run the Render build script with its pinned toolchain checks. |
| `(cd demo/frontend && pnpm test:e2e:same-origin)` | Build with an empty API base and run browser smoke checks against Go serving pages, HTTP, and SSE on one origin. |

Regular and split E2E start their own backend on `localhost:18080` and frontend on `localhost:4173`. Same-origin E2E uses one Go service on `localhost:18080` for both pages and API. All use one worker and do not reuse existing servers; run the three suites serially. `make test` includes regular E2E; run split and same-origin E2E separately. Tests generate a temporary administrator password and disable traces, screenshots, and video; regular and split E2E use independent administrator/visitor contexts.

The [acceptance records](./docs/acceptance.md) document historical validation commands, results, and verification limits.

## Continuous integration

The [Demo CI workflow](../.github/workflows/demo-ci.yml) runs on pull requests into `main` and pushes to `main` that change `demo/**` or the workflow itself. This includes demo documentation changes. Once the workflow is on the default branch, it can also be started from the Actions page with **Run workflow**.

Three independent jobs run on Ubuntu 24.04:

| Check | Validation |
| --- | --- |
| Backend | Go race tests, `go vet`, module verification, and Python launcher tests |
| Frontend | Frozen dependency installation, type checking/build, headless Chromium component tests, development/split/same-origin E2E in sequence, then native package build and smoke tests |
| Docker | Compose configuration, Buildx image build/load, and the real Compose smoke test |

Go follows `backend/go.mod`; Node `20.19.2` and pnpm `12.16.1` match the deployment toolchain. The frontend job builds the backend before E2E so dependency downloads and cold compilation do not consume Playwright's server-start timeout. E2E retains one worker, no retries, and temporary credentials with traces, screenshots, and video disabled.

Go, pnpm, and Docker build caches reduce repeat work. New runs cancel older runs for the same PR/ref; Backend/Frontend/Docker timeouts are 15/45/20 minutes. Component tests use the JSON reporter for Node 20 compatibility and upload their report for seven days when available, including on failure. Other results are available in each job's step logs. The workflow has read-only repository contents access and needs no repository secrets.

Review results under the PR **Checks** tab or the repository **Actions** tab. Existing branch protection and merge rules are unchanged. See the [CI operations guide](./docs/deployment.md#github-actions-ci) and [acceptance records](./docs/acceptance.md) for reproduction and validation evidence.

## Deployment

The repository provides Docker deployment and native build/start scripts for combined and split deployments. Render Blueprint files have been removed; create native services manually in the platform console. The Demo CI workflow validates builds and tests independently of deployment.

### Docker deployment

Run from the repository root:

```bash
export ADMIN_PASSWORD='choose-your-own-password'
docker compose -f demo/docker-compose.yml up --build -d
docker compose -f demo/docker-compose.yml ps
```

Open [http://localhost:8080](http://localhost:8080). Compose builds `raftscope-demo:local` using the pinned frontend/Go toolchains; the host needs neither Node nor Go. It binds to `127.0.0.1:8080`, enables local HTTP cookies, and runs one non-root Go process serving pages, API, and SSE. The image includes a `/healthz` check, a restart policy is set by Compose, and shutdown has a 15-second grace period. Without `ADMIN_PASSWORD`, observation remains available and administrator operations are disabled.

```bash
# Optional host port override; keep ADMIN_PASSWORD exported when recreating.
DEMO_PORT=8081 docker compose -f demo/docker-compose.yml up -d
docker compose -f demo/docker-compose.yml logs --tail=100 -f demo
docker compose -f demo/docker-compose.yml down

# Build first, then test an isolated Compose project with temporary credentials.
docker compose -f demo/docker-compose.yml build
python3 demo/scripts/smoke.py --compose
```

`DEMO_BIND_ADDRESS` changes the host binding; `DEMO_PORT` changes only the host port. The container always uses port `8080` and `/app/web`. Backend/frontend dotenv files are excluded from the build and are not automatically passed to the container; use exported variables or an explicit Compose `--env-file`. The image defaults to secure cookies, while Compose defaults `ALLOW_INSECURE_HTTP=true` for local use. For external HTTPS, set `ALLOW_INSECURE_HTTP=false`, optionally restrict `PUBLIC_ORIGIN` to the public HTTPS origin, and use an external reverse proxy that supports SSE. All five nodes, KV data, history, and sessions are in memory; restarting or recreating the container clears them. Do not scale the service to multiple containers.

For standalone `docker build`/`docker run`, HTTPS proxy setup, and full runtime options, see the [deployment guide](./docs/deployment.md#docker-部署).

### Native deployment

| Mode | Build and routing |
| --- | --- |
| Combined service | Build with `VITE_API_BASE_URL= bash demo/scripts/render-build.sh`, start with `bash demo/scripts/render-start.sh`; Go serves pages and same-origin `/api/...`. |
| Split services | Build the API with `bash demo/scripts/render-build.sh backend`, start with `bash demo/scripts/render-start.sh api`; build the static site with the `frontend` mode and an explicit backend origin, then publish `demo/frontend/dist/`. |

Both use one backend instance with in-memory data. Set `ADMIN_PASSWORD` in the backend service's runtime environment. The production start script forces secure cookies and accepts an absent or empty `PUBLIC_ORIGIN` for open origin access. An explicitly configured origin must use HTTPS. It does not infer the frontend origin from `RENDER_EXTERNAL_URL`.

For split deployment, set frontend build-time `VITE_API_BASE_URL` to the backend origin, and optionally set backend runtime `PUBLIC_ORIGIN` to the frontend origin to restrict access; leaving it empty allows all origins. Use `SESSION_SAME_SITE=none` with secure cookies for cross-site HTTPS deployment. API rewrites are no longer needed. For a combined deployment, remove or clear `VITE_API_BASE_URL` in the build environment and dotenv files to use same-origin requests. Build and release frontend and backend together when their API contract changes.

The build script supports `all` (default), `backend`, and `frontend` modes. For example, run from the repository root:

```bash
bash demo/scripts/render-build.sh backend
VITE_API_BASE_URL=https://api.example.com bash demo/scripts/render-build.sh frontend
```

For manual platform setup, runtime defaults, domain/proxy configuration, restart behavior, and operational checks, follow the [deployment guide](./docs/deployment.md) or [split deployment guide](./docs/split-deployment.md). The retained `make -C demo validate-render` command requires the removed Blueprint files and is not a working acceptance step in the current checkout. Instance count, plan, port injection, and automatic deployment are platform settings rather than repository-provided configuration.

## Documentation map

- [Architecture](./docs/architecture.md): data flow, locking, snapshots, lifecycle, and the single-process boundary.
- [HTTP and SSE API](./docs/api.md): routes, permissions, DTOs, versions, errors, and limits.
- [Deployment and operations](./docs/deployment.md): build/start configuration, credentials, logs, and recovery.
- [Split deployment](./docs/split-deployment.md): separate services, CORS, cookies, domains, and local reproduction.
- [Backend guide](./backend/README.md) / [Frontend guide](./frontend/README.md): package-level development and testing details.
- [Acceptance records](./docs/acceptance.md): historical verification evidence and limitations.
- [Implementation plan](./docs/implementation-plan.md) / [Step records](./docs/plans/README.md): implementation scope and development history.

Supporting documents retain their original language and are primarily in Chinese. The original course module remains under [`src/`](../src/) and is independent of the demo build and test commands.
