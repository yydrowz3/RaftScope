# Security Policy

RaftScope is an educational Raft and key/value visualization project. This policy covers security reports about the repository, including the demo API, administrator sessions, frontend, dependencies, and deployment configuration.

## Supported code

Security maintenance focuses on the latest code on `main`. Older commits, forks, and deployments should be updated to the current branch before assessing whether an issue has already been addressed. There is no separate maintenance or backport commitment for historical revisions.

Security reports are reviewed on a best-effort basis. No fixed response time, resolution deadline, or vulnerability reward is promised.

## Reporting a vulnerability

Email [contact@zhuoer.in](mailto:contact@zhuoer.in) with a subject beginning with `RaftScope security report`.

Please include:

- The affected commit or revision, component, and relevant dependency versions.
- Your environment and a description of the deployment or configuration involved.
- Steps to reproduce, preferably with a small local proof of concept using demonstration data.
- Expected behavior, observed behavior, and the potential security impact.
- Sanitized logs or other evidence, with passwords, session cookies, tokens, and personal data removed.
- Your preferred contact details and whether you would like public credit if the issue is disclosed.

Keep exploit details, credentials, and private data out of public issues, pull requests, and discussions. Ordinary bugs and feature requests can follow the [contribution guide](./CONTRIBUTING.md); conduct concerns follow the [Code of Conduct](./CODE_OF_CONDUCT.md).

This email address is the reporting channel. This policy does not depend on GitHub private vulnerability reporting being enabled.

## Review and coordinated disclosure

Maintainers will assess reports, request additional information where needed, and coordinate fixes and disclosure with the reporter as resources allow. Please allow a reasonable opportunity to investigate and address the issue before publishing exploitation details.

Reports will be handled with care and shared as needed for investigation, remediation, or applicable obligations. Absolute confidentiality cannot be guaranteed. Publishing a report or advisory and acknowledging a reporter will be considered as part of disclosure coordination.

## Security boundaries of the demo

- **Shared, public application data:** anonymous visitors can view cluster state, KV replicas, logs, and events. Administrators operate the same shared cluster. Use demonstration data and keep secrets out of KV values.
- **Administrator access:** consistent Get/Put operations and cluster controls require an administrator session. Configure `ADMIN_PASSWORD` only in backend runtime configuration. Without a configured password, administrator operations are unavailable.
- **Browser sessions and origins:** sessions use HttpOnly, SameSite=Strict cookies, with Secure enabled by default. Set `ALLOW_INSECURE_HTTP=true` only for local HTTP development. For hosted deployments, use HTTPS, configure the actual `PUBLIC_ORIGIN`, and trust forwarded client IPs only from explicitly configured proxy networks.
- **Frontend configuration:** passwords and session secrets must stay out of frontend source, `VITE_*` variables, build artifacts, and committed `.env` files. Browser API requests use relative `/api` URLs and same-origin cookies.
- **Single-process simulation:** all five nodes run in one Go process. Node isolation and network partitions model consensus behavior; they do not provide separate operating-system or tenant security boundaries.
- **In-memory state:** simulated node restarts retain node storage, but cluster resets clear cluster data. Restarting the Go process clears cluster data and administrator sessions. The demo has no disk persistence.
- **Bounded resources:** the server limits request sizes, operation rates, in-flight work, and SSE connections. The liveness endpoint `/healthz` does not establish consensus availability or verify deployment security.

For precise permissions, limits, and error semantics, see the [HTTP and SSE API](./demo/docs/api.md). For HTTPS, origin, proxy, and deployment configuration, see the [deployment guide](./demo/docs/deployment.md) and [split deployment guide](./demo/docs/split-deployment.md). The [demo guide](./demo/README.md) explains local setup and operational behavior.

## Testing responsibly

Reproduce suspected vulnerabilities in a local environment or a deployment you are explicitly authorized to test. Avoid disrupting a shared instance or accessing other people's data. Include only the minimum evidence needed to demonstrate the issue, and report any exposed credentials privately so they can be rotated.
