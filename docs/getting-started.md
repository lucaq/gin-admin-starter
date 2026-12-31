# Getting started

[Back to README](../README.md) · [简体中文](getting-started.zh-CN.md)

This guide uses the repository root as the working directory unless a command says otherwise. Choose either frontend; both talk to the same admin API.

## 1. Local development with Compose

Prerequisites: Docker Desktop or Docker Engine with Compose v2, Make, POSIX shell, OpenSSL. Use WSL on Windows. Docker must be running before launching services.

For a fresh checkout with a new local database:

```sh
make setup WEB=vue
```

Set `WEB=react` for React, `WEB=both` for both, or `WEB=none` for the API alone. Setup asks for an administrator password in the terminal. There is no default password. Log in as `admin` (or the username supplied with `USERNAME=...`), complete the required password change, then sign in again. The interface defaults to English; switch to Simplified Chinese from the login page or admin header. Your locale selection is remembered locally.

Equivalent individual commands, useful when setup was interrupted:

```sh
make init
make deps
make migrate-up
make admin-bootstrap USERNAME=admin NICKNAME=Administrator
make up WEB=vue
```

Run `admin-bootstrap` only once per database. Skip `make init` if you already have root/backend configuration; never remove a data volume to restart setup. The first build and dependency installation may take some time. `make up` and `make deps` wait for health checks (`WAIT_TIMEOUT=420` seconds by default).

Default URLs: Vue `http://localhost:5173`, React `http://localhost:5174`, API `http://localhost:8080`. The local ports all bind to `127.0.0.1`. Frontend development servers proxy `/api` requests to the backend. Air and Vite reload changes during local development.

The API alone never starts a Worker. Follow [Worker setup and examples](worker.md) to run a scheduled report. Open the [task center](task-center.md) as a super administrator to trace the report, inspect consumer receipts and check Worker heartbeats. Management writes are disabled by default.

### Common commands

| Command | Purpose |
| --- | --- |
| `make help` | Show available root targets and options |
| `make up WEB=react` | Start API and selected UI; default WEB=both |
| `make ps` | List project services |
| `make logs WEB=react` | Follow API and selected UI logs |
| `make migrate-status` | Inspect migration versions |
| `make migrate-up` | Apply pending migrations |
| `make member-create USERNAME=testmember` | Create a member interactively in the configured local database |
| `make down` | Stop the project, preserving its volumes |
| `make config-check` | Validate Compose configuration without printing secrets |

Do not use `docker compose down -v` unless you deliberately want to delete that project's database, Redis and dependency-cache volumes. Selecting a frontend does not stop any other frontend that is already running.

### Selecting services directly with Docker Compose

Use the root Makefile for first setup, since it generates credentials, migrates the database and prompts for the first administrator. Once initialized, the equivalent service choices are:

| Selection | Make command | Direct Compose command |
| --- | --- | --- |
| React | `make up WEB=react` | `docker compose up -d --wait api react-web` |
| Vue | `make up WEB=vue` | `docker compose up -d --wait api vue-web` |
| Both | `make up WEB=both` | `docker compose up -d --wait api react-web vue-web` |
| API only | `make up WEB=none` | `docker compose up -d --wait api` |

Run these at the root with the initialized default `.env` and built-in databases; for custom configurations use the Makefile's explicit environment/external options. A bare `docker compose up` or the upstream `make up` selects both frontends. Choosing one does not stop the other already running. If explicitly switching and the other client should stop, use `docker compose stop vue-web` (or `react-web`); this does not delete database volumes.

For AI-assisted project creation or reuse, follow [the frontend selection workflow](frontend.md#frontend-selection-for-a-derived-project) before choosing a UI. For a confirmed derived project, use its recorded selection consistently.

## 2. Environment configuration

| File | Used by |
| --- | --- |
| `.env` (root) | Docker Compose |
| `gin-admin-api/.env` | Native Go development |
| `gin-admin-api/.env.test`, `.env.production` | Explicit backend test/production environments |
| `react-admin-web/.env`, `vue-admin-web/.env` | Frontend branding/API configuration |

New repositories use `make init` (or `./scripts/init-env.sh`) to generate local credentials and missing frontend config. Existing frontend configuration is preserved. The root and native backend configurations share the generated local database, Redis and signing credentials; file permissions are restricted. Do not copy the empty secret fields in `.env.example` and expect the stack to start.

Keep real environment files and secret values out of Git. Frontend `VITE_*` values are exposed to browser code; do not put service or database secrets in them.

### Existing local configurations

Python 3 is required for these maintenance helpers, but not for a fresh Compose setup:

```sh
python3 scripts/upgrade-env.py --dry-run
make upgrade-env
make config-check
make init-native     # only create the missing native Go configuration
```

The upgrader adds missing member JWT and Redis credentials; it never rotates or overwrites existing database credentials. Explicit empty values, duplicate/non-literal settings and external Redis credentials require manual review. For existing Redis data, configure other local clients to use the password before deliberately restarting the service. If you already have a backend `.env`, the native generator leaves it untouched. A custom external datastore requires explicit native configuration.

Root Compose commands may use `ENV_FILE=.env.test`, for example `make config-check ENV_FILE=.env.test`. The native backend selects a configuration independently using `ENV=test` or `ENV_FILE=/absolute/path/to/file` from its own directory.

### External MySQL and Redis

Initialize local config, then set the actual external connection parameters in the root `.env` (placeholders below are descriptive, not credentials):

```dotenv
COMPOSE_DB_DSN='user:password@tcp(db-host:3306)/database?charset=utf8mb4&parseTime=true&loc=UTC'
COMPOSE_REDIS_ADDR='redis-host:6379'
COMPOSE_REDIS_USERNAME=''
COMPOSE_REDIS_PASSWORD='actual-external-password'
COMPOSE_REDIS_DB=0
```

From a container, use `host.docker.internal` for a service on the host rather than `127.0.0.1`. Keep access restricted to trusted networks. Preserve the generated local fields required for Compose interpolation even when the built-in services are not used.

Only against an explicitly intended development/test database:

```sh
make migrate-up EXTERNAL=1
# New database only:
make admin-bootstrap EXTERNAL=1 USERNAME=admin NICKNAME=Administrator
make up EXTERNAL=1 WEB=vue
```

`EXTERNAL=1` skips starting the built-in MySQL and Redis services. It does not skip database migration, so check the configured destination before running migration or bootstrap.

## 3. Native development

Host tools: Go 1.26.12 or a compatible newer release, supported Node.js 22.x >=22.22.2 / 24.x >=24.15.0 / >=26.0.0, and each frontend's declared pnpm version (Corepack recommended). Use Docker for local datastores or supply your own explicitly configured development MySQL and Redis.

Fresh project (root):

```sh
make init
make deps
```

If the root configuration already exists, skip `make init`, run `make upgrade-env` if needed and `make init-native` to create a missing backend configuration. Adjust the native port/connection settings manually when using external services.

Backend (separate terminal):

```sh
cd gin-admin-api
go mod download
make migrate-up
# New database only:
make admin-bootstrap USERNAME=admin NICKNAME=Administrator
make run
```

Frontend (another terminal), choose one:

```sh
cd vue-admin-web
test -f .env || cp .env.example .env
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

or:

```sh
cd react-admin-web
test -f .env || cp .env.example .env
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

Both management UIs use the real API. No runtime mock server is included. See [Frontend guide](frontend.md).

## 4. Customize the template

### Track upstream changes

Before copying the starter or replacing its Git history, run these commands in the **original, clean starter checkout**. Save the full SHA even when the commit has a release tag.

```sh
git rev-parse HEAD
git tag --points-at HEAD
```

Add one section to the **derived project's** root `AGENTS.md`. The initializers leave this step to you or your coding agent. The example assumes a project copied from `v0.3.0` with React confirmed. Replace the values with your own. Move any existing frontend selection here and keep it current (`react`, `vue`, `both` or `none`). If the choice is pending, add that field after [confirmation](frontend.md#frontend-selection-for-a-derived-project).

```markdown
## Upstream Starter

- Repository: https://github.com/lucaq/gin-admin-starter
- Base version: v0.3.0
- Base commit: 993796bafd1cf9699070ddf6400f0b28127c634a
- Admin frontend: react
```

Use the source URL without credentials. Use an exact release tag for `Base version` or `untagged` for a verified commit with no release tag. For an archive, a shallow clone or an existing project, check the original download or import record against upstream history. Mark each unverified field `unknown`. A new repository's first commit, a nearby tag or today's latest release cannot establish the original baseline.

**Syncing changes later**

1. Read the baseline and sync history. Resolve the requested upstream target to a full SHA, e.g. `git rev-parse 'v0.3.0^{commit}'`. Compare upstream commits in a starter checkout, for example `git diff --stat v0.2.0 v0.3.0` for a project based on `v0.2.0`. Start from the last verified full sync if one exists. Review partial updates and local changes separately. If the baseline is unknown, compare the requested files directly and document the uncertainty.
2. Review release notes and dependencies. Adapt only the requested files and prerequisites to the chosen clients and API. Preserve local module paths, branding, business rules, permissions, environment and deployment settings. Check Goose history for version collisions and port schema changes to new local migrations when needed. Keep applied migrations intact.
3. Run the affected tests and builds with the project's confirmed `WEB` choice. Verify migrations on an isolated database. After validation, append a dated entry under `### Sync history` in the same section with the target tag and full SHA, scope, exceptions and checks passed. Keep both original base fields unchanged. Only a verified sync of all applicable components counts as a full sync.

For example, a project based on `v0.2.0` that adopts only the Worker documentation can record the following after checking the links.

```markdown
### Sync history

- YYYY-MM-DD | v0.3.0 (993796bafd1cf9699070ddf6400f0b28127c634a) | Partial: Worker guides only | Task center omitted | Links checked
```

### Run the initializers

For a new derived project, run the backend initializer **before generating local credentials**. From the root:

```sh
make -C gin-admin-api init-project \
  MODULE=example.com/acme/admin-api NAME='Acme Admin API' \
  DATABASE_NAME=acme_admin REDIS_PREFIX=acme_admin: DRY_RUN=1
```

Review the affected files; remove `DRY_RUN=1` to apply. This changes the module/import paths, application names, database and Redis defaults and realm identifiers in the corresponding examples/configuration defaults. It does not migrate an existing database or rewrite real environment credentials. The backend directory remains `gin-admin-api/`.

For the selected frontend:

```sh
cd vue-admin-web   # or react-admin-web
pnpm init:project -- --name 'Acme Admin' --package-name acme-admin-web --short-name 'ACME' --mark AC
```

Use `pnpm init:project -- --help` to see logo/favicon/customization options. Existing API addresses and other unrelated local environment settings are preserved. The actual logo or favicon file is optional.

Keep derived projects' business logic, names, environment configuration and migration history separate. For new modules, consult [Architecture](architecture.md), the [admin contract](../gin-admin-api/api/openapi/admin.yaml) and [app contract](../gin-admin-api/api/openapi/app.yaml).

## 5. Database and authentication

The only executable migration source is [gin-admin-api/migrations](../gin-admin-api/migrations/). Goose tracks applied versions in `goose_db_version`. Add new versions rather than rewriting a published migration. Use `make migrate-up` or the native backend target; check `make migrate-status` first for an existing database.

[Schema overview](../gin-admin-api/docs/schema-review.sql) is generated for inspection and export. It is commented out deliberately. Do **not** execute it or manually insert migration version rows.

```sh
make -C gin-admin-api schema-review
```

This is offline and does not need a database. Admin login requires the one-time CAPTCHA and independent admin credentials. Member creation is a trusted administrative command, not public registration. See [Architecture](architecture.md) and [authentication details (中文)](../gin-admin-api/docs/authentication.md).

## 6. Testing and deployment

With frontend dependencies installed and native tools available:

```sh
make test-env
make check WEB=both
```

Root check verifies Go formatting, vet, tests and build; selected frontend tests/builds and React lint. Some Go integration tests require an explicit isolated Redis endpoint; never point those tests at live data. See [backend notes](../gin-admin-api/README.md).

The root Compose stack and Air/Vite are development tooling, not a production deployment specification. For production:

- Configure `APP_ENV=production`, distinct strong admin/member JWT secrets, actual database and Redis credentials. Public development defaults are rejected.
- Restrict data services to trusted networks, expose the API/UI through HTTPS, configure allowed origins and trusted reverse proxies appropriately.
- Back up and verify the target database, apply versioned migrations, then deploy the compiled backend binary under an appropriate supervisor (e.g. systemd or PM2). Build and serve the selected frontend's static `dist/` assets behind the proxy.
- Check `/healthz` for liveness and `/readyz` for dependency readiness. Do not expose internal health and datastore ports directly to the internet.

The backend includes [a PM2 update script](../gin-admin-api/scripts/deploy.sh) for teams already using that process. Review its environment and repository pull, migration and process effects before executing it; it is not a universal unattended deployment or rollback procedure.

Return to the [README](../README.md).

## Upgrading to v0.4

Read the [authorization upgrade guide](security-upgrade.md). Drain old API writers and prevent restarts, rehearse migration on a backup and check `/readyz/admin` before switching admin clients. Preserve unsaved forms for manual comparison.
