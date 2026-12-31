# Frontend development guide

Gin Admin Starter includes two administrator interfaces for the **same** Gin API and permission model. They are alternatives, not separate services that must both run. A project can use either frontend or maintain both.

## Choose an interface

| | React | Vue |
| --- | --- | --- |
| Directory | [`react-admin-web`](../react-admin-web/) | [`vue-admin-web`](../vue-admin-web/) |
| UI | React 19, Ant Design 6 | Vue 3, Element Plus |
| State | Zustand | Pinia |
| Routing | React Router | Vue Router |
| Development URL | http://localhost:5174 | http://localhost:5173 |
| Package manager | pnpm 11.19.0 | pnpm 11.16.0 |

Both provide administrator login and image CAPTCHA, role and permission management, organization data, dictionaries, user self-service, sessions, and audit views. Choose the framework that best fits your team. The interfaces default to English, with a locally remembered Simplified Chinese option. Both expose a language switch on the login page and in the admin header. See [Localization](i18n.md) for translating built-in labels without changing stored values. The project does not include runtime mock APIs or a built-in customer app. The separate customer-facing API is described in [the app OpenAPI contract](../gin-admin-api/api/openapi/app.yaml).

## Frontend selection for a derived project

Both clients offer the same core management capabilities and use the same API, data and permissions. Neither is a required dependency of the other. Prefer the framework already used by your team or downstream project; React + Ant Design fits React teams, Vue + Element Plus fits Vue teams. Vue also supports an independent light/dark setting in this release. There is no universal winner.

| Project intent | Selection | Scope |
| --- | --- | --- |
| React business project | `react` | React client and shared API |
| Vue business project | `vue` | Vue client and shared API |
| Compare the two or maintain both | `both` | Both clients and shared API |
| API-only project | `none` | Shared API; no management client |

**AI-assisted development workflow:**

1. Identify whether this is the upstream template or an existing/new derived project. Upstream maintenance keeps both frontends working. For an existing derived project, inspect its recorded selection, startup/deployment configuration and existing business pages. If the evidence is consistent, reuse it without asking again; two directories alone do not establish a choice.
2. For a new project with no confirmed choice, ask the owner before scaffold or frontend-specific business implementation: "Which admin frontend should we use: React + Ant Design, Vue + Element Plus, both, or API only?" If requirements suggest one, recommend it and explain why. If existing evidence conflicts, ask which selection to retain. While waiting, work on independent backend requirements if authorized. Do not interpret a request to preview both as a commitment to maintain both.
3. After confirmation, record one actual value (e.g. `Admin frontend: react`) in the [Upstream Starter section](getting-started.md#track-upstream-changes) of the **derived project's** root `AGENTS.md`. Update the existing field if present. Align the root Makefile default (e.g. `WEB ?= react`) and startup/deployment configuration to that value. Leave the upstream default `WEB ?= both` intact. A one-off command override does not change the recorded choice.
4. Implement and test business pages only in the selected client(s), as well as the shared backend as applicable. Retain the unselected framework's source unless the owner authorizes removal. Explicitly use `WEB=<selection>` for startup and checks. The derived project can later add or switch frameworks only after an explicit decision; do not silently change an existing project's UI or deployment.
5. Completion: the choice is recorded; startup instructions, deployment configuration and actual business implementation agree; the relevant checks pass. Report any outstanding owner decision rather than claiming both variants were implemented.

### Optional pruning in a derived project

Keeping both source directories is fine: starting only the selected client does not install or run the other one. There is no automatic pruning or project generator. If the owner wants a smaller project, confirm whether to keep or remove the unused client separately from the framework selection. Perform removal only in the derived project, not in the upstream starter.

For example, after approval to keep React only:

- Review the unused `vue-admin-web/` directory for existing edits and preserve any needed files; then remove the authorized directory. The inverse applies for Vue-only.
- Remove the unused service and its unused named volume declarations from `compose.yaml`. Align the Makefile's `WEB` options/default, launch/log/check commands, and i18n/theme sync and consistency checks with the retained client.
- Update `scripts/init-env.sh`, `scripts/test_upgrade_env.py` and the frontend CI matrix to stop referencing the removed directory. Review environment examples, deployment scripts and any other references to that client.
- Personalize the root README and AGENTS.md, remove obsolete documentation links/screenshots, and retain the relevant API, migration and deployment documentation, MIT copyright notice and applicable third-party notices.
- Validate `make test-env`, `make i18n-check`, `make theme-check`, `make check WEB=react` and the initialized Compose configuration with `make config-check`; for Vue use `WEB=vue`. Confirm the remaining frontend can start against the API. If retaining neither client, adapt or remove the UI-only checks and keep backend validation.

Do not delete existing database volumes, real configurations or Git history as part of source pruning.

## Color palettes

Both interfaces use the same blue and green palette definitions (blue by default). Switch the palette on the login page or in the admin header. The choice is stored locally under each frontend’s configured storage prefix and is independent of language. Vue retains its independent light/dark setting; React remains light in this release. The palette updates the bundled starter logo and browser favicon as well as the interface. Custom brand images configured through `VITE_APP_LOGO` and `VITE_APP_FAVICON`, including replacements of the stock files, are preserved. The palette does not change business data or status meanings. Base brand accent colors are separate from higher-contrast primary action colors.

To change shared brand colors, edit [theme-palettes.json](theme-palettes.json), then run `make theme-sync` and `make theme-check` from the repository root. Each frontend receives a standalone copy, so its Docker build context stays independent. `make check` also checks for palette drift.

## Shared interface conventions

The two frontends use a consistent responsive visual system: a desktop split sign-in page that becomes a compact single-column form on narrow screens; collapsible navigation; a 56 px admin header; consistent page headings, card rounding and spacing; and matching color choices. React and Vue still use their own native component-library widgets and preserve their respective business-page behavior.

Both user-management views offer an organization tree for filtering loaded user records by department. This is a visual filter only; all server-side data scopes and permissions remain enforced by the API. Visited-page tabs are optional and disabled by default. Enable or disable them from the account menu in the header; the preference is remembered locally. Closing tabs does not delete records or change permissions. Vue additionally retains its light/dark setting.

## Run a frontend

Use the [root quick-start instructions](../README.md) to initialize the shared backend and create the first administrator. In Docker Compose development, select an interface from the repository root:

```bash
make setup WEB=react  # first setup; alternatively WEB=vue or WEB=both
make up WEB=react     # subsequent starts
```

Selecting an interface does not stop an already running alternative. Use `make down` when you need to stop the Compose project while preserving data.

For native frontend development against a running API, use Node.js 22.22.2+ (22.x), 24.15.0+ (24.x), or 26+, with the pnpm version declared in the selected frontend's `package.json`. For example, from the repository root:

```bash
cd react-admin-web  # or vue-admin-web
test -f .env || cp .env.example .env
pnpm install --frozen-lockfile
pnpm dev
```

The development server binds only to localhost by default. The Vite configuration proxies `/api` requests to `http://127.0.0.1:8080` unless `VITE_DEV_API_TARGET` is set. Compose supplies an internal API target automatically. `VITE_API_BASE_URL` defaults to `/api/admin/v1`; it identifies the administrator API, not the app API. Frontends need a reachable backend and do not fall back to fabricated responses.

## How menus and permissions work

Login and account restoration load the current administrator, their permissions, and the permitted menu tree from the backend. The backend owns role assignments, role hierarchy, data scope, and authorization; the frontend consumes its decisions.

A menu's `component` is an explicit registered component key, not an arbitrary import path. Directory nodes use `ParentView`. Action nodes carry permission codes such as `user:list` or `user:edit`; they are not standalone page components.

| Concern | React | Vue |
| --- | --- | --- |
| Route/component registry | [`src/router/menu.tsx`](../react-admin-web/src/router/menu.tsx) | [`src/router/dynamic.ts`](../vue-admin-web/src/router/dynamic.ts) |
| Route protection | [`src/router/AppRouter.tsx`](../react-admin-web/src/router/AppRouter.tsx) | [`src/router/index.ts`](../vue-admin-web/src/router/index.ts) |
| Authentication state | [`src/stores/auth.ts`](../react-admin-web/src/stores/auth.ts) | [`src/stores/modules/auth.ts`](../vue-admin-web/src/stores/modules/auth.ts) |
| Button visibility | [`Permission`](../react-admin-web/src/components/Permission.tsx) | [`v-permission`](../vue-admin-web/src/directives/permission.ts) |
| API adapter | [`src/api/admin.ts`](../react-admin-web/src/api/admin.ts) | [`src/api/admin.ts`](../vue-admin-web/src/api/admin.ts) |
| HTTP client | [`src/utils/request.ts`](../react-admin-web/src/utils/request.ts) | [`src/utils/request.ts`](../vue-admin-web/src/utils/request.ts) |

For example, display a control only when its action permission is granted:

```tsx
import { Permission } from "@/components/Permission";

<Permission code="user:edit">
  <button>Edit user</button>
</Permission>
```

```vue
<el-button v-permission="'user:edit'">Edit user</el-button>
```

The single-code form is consistent across both interfaces. The React helper treats an array as all required codes, while the Vue helper defaults to any matching code. Check the respective helper rather than assuming identical array semantics.

Hiding a route or button is a usability feature, not a security boundary. Every privileged API operation must enforce its action permission and resource scope on the server. Do not replace the server's `manageable` decisions or derive access rights from a visible menu.

## Add a business page

For a new inventory page, for example:

1. Implement and register the administrator backend endpoint under `/api/admin/v1`. Add an action permission such as `inventory:list` and enforce it with the server-side authorization middleware and appropriate data-scope checks. Update the [admin OpenAPI contract](../gin-admin-api/api/openapi/admin.yaml).
2. Add an `InventoryView` page under React's [`src/pages/`](../react-admin-web/src/pages/) or Vue's [`src/views/`](../vue-admin-web/src/views/).
3. Register the component key in the chosen frontend registry and in the backend [component allowlist](../gin-admin-api/internal/modules/system/service/menu.go). If maintaining both frontends, register equivalent pages in both. React's [menu editor](../react-admin-web/src/pages/system/MenusPage.tsx) has a component-options list; add the key there too. The Vue [menu editor](../vue-admin-web/src/views/system/menus/index.vue) accepts a component key as text.
4. Create the corresponding directory/menu/action nodes and assign the relevant nodes to roles. For repeatable new installations, introduce permission seeds with a new migration rather than rewriting already-applied migrations.
5. Add typed API calls and tests. Validate with an administrator role that has the intended access and one that does not; check both direct API access and UI visibility.

Use the existing `apiRequest` wrapper rather than constructing an unrelated Axios instance for authenticated calls. It handles the API response envelope, Bearer authentication, and session error transitions. In either frontend, a typed module can follow this pattern:

```ts
import { apiRequest } from "@/utils/request";

interface InventoryItem {
  id: number;
  name: string;
}

export function listInventory() {
  return apiRequest<InventoryItem[]>({
    method: "GET",
    url: "/inventory",
  });
}
```

This is an illustrative endpoint, not a built-in inventory feature. The URL is relative to `VITE_API_BASE_URL`; match your actual API contract and pagination model.

The administrator client performs a coordinated refresh on qualifying 401 responses; temporary dependency outages are not treated as a confirmed logout. Initial or reset passwords must be changed before management operations are allowed. See the [authentication notes](../gin-admin-api/docs/authentication.md) for the backend's access, refresh, and session rules.

## Customize the brand

In the frontend directory you plan to ship:

```bash
pnpm init:project -- --name "Inventory Admin" --package-name "inventory-react-admin"
# Use a distinct package name and storage prefix for a Vue variant if shipping both.
pnpm init:project -- --help
```

The initializer updates the package name, local and example branding fields, and the README title. Existing API, password-policy, and other non-brand settings in `.env` are retained. The public example is not populated from local configuration. Optionally use `--short-name`, `--mark`, `--description`, `--storage-prefix`, `--logo`, or `--favicon`; supply only images you are entitled to distribute. Brand assets are stored in `public/brand`.

Both applications use a configurable browser-storage prefix so deployments can isolate their local login state. Keep frontend values public: Vite exposes `VITE_*` configuration to browser bundles. Never place API secrets, database credentials, JWT signing keys, or private tokens in these variables. Configure `VITE_AUTH_PASSWORD_MIN_LENGTH` to match the server's policy; client validation does not override the server.

## Quality checks and production builds

From the chosen frontend directory:

```bash
pnpm typecheck
pnpm test
pnpm build
# React also provides pnpm lint.
```

The production build writes static files to `dist/`. Serve them with a production web server configured with SPA history fallback (for direct navigation to permitted routes) and a reverse proxy for the administrator API, or a correctly configured API URL and CORS policy. Use HTTPS in production. Vite's local development proxy and preview server are not production hosting.

For framework-specific commands, see the [React README](../react-admin-web/README.md) and [Vue README](../vue-admin-web/README.md). See [Vue third-party notices](../vue-admin-web/THIRD_PARTY_NOTICES.md) for its reference attribution.
