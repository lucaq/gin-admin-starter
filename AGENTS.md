# Gin Admin Starter — Agent instructions

## Identify the project and choose the admin frontend

Before scaffolding, launching, or editing an admin UI, distinguish maintenance of this upstream starter from development of a derived business project.

- **Upstream starter:** preserve both React (`react-admin-web/`) and Vue (`vue-admin-web/`) as equivalent alternatives to the same Gin API. Shared behavior changes require corresponding implementations and validation in both clients. Use `WEB=both` for full validation.
- **New derived project:** read [Frontend selection](docs/frontend.md#frontend-selection-for-a-derived-project) before starting work that depends on the UI choice. If the user has not selected a frontend, ask once: "Which admin frontend should this project use: React + Ant Design, Vue + Element Plus, both, or API only?" Explain the choices briefly and recommend one when project requirements justify it. A request to compare/demo both is not a permanent selection. Wait for confirmation before initializing or implementing frontend-specific business features; independent backend work may proceed.
- **Existing derived project:** read its recorded selection in its root `AGENTS.md`, Makefile default, startup/deployment configuration and existing source. Follow an explicit, consistent selection; ask only if evidence is missing or conflicting, or the user requests a switch. The existence of both template directories is not evidence that the project uses both.
- **Record the decision:** in the derived project only, record `Admin frontend: react | vue | both | none` (one actual value) in its root `AGENTS.md` and align its `WEB ?=` Makefile default and deployment configuration. Confirm or review any proposed changes to existing deployment scope before applying. Start and check with explicit `WEB=<selection>`. Do not copy business pages into an unused frontend. Ask separately whether to keep or remove its source before pruning; if authorized, follow [optional pruning](docs/frontend.md#optional-pruning-in-a-derived-project). Keep both alternatives in the upstream starter. `none` means API-only, not a permanent ban on adding a frontend later.
- **Start safely:** for a fresh database use `make setup WEB=<selection>` (interactively create the first administrator); for configured projects use `make up WEB=<selection>`. Review [Getting started](docs/getting-started.md) first. A bare `make up` in the upstream template starts both; selecting one does not stop the other if already running. Never invent or expose credentials.

## Upstream history in derived projects

- When creating a derived project, reconstructing its origin or syncing changes, follow [Track upstream changes](docs/getting-started.md#track-upstream-changes). Keep one `Upstream Starter` section in the derived project's root `AGENTS.md`. Record the source repository, original tag and full commit SHA alongside the confirmed frontend. Use `unknown` for unverified source fields.
- For an upstream comparison or sync, follow the [Upstream sync guide](docs/upstream-sync.md) ([简体中文](docs/upstream-sync.zh-CN.md)). Pin the upstream target, read the baseline and previous syncs, and classify differences against current local behavior. By default, return a plan and wait for confirmation before editing. Proceed directly within any implementation scope already authorized.
- Adapt approved changes file by file. Never overwrite the whole project. Preserve the derived project's Go module, brand, names, business logic, deployment choices, environment and migration history. Append only verified syncs to `Sync history`. Keep the original baseline intact. A partial sync never advances the comparison point for other modules.

## Background jobs, schedules and task center

- For asynchronous work, retries, transactional events or Cron, start with the [Worker guide](docs/worker.md) and [task center guide](docs/task-center.md). Reuse [jobs](gin-admin-api/internal/modules/jobs/) and the [scheduler](gin-admin-api/internal/platform/scheduler/). The API and Worker are separate processes. Register handlers, consumers and schedules in [registerTasks](gin-admin-api/internal/bootstrap/tasks.go). Keep business handlers idempotent across retries and lease takeover.
- Submit a single job with `Queue.Submit`. For atomic domain changes use `Queue.Transaction`, `jobs.Accept` and `jobs.Enqueue` or `jobs.Emit` in the same transaction. MySQL owns task state. Redis Streams wake Workers after commit. Reconcile an uncertain external result using the original reference.
- Extend [taskcenter](gin-admin-api/internal/modules/taskcenter/) through `configureCenter` in the same registration file. Map business scopes and allowed actions explicitly. Preserve the default `TASK_CENTER_WRITES=false`, permission checks, command idempotency and audit history. The admin route is `/api/admin/v1/tasks` with `task:*` permissions. The existing `/jobs` and `job:*` refer to staff positions.
- Update the [Admin OpenAPI](gin-admin-api/api/openapi/admin.yaml) and applicable [React](react-admin-web/src/tasks/) and [Vue](vue-admin-web/src/tasks/) views together. For queue, scheduler or task center changes run `make test-worker` in addition to the normal checks. It uses disposable MySQL and Redis instances.

## Engineering rules

- This is an upstream template for reusable admin infrastructure. The API is `gin-admin-api/`. Implement, test and document reusable user management, authentication, CAPTCHA, RBAC, menus, dictionaries, organization, audit, configuration, initialization and deployment features here before selectively syncing changes downstream.
- For upstream releases, follow the [release policy](CONTRIBUTING.md#releases). Routine documentation and maintenance changes go through normal CI without a new tag or Release.
- Keep application-specific membership, pricing, order and payment features in derived projects unless the owner explicitly decides to generalize them into the starter.
- For behavior changes update applicable backend, frontend(s), OpenAPI, environment examples, documentation and tests. In the upstream starter maintain both frontend implementations; in a derived project follow its confirmed frontend selection. Explain non-applicable components in the handoff.
- Inspect callers and existing conventions before editing. Run relevant formatting, static checks, tests and builds, and review the modified file list.
- Keep passwords, tokens, production connection details and real user data out of version control. Preserve authentication, authorization, input validation and fail-closed behavior.

## Authorization and staff edits

- Read [the upgrade guide](docs/security-upgrade.md) before extending staff, role, menu or department writes. Keep the revision guard, session invalidation, projection and critical success audit in one transaction. Do not run an old API alongside a migrated database.
- Preserve the decimal-string `edit_revision` captured when the editor opens. Never replay a stale mutation or replace the draft version during list refresh. Mark passive task reads with `X-Request-Mode: background`.
- Run `make test-authz` for authorization changes and `make test-worker` for task changes. Preserve the separate member realm and shared vs admin readiness probes.
