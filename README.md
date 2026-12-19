# Gin Admin Starter

**One Gin API. Two admin frontends.**

A reusable full-stack template for building management systems with Go. Choose **Vue 3 + Element Plus** or **React 19 + Ant Design**, and work with the same API, permission model, database and session infrastructure. Extend the business modules instead of rebuilding the administration foundation for each project.

English · [简体中文](README.zh-CN.md)

## Overview

- **Administration:** users, roles, menu and button permissions, departments, positions, dictionaries, online sessions and operation logs.
- **Access control:** Casbin-backed server-side RBAC and five role-based data scopes. Frontends render navigation and actions from backend permissions; they do not replace server authorization.
- **Authentication:** independent admin and application-member realms, JWT access tokens, rotating refresh tokens, Redis-backed session validation, multi-device sessions, one-time login CAPTCHA for administrators, and enforced initial/reset password changes.
- **Bilingual UI:** English by default, with a Simplified Chinese switch on login and in the admin header. The language preference is remembered locally.
- **Two color palettes:** blue (default) and green, switchable on login and in the admin header and remembered locally.
- **Consistent admin layout:** responsive sign-in, sidebar and cards, organization-tree user filtering, optional visited-page tabs and palette-aware starter branding; each frontend retains its native component library.
- **Developer workflow:** Docker Compose, Air and Vite hot reload, Goose database migrations, project/brand initializers, and a common Makefile.
- **Real API, not a mock:** both admin frontends connect to the same backend. The application-facing member API is an extension foundation, not a customer-facing app, and does not include public registration or a member management screen.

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

## Project layout

```text
gin-admin-starter/
├── gin-admin-api/      # HTTP API, domain modules, migrations, OpenAPI
├── react-admin-web/    # React management UI
├── vue-admin-web/      # Vue management UI
├── docs/               # Public guides and screenshots
├── scripts/            # Local configuration helpers
├── compose.yaml
└── Makefile
```

Admin APIs use `/api/admin/v1`; application/member APIs use `/api/app/v1`. Their authentication contexts, audiences and signing keys are independent. The two browser admin clients share the administration realm and data model.

## Build your own project

1. Select either admin frontend and run its brand initializer to customize the application name, logo and package name.
2. Run the backend initializer to set your Go module, database name and Redis namespace **before generating credentials for a new project**.
3. Add business modules to the appropriate HTTP boundary, declare their permissions and add versioned Goose migrations.

See [Frontend guide](docs/frontend.md), [Setup and customization](docs/getting-started.md#4-customize-the-template) and [Architecture](docs/architecture.md).

## Validation

For native development, use Go 1.26.12 or newer, a supported Node.js version (22.22.2+ on 22.x, 24.15.0+ on 24.x, or 26+), and the pnpm version declared by each frontend.

```sh
make test-env                    # configuration generation and upgrade tests (Python 3)
make check WEB=both              # Go format/vet/tests/build, both UI tests/builds
make -C gin-admin-api schema-review
```

Install frontend dependencies with `pnpm install --frozen-lockfile` in each frontend directory before running the native checks. The generated [schema overview](gin-admin-api/docs/schema-review.sql) is for inspection only; apply the individual Goose migrations, not the overview.

## Documentation

| Guide | What it covers |
| --- | --- |
| [Getting started](docs/getting-started.md) | Compose, native development, environment configuration, migrations, customization, deployment guidance |
| [中文使用指南](docs/getting-started.zh-CN.md) | Chinese setup and development guide |
| [Architecture](docs/architecture.md) | HTTP boundaries, backend modules, authorization, session rules, data model |
| [Frontend guide](docs/frontend.md) | Choosing and extending the React or Vue implementation |
| [Localization](docs/i18n.md) | Locale preferences, translating built-in labels and maintaining the shared catalog |
| [Admin OpenAPI](gin-admin-api/api/openapi/admin.yaml) · [App OpenAPI](gin-admin-api/api/openapi/app.yaml) | API contracts |
| [Backend](gin-admin-api/README.md) · [React](react-admin-web/README.md) · [Vue](vue-admin-web/README.md) | Component-level notes |
| [Authentication details (中文)](gin-admin-api/docs/authentication.md) | Session and authentication implementation details |
| [Third-party notices](THIRD_PARTY_NOTICES.md) | Third-party design references and notices |

The root Compose configuration is intended for **local development**. For deployment, configure production secrets, network restrictions, HTTPS, backup and migration procedures; see the setup guide. Keep real `.env` files and credentials outside version control.

## License and contribution

Original project code is available under the [MIT License](LICENSE), copyright © 2026 lucaq. Third-party components and assets retain their respective licenses; see [third-party notices](THIRD_PARTY_NOTICES.md). See [CONTRIBUTING.md](CONTRIBUTING.md) for development and [SECURITY.md](SECURITY.md) for private vulnerability reporting.
