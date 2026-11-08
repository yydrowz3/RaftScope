# Contributing to RaftScope

Contributions to RaftScope and the accompanying MIT 6.5840 lab implementations are welcome. Useful contributions include bug fixes, reproducible failure reports, clearer documentation, tests, accessibility improvements, and translations.

Please follow the [Code of Conduct](./CODE_OF_CONDUCT.md). Report security vulnerabilities through the [security policy](./SECURITY.md).

## Discussing a change

Search existing issues and pull requests before opening a new one. For a bug, include the affected commit, environment and tool versions, reproduction steps, expected behavior, actual behavior, and relevant sanitized logs. Use demonstration data and remove passwords, cookies, and other private information.

For a feature or a substantial architectural change, open an issue describing the problem, proposed behavior, and tradeoffs before investing in the implementation. Small, focused fixes and documentation improvements can go directly to a pull request.

## Project structure and setup

The repository has two independent Go modules:

| Area | Purpose | Development entry point |
| --- | --- | --- |
| `demo/backend/` | RaftScope's Go API, Raft, RSM, KV, and simulated network | [Demo guide](./demo/README.md) and [backend guide](./demo/backend/README.md) |
| `demo/frontend/` | React console, translations, and browser tests | [Frontend guide](./demo/frontend/README.md) |
| `src/` | Course labs, support libraries, and course tests | [Project overview](./README.md#course-background) and lab instructions under `docs/` |

For the demo, use Linux or WSL, Bash, GNU Make, Python 3.9+, Go `1.27.3`, Node.js `20.19.2`, and pnpm `12.16.1`. Go race tests require a C compiler and CGO support. Browser tests require Chromium; installation steps are in the [demo requirements](./demo/README.md#requirements). The course module separately declares Go `1.22`.

To start the demo, run from the repository root:

```bash
cp -n demo/backend/.env.example demo/backend/.env
# Edit demo/backend/.env and set ADMIN_PASSWORD.
make -C demo dev
```

Open [http://localhost:5173](http://localhost:5173). Keep the local `.env` out of commits. See the [demo guide](./demo/README.md#local-development) for configuration, port overrides, and packaged execution.

## Implementation guidelines

- Keep each change focused and follow the surrounding code's structure and conventions.
- Format changed Go files with `gofmt`. Use the existing frontend lint and formatting tools.
- Use pnpm for frontend dependencies and include intentional manifest and lockfile updates. Preserve the separation between the course and demo modules.
- Add or update tests that demonstrate changed behavior, especially consensus, concurrency, lifecycle, permission, and recovery behavior. Documentation-only changes can use documentation checks.
- Keep API types, documentation, and frontend/backend behavior aligned when changing an interface. Explain compatibility or deployment implications.
- Update all three frontend translation dictionaries when adding or changing translatable messages. Preserve user-entered KV content as data.
- Update the relevant README or detailed guide when behavior, configuration, commands, or operating limits change.
- Respect applicable course collaboration and academic integrity policies. Preserve attribution and third-party notices.

## Choosing validation

Run checks appropriate to the affected area. All commands in the table below run from the **repository root**; install frontend dependencies with `make -C demo deps` before standalone frontend checks.

| Change | Relevant checks |
| --- | --- |
| Demo backend | `make -C demo test-backend` for race tests, vet, and module verification |
| Demo frontend | `make -C demo test-frontend` and `make -C demo test-browser` |
| Behavior spanning the console and API | `make -C demo test` for backend, frontend build, component tests, and real E2E |
| Split deployment or routing | `make -C demo test-e2e-split` in addition to affected checks |
| Packaged application | `make -C demo build` followed by `make -C demo smoke` |
| Render Blueprint files | `make -C demo validate-render`; requires network access and curl |
| Course labs | The corresponding `src/Makefile` target, such as `make -C src raft1` or `make -C src kvraft1` |
| Documentation only | Check links, examples, terminology, and whitespace; application tests are usually unnecessary |

For frontend lint and formatting checks, run from the repository root:

```bash
(cd demo/frontend && pnpm lint && pnpm format:check)
```

Run browser and E2E suites serially. E2E manages its own services on ports `18080` and `4173`; keep those ports free and run regular and split E2E separately. Use the Makefile entry points for course tests so their required daemons are built. The root Makefile prepares lab submissions.

In your pull request, report the checks actually run and any failures or checks you could not run. Earlier [acceptance records](./demo/docs/acceptance.md) describe historical validation.

## Commit messages

Use the existing Emoji + Conventional Commits format:

```text
✨ feat(raft): expose snapshot progress
🐛 fix(api): preserve unknown write outcomes
📝 docs: clarify local setup
```

Start with the appropriate emoji and type, use an optional scope, and write a lowercase English imperative description without a final period. Aim for a title of at most 72 characters. Explain breaking changes and migration steps in the commit body using `BREAKING CHANGE:`; `!` may also mark the breaking change in the title.

The complete type/emoji mapping and examples are in [commit conventions](./docs/commit-conventions.md).

## Pull requests

Create a descriptive branch from the current `main` branch and submit a focused pull request. Explain the problem, resulting behavior, and relevant implementation choices. Include reproduction steps or UI screenshots when useful, the checks performed, and any compatibility or deployment changes.

Keep credentials, local configuration, generated build artifacts, and unrelated formatting changes out of the diff. Respond to review feedback and update documentation and tests alongside the change.

## Licensing contributions

Submit work you are entitled to contribute. Original contributions are provided under the MIT terms in [LICENSE](./LICENSE), within the scope described there. Course materials, third-party code, dependencies, and bundled test texts retain their respective rights and licensing terms. Do not assume that the course's institutional name determines its materials' license, and preserve existing notices when adapting material.
