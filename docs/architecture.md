# Architecture

Gin Admin Starter has one Go module with two independently deployable processes, the Gin API and an optional Worker. React and Vue consume the same admin API. Customer applications use a separate identity realm.

## System overview

```mermaid
flowchart LR
    React["React admin UI"] --> Admin["/api/admin/v1"]
    Vue["Vue admin UI"] --> Admin
    Client["Customer app (bring your own)"] --> App["/api/app/v1"]
    subgraph API["Go / Gin API"]
        Admin --> AdminAuth["Admin authentication"]
        AdminAuth --> RBAC["Action permissions + data scope"]
        RBAC --> System["System module"]
        RBAC --> Center["Task center"]
        App --> Member["Member identity module"]
        Member --> Business["Future domain modules"]
        System --> Repo["Repositories / GORM"]
        Center --> Repo
        Member --> Repo
        Business --> Repo
        RBAC --> Authz["In-process Casbin enforcer"]
    end
    Repo --> MySQL[("MySQL")]
    AdminAuth --> Redis[("Redis")]
    Worker["Worker and scheduler"] -->|Claim jobs and persist outcomes| MySQL
    Worker -->|Stream notifications and election| Redis
    Member --> Redis
    System -. publish revision in MySQL .-> Authz
```

The shared HTTP router installs request IDs, recovery, access logging, trusted-proxy settings and CORS. `/healthz` is a liveness probe; `/readyz` checks MySQL and Redis. `/readyz/admin` also checks the current authorization revision. The API returns a common response envelope (`code`, `message`, optional `data` and `request_id`); successful no-content operations return HTTP 204.

| Boundary | Identity | What is included |
| --- | --- | --- |
| [Admin API](../gin-admin-api/api/openapi/admin.yaml) | Back-office employee | Login, profile/security, users, departments, staff positions, roles, menu/action permissions, dictionaries, task center, online sessions and operation logs |
| [App API](../gin-admin-api/api/openapi/app.yaml) | Customer/member | Login, token refresh, current identity, logout; account creation and status transitions through trusted server-side code |
| Customer UI | Not supplied | Build your own web, iOS, Android or mini-program client against the App API |

There is no public member registration endpoint or member-management admin screen in the starter. Admin and member accounts are independent; one realm's access token is not accepted by the other. Admin API summaries return raw names and stable identity codes (including department codes). The browser translates only known built-in display labels according to the selected locale; this does not modify stored values or permission decisions. See [Localization](i18n.md).

Start tracing the application from [bootstrap](../gin-admin-api/internal/bootstrap/app.go), the [shared router](../gin-admin-api/internal/transport/http/router.go), and the two route registrars: [admin](../gin-admin-api/internal/transport/http/admin/routes.go) and [app](../gin-admin-api/internal/transport/http/app/routes.go).

## Background work and the task center

1. **Submit.** A domain service can commit its changes together with a job or transactional event in MySQL. After commit a Redis Stream notification wakes waiting Workers. If a notification is lost, Workers check MySQL every 30 seconds by default. During Redis outages they poll more frequently and resume blocking reads on recovery.
2. **Execute.** [Worker processes](../gin-admin-api/internal/bootstrap/worker.go) claim jobs using row locks, renew leases and check ownership and generation before committing results. Handlers must tolerate repeat execution. Event consumers commit local effects and receipts together.
3. **Schedule.** The [scheduler](../gin-admin-api/internal/platform/scheduler/) uses Redis election and MySQL session locks for global plans, with MySQL fallback. Reliable plans commit the trigger, job and cursor together. Short local callbacks remain read-only in the admin UI.
4. **Operate.** The [task center](task-center.md) exposes admin-only reads and authorized commands under `/api/admin/v1/tasks`. Commands validate the current revision and save the management record with the change. After an uncertain response, recover the command with its original idempotency key.

Use the [Worker guide](worker.md) for submission and recovery. Register the Worker handler in `registerTasks` and its permitted admin actions in `configureCenter` in [bootstrap/tasks.go](../gin-admin-api/internal/bootstrap/tasks.go). The API never runs Worker handlers.

## Authorization and data scope

```mermaid
flowchart LR
    User["Admin employee"] --> Roles["Enabled roles"]
    Roles --> Permissions["Action permissions"]
    Roles --> Scopes["Role data scopes"]
    Permissions --> Casbin["Casbin action check"]
    Scopes --> Constraint["Aggregate allowed rows"]
    Casbin --> Decision["Protected operation"]
    Constraint --> Decision
```

Business authorization tables in MySQL are the source of truth. The service derives Casbin's in-memory user/role and role/permission policies and maintains a rebuildable `casbin_rule` database projection. If the local authorization projection cannot be rebuilt or published, administrative authorization checks fail closed rather than serving stale policies.

Route middleware checks declared permissions; applicable service and repository operations additionally enforce data scope. The frontend uses the same authorization data for its menu and button visibility, but hiding a UI control is not an access-control boundary.

| Data scope | Meaning |
| --- | --- |
| `ALL` | All applicable rows |
| `DEPT` | Employee's primary department |
| `DEPT_AND_CHILDREN` | Primary department and its descendants |
| `SELF` | Employee's own rows where applicable |
| `CUSTOM` | Selected department IDs |

Scopes from enabled roles are combined as a union; `ALL` supersedes the other constraints. The built-in super administrator has explicit full access (subject to the authentication and readiness checks). Smaller numerical role levels have greater authority. Management services validate role assignment and delegation against the acting employee's own authority; custom domain operations must still enforce their own action permission and row/resource rules.

See [scope aggregation](../gin-admin-api/internal/modules/system/scope/scope.go), [data-scope service](../gin-admin-api/internal/modules/system/service/data_scope.go), [role service](../gin-admin-api/internal/modules/system/service/roles.go), [authorization middleware](../gin-admin-api/internal/transport/http/middleware/authorization.go), and [policy rebuilding](../gin-admin-api/internal/modules/system/service/authorization.go).

## Identity and session lifecycle

Each realm uses HS256 access JWTs with distinct signing secrets and audiences. The token identifies the user and session. Requests also validate the current account and server-side session, so a valid signature by itself cannot restore a revoked login. JWT validation permits a 30-second clock-skew leeway; session expiry or revocation can still reject the request immediately.

| Policy (defaults) | Admin | Member |
| --- | --- | --- |
| Access token | 15 minutes | 1 hour |
| Session expiry | 30 minutes idle, at most 24 hours from initial login | 90 days since the last successful refresh; rolling, no fixed absolute cap |
| Server-side session | MySQL `admin_sessions` plus matching Redis key | Redis per-session key plus membership in a per-user expiry index |
| Persistent account | MySQL `admin_users` | MySQL `app_members` |
| Multi-device login | Independent sessions | Independent sessions |
| Explicit logout | Set database `revoked_at`; delete current Redis key | Delete current Redis session key and its index entry |

- Refresh tokens are random opaque values; only their SHA-256 digests are retained server-side. Refresh rotates the digest rather than extending the access JWT. An old access JWT may remain usable until its own expiry if the session still qualifies.
- Both realms reject reused refresh tokens and revoke the corresponding session when an existing active session receives a refresh-token digest mismatch. Concurrent refreshes must be serialized by the client; a late or repeated refresh is not guaranteed to succeed. If the server rotates the token but the response is lost, the user may have to sign in again.
- Ordinary authenticated admin requests update `last_seen_at`. Token rotation and `X-Request-Mode: background` polling leave it unchanged. Admin expiry is checked against both the original expiry and current absolute/idle policy. Password/status/role changes invalidate affected admin sessions through database auth-version/session checks. Initial or reset passwords are restricted server-side to the minimal self-service flow until changed.
- Member refresh checks account state under a database row lock and atomically compares/replaces the Redis digest, extending its TTL. If the session key or the per-user index entry is missing, access and refresh fail closed.
- Member status changes must go through `member.Service.SetStatus`. Disabling marks the account disabled and attempts to remove all indexed sessions; if Redis cleanup fails the disable still commits and the caller gets an availability error. Re-enabling requires successful session cleanup first. Requests that already passed authentication are not forcibly interrupted.
- Session invalidity and expired/revoked credentials return HTTP 401 on authenticated or refresh requests; unavailable authentication dependencies return HTTP 503. The clients should not interpret a transient failure as logout.

Admin login uses a one-time, short-lived arithmetic image challenge (Redis stores an HMAC digest, not the answer) and account-level failed-login lockout. Member login uses IP and account rate limits in Redis (HTTP 429 when exceeded). The two admin UIs refresh on demand, coordinate concurrent refreshes within a tab and across tabs sharing a remembered session when Web Locks are available, and clear local credentials on a definitive failed refresh—not on dependency outages.

Source: [token signing](../gin-admin-api/internal/platform/auth/token.go), [admin auth service](../gin-admin-api/internal/modules/system/service/auth.go), [member auth service](../gin-admin-api/internal/modules/member/auth.go), [member session store](../gin-admin-api/internal/platform/session/member.go), [detailed authentication notes (Chinese)](../gin-admin-api/docs/authentication.md).

## Database lifecycle

MySQL is initialized and upgraded through versioned [Goose migrations](../gin-admin-api/migrations). They cover the core administrative schema and policy projection, system seed data, monitoring permissions, dictionaries, the member account table, durable jobs and scheduling. The [optional Worker](worker.md) runs in a separate process. The member session store intentionally does not create a MySQL member-session table.

Use `make migrate-up` and `make migrate-status` in the backend (or the documented Compose commands). Goose tracks applied migration versions, so do not combine, renumber, or rewrite already released migrations. Add a new numbered migration for schema changes. Create the first administrator explicitly after migration; seed data does not constitute a default administrator password.

The generated [schema review SQL](../gin-admin-api/docs/schema-review.sql) is a readable overview—not an import file. Its SQL is intentionally commented out to prevent bypassing Goose's version tracking. Regenerate it with `make -C gin-admin-api schema-review`.

See the [migration command](../gin-admin-api/cmd/migrate/main.go) and [backend database notes](../gin-admin-api/README.md#数据库结构与迁移).

## Extending the backend

Organize implementation by business domain, not by caller type. For example, a future product module could share model, repository and transactional business rules while separating employee and member operations:

```text
gin-admin-api/internal/
  bootstrap/                # Build dependencies and register modules
  transport/http/
    admin/                  # /api/admin/v1
    app/                    # /api/app/v1
    middleware/             # Authentication, permissions, audit, logging
    response/               # Response envelopes
  modules/
    system/                 # Existing back-office features
    member/                 # Existing member identity
    jobs/                   # Durable queue, leases, transactional events and receipts
    taskcenter/             # Admin queries, scoped commands and management records
    product/                # Example only: not included
      model/
      repository/
      service/admin.go
      service/app.go
      handler/admin.go
      handler/app.go
  platform/                 # Database, Redis, JWT, Casbin, logging, health
```

1. Define the models, repository and application use cases in a new domain module under `internal/modules`.
2. Construct dependencies in `bootstrap/app.go`.
3. Register employee-only routes through `admin.Dependencies.Modules`. These routes receive admin authentication and authorization-readiness middleware, but must declare their own action permissions, data-scope checks and operation auditing where applicable.
4. Register customer public routes through `app.Dependencies.PublicModules`, and member-only routes through `AuthenticatedModules`. Check resource ownership in the domain service using the member principal. Do not reuse the admin principal in customer routes.
5. Add the new endpoints to the appropriate OpenAPI contract, append migrations if needed, and test access denial as well as successful operations.

For more detail, see the [existing backend module notes (Chinese)](../gin-admin-api/docs/backend-architecture.md).

## Deployment boundaries

- Compose is intended for local development. The sample configuration binds published host ports to loopback by default; do not expose dev servers or unauthenticated infrastructure publicly.
- Generate local secrets with `scripts/init-env.sh`; never commit real environment files. Production requires independent JWT secrets and non-default database/Redis credentials. Use HTTPS and a restrictive CORS/proxy configuration.
- Multiple APIs share a single authoritative MySQL writer. Each protected request checks its authorization revision. The five-second monitor also recovers readiness. See [authorization and rollout](security-upgrade.md) before upgrading or extending the API.
- Admin tokens are stored in browser local or session storage, depending on the "remember me" choice. This design requires strong XSS protections; an HttpOnly-cookie scheme is not supplied. Production mobile clients should use platform secure storage.
- Audit records are written for instrumented admin mutations; login records are separate. Extend auditing for your own domain endpoints and monitor audit write failures. The starter does not guarantee compliance or production readiness without application-specific review and tests.
