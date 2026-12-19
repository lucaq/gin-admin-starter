# Gin Admin Starter — Agent instructions

## Identify the project and choose the admin frontend

Before scaffolding, launching, or editing an admin UI, distinguish maintenance of this upstream starter from development of a derived business project.

- **Upstream starter:** preserve both React (`react-admin-web/`) and Vue (`vue-admin-web/`) as equivalent alternatives to the same Gin API. Shared behavior changes require corresponding implementations and validation in both clients. Use `WEB=both` for full validation.
- **New derived project:** read [Frontend selection](docs/frontend.md#frontend-selection-for-a-derived-project) before starting work that depends on the UI choice. If the user has not selected a frontend, ask once: "Which admin frontend should this project use: React + Ant Design, Vue + Element Plus, both, or API only?" Explain the choices briefly and recommend one when project requirements justify it. A request to compare/demo both is not a permanent selection. Wait for confirmation before initializing or implementing frontend-specific business features; independent backend work may proceed.
- **Existing derived project:** read its recorded selection in its root `AGENTS.md`, Makefile default, startup/deployment configuration and existing source. Follow an explicit, consistent selection; ask only if evidence is missing or conflicting, or the user requests a switch. The existence of both template directories is not evidence that the project uses both.
- **Record the decision:** in the derived project only, record `Admin frontend: react | vue | both | none` (one actual value) in its root `AGENTS.md` and align its `WEB ?=` Makefile default and deployment configuration. Confirm or review any proposed changes to existing deployment scope before applying. Start and check with explicit `WEB=<selection>`. Do not copy business pages into an unused frontend. Ask separately whether to keep or remove its source before pruning; if authorized, follow [optional pruning](docs/frontend.md#optional-pruning-in-a-derived-project). Keep both alternatives in the upstream starter. `none` means API-only, not a permanent ban on adding a frontend later.
- **Start safely:** for a fresh database use `make setup WEB=<selection>` (interactively create the first administrator); for configured projects use `make up WEB=<selection>`. Review [Getting started](docs/getting-started.md) first. A bare `make up` in the upstream template starts both; selecting one does not stop the other if already running. Never invent or expose credentials.

## Engineering rules

- This is an upstream template for reusable admin infrastructure. The API is `gin-admin-api/`. Implement, test and document reusable user management, authentication, CAPTCHA, RBAC, menus, dictionaries, organization, audit, configuration, initialization and deployment features here before selectively syncing changes downstream.
- When syncing a derived project, preserve its Go module, brand, project names, business modules, environment configuration and migration history. Apply file-level changes; never overwrite the whole project.
- Keep application-specific membership, pricing, order and payment features in derived projects unless the owner explicitly decides to generalize them into the starter.
- For behavior changes update applicable backend, frontend(s), OpenAPI, environment examples, documentation and tests. In the upstream starter maintain both frontend implementations; in a derived project follow its confirmed frontend selection. Explain non-applicable components in the handoff.
- Inspect callers and existing conventions before editing. Run relevant formatting, static checks, tests and builds, and review the modified file list.
- Keep passwords, tokens, production connection details and real user data out of version control. Preserve authentication, authorization, input validation and fail-closed behavior.
