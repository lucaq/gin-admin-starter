# Gin Admin Starter

**One Gin backend. Two admin frontends. A foundation for your business applications.**

Gin Admin Starter is a reusable Go/Gin project foundation with a complete administration system and a separate application API. Choose **Vue 3 + Element Plus** or **React 19 + Ant Design** for your admin UI, and connect your own Web, H5, mini-program, iOS or Android clients to the application API. Start with your business logic instead of rebuilding accounts, permissions, authentication and infrastructure for each project.

English · [简体中文](README.zh-CN.md)

## Features

### Administration and access control

- **Management modules:** users, roles, menus, button permissions, departments, positions, dictionaries, online sessions and operation logs.
- **Multi-instance authorization** synchronizes grants through MySQL and commits critical success audits atomically. Stale staff edits conflict and task polling preserves idle expiry. [v0.4 upgrade guide](docs/security-upgrade.md)
- **Server-side RBAC:** Casbin verifies action permissions on protected endpoints; the admin UIs use backend permissions to control visible menus and buttons.
- **Five data scopes:** all, own department, department and descendants, self, and selected departments. Applicable backend operations enforce the authorized data scope.
- **Account security:** one-time administrator login CAPTCHA, failed-login lockout, mandatory initial/reset password changes, and login and operation auditing.

### Background jobs, distributed scheduling and task center

- **Durable jobs** can commit with business data in one MySQL transaction. A Redis Stream wakes a separate Worker after commit. The queue supports idempotent submission, delays, retries, timeouts, lease takeover, transactional events and consumer receipts.
- **Distributed schedules** support five-field Cron and fixed intervals. Trigger once globally, run on each instance or target a capability scope. Workers handle leader election, failover and missed runs.
- **[Task center](docs/task-center.md)** gives both React and Vue users an overview, async jobs, schedules, execution history, events, Worker status and runtime settings. Authorized operators can retry jobs, reconcile external outcomes, toggle schedules, redeliver to one consumer and adjust concurrency. Writes are off by default and audited when enabled.

Start with the [Worker guide](docs/worker.md) and [registration examples](gin-admin-api/internal/bootstrap/tasks.go). The API and Worker share one Go module and deploy independently.

### Authentication and multi-client API

- **Separate identities:** administrator and application-member accounts have independent authentication contexts, JWT signing keys and audiences; tokens cannot be used across the two API boundaries.
- **Server-side sessions:** JWT access tokens are backed by account and Redis session checks; refresh tokens rotate, and refresh-token replay invalidates the affected session. Independent devices can sign in and sign out separately.
- **Account disabling:** server-side member status checks and session invalidation reject subsequent requests, including those with unexpired access tokens. Re-enabling a member does not restore old sessions.
- **API contracts:** [Admin OpenAPI](gin-admin-api/api/openapi/admin.yaml) and [App OpenAPI](gin-admin-api/api/openapi/app.yaml) document the two HTTP boundaries. The app API includes username/password login, refresh, current identity and logout.

| Session policy (configurable defaults) | Admin | Application member |
| --- | --- | --- |
| Access token | 15 minutes | 1 hour |
| Session lifetime | 30 minutes idle; maximum 24 hours since login | Rolling 90 days since last successful refresh |
| Session storage | MySQL + Redis (audit history retained) | Redis only; account stored in MySQL |

### Admin frontend experience

- **Two interchangeable implementations:** React + Ant Design and Vue + Element Plus use the same real API; no runtime mock.
- **Bilingual and themeable:** English by default, Simplified Chinese switch, blue/green palettes, and palette-aware default logo and favicon. Preferences persist locally.
- **Consistent layout:** responsive sign-in, sidebar and cards, organization-tree user filtering and optional visited-page tabs, with each frontend retaining its native component library.

### Developer and AI-assisted workflow

- **Development tooling:** Docker Compose, Air/Vite hot reload, a common Makefile and versioned Goose migrations.
- **Project customization:** backend and frontend brand initializers; choose either admin frontend, both, or API only.
- **AI-ready guidance:** [AGENTS.md](AGENTS.md) defines frontend selection, permission and API conventions, downstream customization and validation rules for coding agents.
- **Quality checks:** GitHub Actions runs configuration and shared-catalog checks, Go tests (including race detection), frontend tests and builds, and dependency vulnerability scans.

## Architecture at a glance

```mermaid
flowchart TB
    AdminUI["React admin / Vue admin (included)"]
    Clients["Web / H5 / Mini-program / iOS / Android (build your own)"]
    subgraph Backend["Go / Gin backend"]
        AdminAPI["/api/admin/v1"]
        AppAPI["/api/app/v1"]
        AdminAuth["Admin authentication + Casbin RBAC"]
        MemberAuth["Member authentication + session validation"]
        System["Administration and task center"]
        Business["Your business modules (extend)"]
        AdminAPI --> AdminAuth --> System
        AppAPI --> MemberAuth --> Business
        AdminAuth -. authorized business operations .-> Business
    end
    AdminUI --> AdminAPI
    Clients --> AppAPI
    System --> DB[("MySQL")]
    Business --> DB
    AdminAuth --> Cache[("Redis")]
    Worker["Separate Worker · handlers and scheduling"]
    Worker -->|Claim jobs and record results| DB
    Worker -->|Wait for notifications and elect a leader| Cache
    MemberAuth --> Cache
    AdminAuth --> DB
    MemberAuth --> DB
```

**What's included:** a reusable administration system, both management UIs, and the foundation for independently authenticated business clients. **What you build:** your customer-facing clients, business APIs and product-specific registration or third-party sign-in (e.g. Apple or WeChat). Public member registration and a member-management admin screen are not included. For client security and extension guidelines, see [Architecture](docs/architecture.md) and [Authentication details (中文)](gin-admin-api/docs/authentication.md).

## Preview

The screenshots show the default English interface with the blue palette on a disposable instance with demo data. User-entered values are shown as stored, even when they are in another language. Click an image to view its original size.

| React · Ant Design | Vue · Element Plus |
| --- | --- |
| [![React dashboard](docs/screenshots/react-dashboard.png)](docs/screenshots/react-dashboard.png) | [![Vue dashboard](docs/screenshots/vue-dashboard.png)](docs/screenshots/vue-dashboard.png) |
| [User management](docs/screenshots/react-users.png) | [User management](docs/screenshots/vue-users.png) |
| [Sign-in page](docs/screenshots/react-login.png) | [Sign-in page](docs/screenshots/vue-login.png) |

## Stack

| Layer | Technology |
| --- | --- |
| Backend | Go · Gin · GORM · Casbin · JWT |
| Data | MySQL · Redis · Goose |
| React admin | React 19 · TypeScript · Ant Design 6 · React Router · Zustand · Vite |
| Vue admin | Vue 3 · TypeScript · Element Plus · Vue Router · Pinia · Vite |
| Tooling | Docker Compose · Make · Air · pnpm · Vitest |

## Choose the admin frontend

React and Vue are alternatives to the same API. Choose React + Ant Design for an existing React team, Vue + Element Plus for a Vue team, both for comparison/upstream maintenance, or `none` for an API-only project. For AI-assisted development, the agent must ask for an unconfirmed choice before implementing frontend-specific business features, record it in the derived project's `AGENTS.md` and align the startup defaults. Reuse an existing project's confirmed selection. Keeping unused source is fine; pruning is optional and requires a separate decision. See [frontend selection](docs/frontend.md#frontend-selection-for-a-derived-project) and [agent instructions](AGENTS.md).

## Quick start

**Requirements:** Docker Desktop or Docker Engine with Compose v2, Make, a POSIX shell and OpenSSL (on Windows, use WSL). You do not need a host Go or Node.js installation for the container workflow.

Clone or download this repository, enter its root directory, then choose one setup command for a **fresh local database**:

```sh
make setup WEB=vue
# or: make setup WEB=react
# or: make setup WEB=both
```

Setup generates independent local credentials, starts MySQL and Redis, applies migrations, prompts for the initial administrator password and starts the API and selected frontend. There is no built-in administrator password. The first administrator login requires a password change.

| Service | Default local address |
| --- | --- |
| Vue admin | [http://localhost:5173](http://localhost:5173) |
| React admin | [http://localhost:5174](http://localhost:5174) |
| API | [http://localhost:8080](http://localhost:8080) |
| Admin readiness | [/readyz/admin](http://localhost:8080/readyz/admin) |
| API readiness | [http://localhost:8080/readyz](http://localhost:8080/readyz) |

The development ports bind to loopback by default. Do not expose the development stack directly to the internet.

If you already have local credentials or a database, use the individual commands and the [setup guide](docs/getting-started.md) instead of rerunning setup.

### Daily development

```sh
make up WEB=react     # vue, react, both, or none (API only)
make ps
make logs WEB=react
make migrate-status
make migrate-up      # apply pending migrations
make down            # stop services, preserve volumes
make help
```

The selected frontend starts alongside the API. Selecting one frontend does not stop another that is already running.

### Try the task center

Normal startup leaves the Worker off. On an initialized, disposable local installation, start the example Worker and its once-per-minute report. Replace `WEB=both` with your selected frontend if needed.

```sh
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true TASK_CENTER_WRITES=false make up WEB=both WORKER=1
```

Sign in as a super administrator and open **Task center → Scheduled tasks**. Wait for the first run of `example.minute`, then follow the operation ID in its trigger history to the job and two consumer receipts. This command keeps the task center read-only. See [write controls and permissions](docs/task-center.md) to try **Run now**.

Keep examples off in production. When the job finishes, stop the example Worker with `make worker-down` and repeat your usual `make up` command with the selected frontend to restore normal settings.

## Project layout

```text
gin-admin-starter/
├── gin-admin-api/      # HTTP API, independent Worker, domain modules, migrations, OpenAPI
├── react-admin-web/    # React management UI
├── vue-admin-web/      # Vue management UI
├── docs/               # Public guides and screenshots
├── scripts/            # Local configuration helpers
├── compose.yaml
└── Makefile
```

Admin APIs use `/api/admin/v1`; application/member APIs use `/api/app/v1`. Their authentication contexts, audiences and signing keys are independent. The two browser admin clients share the administration realm and data model.

## Build your own project

1. [Record the upstream repository, tag and commit](docs/getting-started.md#track-upstream-changes) in the derived project's root `AGENTS.md`. Keep this baseline and use the [upstream sync guide](docs/upstream-sync.md) to review later changes.
2. Record the confirmed frontend choice in the same section. Run the brand initializer for each selected client to customize its name, logo and package name. Skip this initializer for API-only projects.
3. Run the backend initializer to set your Go module, database name and Redis namespace **before generating credentials for a new project**.
4. Add business modules to the appropriate HTTP boundary, declare their permissions and add versioned Goose migrations.

See [Frontend guide](docs/frontend.md), [Setup and customization](docs/getting-started.md#4-customize-the-template) and [Architecture](docs/architecture.md).

## Validation

For native development, use Go 1.26.12 or newer, a supported Node.js version (22.22.2+ on 22.x, 24.15.0+ on 24.x, or 26+), and the pnpm version declared by each frontend.

```sh
make test-env                    # configuration generation and upgrade tests (Python 3)
make check WEB=both              # Go format/vet/tests/build, both UI tests/builds
make test-worker                 # non-root user, local MySQL server/client and redis-server
make -C gin-admin-api schema-review
```

Install frontend dependencies with `pnpm install --frozen-lockfile` in each frontend directory before running the native checks. The generated [schema overview](gin-admin-api/docs/schema-review.sql) is for inspection only; apply the individual Goose migrations, not the overview.

## Documentation

| Guide | What it covers |
| --- | --- |
| [Getting started](docs/getting-started.md) | Compose, native development, environment configuration, migrations, customization, deployment guidance |
| [中文使用指南](docs/getting-started.zh-CN.md) | Chinese setup and development guide |
| [Upstream sync](docs/upstream-sync.md) | Compare versions, plan selective updates, verify and record results |
| [Architecture](docs/architecture.md) | HTTP boundaries, backend modules, authorization, session rules, data model |
| [Task center](docs/task-center.md) | Inspect tasks, schedules, events and Workers with audited operations |
| [Background jobs and scheduling](docs/worker.md) | Optional Worker, durable tasks, Cron and recovery |
| [Frontend guide](docs/frontend.md) | Choosing and extending the React or Vue implementation |
| [Localization](docs/i18n.md) | Locale preferences, translating built-in labels and maintaining the shared catalog |
| [Admin OpenAPI](gin-admin-api/api/openapi/admin.yaml) · [App OpenAPI](gin-admin-api/api/openapi/app.yaml) | API contracts |
| [Backend](gin-admin-api/README.md) · [React](react-admin-web/README.md) · [Vue](vue-admin-web/README.md) | Component-level notes |
| [Authentication details (中文)](gin-admin-api/docs/authentication.md) | Session and authentication implementation details |
| [Third-party notices](THIRD_PARTY_NOTICES.md) | Third-party design references and notices |

The root Compose configuration is intended for **local development**. For deployment, configure production secrets, network restrictions, HTTPS, backup and migration procedures; see the setup guide. Keep real `.env` files and credentials outside version control.

## License and contribution

Original project code is available under the [MIT License](LICENSE), copyright © 2026 lucaq. Third-party components and assets retain their respective licenses; see [third-party notices](THIRD_PARTY_NOTICES.md). See [CONTRIBUTING.md](CONTRIBUTING.md) for development and [SECURITY.md](SECURITY.md) for private vulnerability reporting.
