# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project documentation

`_docs/` is the design source of truth, in Chinese: `需求文档.md` (product requirements), `详细设计.md` (API, data model, authorization and cache contracts), `架构设计.md` (component boundaries, locking and deployment), `技术栈选型.md` (pinned versions). UI text and API error messages are Chinese; code comments are English.

## Commands

Backend, from the module root:

- `go build ./...`, `go vet ./...`, `go test ./...`
- Single test: `go test ./internal/httpapi -run TestAuthenticationFlow -v`
- Format: `gofmt -w <file.go>`
- `go run ./cmd/zelior migrate`, then `go run ./cmd/zelior` (listens on `127.0.0.1:8090`; `migrate` requires only database config)
- The authentication integration test is skipped unless both `ZELIOR_TEST_DATABASE_URL` and `ZELIOR_TEST_REDIS_ADDR` are set. It migrates the target database, so point it at a fresh test database.
- Config loads `configs/config.toml`, then optional `configs/config.local.toml` (gitignored); `ZELIOR_CONFIG` replaces both, and `ZELIOR_*` environment variables override. Non-migration startup requires `ZELIOR_JWT_SECRET` of at least 32 bytes and a valid `http.public_origin`.

Frontend, from the repository root:

- `pnpm --dir frontend dev` — Vite on port 5173, proxying `/api/v1` to `http://localhost:8090`; the proxy rewrites the `Origin` header to the backend origin because the API rejects other origins.
- `pnpm --dir frontend build` (`tsc -b && vite build`), `pnpm --dir frontend lint`, `pnpm --dir frontend typecheck`, `pnpm --dir frontend format`

The Go server serves the management API and health probes. The React app is built separately into `frontend/dist`.

## Backend architecture

`cmd/zelior/main.go` calls `app.Execute` in `internal/app/command.go`. The migration command runs through `migrate.go`, and API startup uses `server.go` and `dependencies.go`. The app manages HTTP and cache job shutdown. Routes are mounted in `internal/httpapi/router.go`.

Layer boundaries:

- **`internal/httpapi`** is transport only: Gin middleware (security headers, `X-Request-ID`, access logging, panic recovery), health probes, per-resource `RegisterX` functions, request validation and error mapping. `protect` only authenticates (JWT, Redis session, DB account state); it does not authorize. `protectWrite` wraps write handlers and records a FAILURE operation log after a non-2xx response. JSON binding enforces same-origin, `application/json`, and body-size limits.
- **`internal/system`** owns business logic, SQL, authorization and audit. A write transaction calls `lockPolicy`/`lockPolicyShared`, then `auth.Authorize(tx, account, permissionCode)`, then mutates, bumps `version`, and writes the SUCCESS audit with `auditWrite` in the same transaction. Reads go through `readAuthorized`, a repeatable-read read-only transaction that authorizes and reads the same snapshot. Do not move authorization into handlers.
- **`internal/auth`** holds Argon2id password hashing, HS256 JWT issuance/validation (`sub`, `sid`, issuer `zelior`, audience `zelior-admin`), Redis sessions with idle and absolute TTLs, `session_version` invalidation, the Redis login limiter, and `Authorize`. Casbin is constructed per check from the active role→menu grants in PostgreSQL; `EnabledMenusCTE` excludes disabled nodes and disabled subtrees, and the `SUPER_ADMIN` role bypasses checks.
- **Policy serialization:** `internal/system/policy_lock.go` uses PostgreSQL advisory-lock key `(0x5A454C49, 1)`. Role/menu/user-role policy changes take the exclusive lock; ordinary protected writes take the shared lock. Both acquire the lock before re-checking authorization, so withdraw-vs-write races resolve consistently. Preserve this lock-then-authorize ordering in new code.
- **`internal/cache`** is a generation-token side cache used only for parameters and dictionaries. Admin list/detail endpoints read PostgreSQL directly. Writes enqueue a row in `sys_business_cache_pending` in the business transaction and publish after commit; a background job drains the queue every 5 seconds and startup warms keys. Redis failures fall back to PostgreSQL. Use `cache.Read`/`cache.Sync` instead of raw Redis GET/SET.
- **`internal/rediskey`** centralizes Redis key formats; account and IP values are hashed in login-limit keys.
- **`migrations/`** are embedded goose SQL files with sequential numeric prefixes. Readiness fails while migrations are pending. Add a new numbered file rather than editing an applied migration.

## API conventions

- All business routes live under `/api/v1`. Successful responses are `{"data": ...}`; lists add `total`, `page`, `page_size` (max 100). Errors are `{"error": {"code", "message"}, "request_id": ...}` with stable codes.
- IDs are serialized as strings in JSON; timestamps are UTC RFC 3339.
- Mutating entities carry a `version`. `PATCH` is partial, `DELETE` takes `?version=`, and version conflicts return `409 VERSION_CONFLICT`; authorization is checked before version comparison.
- Menus define permissions: `CATALOG`/`PAGE`/`BUTTON` nodes carry `permission_code`; pages with `open_mode=INTERNAL` match a frontend route, while `IFRAME`/`NEW_WINDOW` use an absolute `target_url`.

## Frontend architecture

React 19 + TypeScript + Vite + Tailwind v4 + shadcn/Radix. There is no React Router: `lib/page-location.ts` provides path-based navigation, and `App.tsx` holds the static route registry mapping `href` + `permission` to a page component. Sidebar navigation is built from `GET /me/menus` by `lib/menu-navigation.ts`, which matches each menu's `route_path` and `permission_code` against that registry. A new page therefore needs both a registry entry and matching backend menu/permission rows.

The JWT is stored in the readable `Admin-Token` cookie and attached as a Bearer header by `lib/api.ts`; any 401 clears credentials and returns to login. `can()` only hides controls — the server enforces every operation. Pages receive `token`, `onExpired`, `can`, `isSuperAdmin` and `onAccessChange` (refresh menus after grants change). Shared list/search/pagination UI is in `components/shared/admin-list.tsx`; `ui_settings` (`ui.app_name`, `ui.default_page_size`) arrive with `/me/menus`.

## Adding a protected resource

1. Add a numbered migration for schema plus built-in menu/permission rows (follow `migrations/00017_parameters.sql` / `00018_dictionaries.sql`).
2. Add permission-code constants, errors and service methods in `internal/system`, using the lock → `Authorize` → mutate → `auditWrite` pattern for writes and `readAuthorized` for reads.
3. Add `RegisterX` in `internal/httpapi`, using `protect` or `protectWrite`, and mount it in `internal/httpapi/router.go`.
4. Add client functions in `frontend/src/lib/api.ts`, feature components in `frontend/src/features/<feature>/`, a registry entry in `frontend/src/routes/admin-routes.ts`, and label mappings in `lib/operation-labels.ts` where relevant.
5. Built-in permissions and the `SUPER_ADMIN` role are protected (`builtInMenu`, `protectAdministrator`); keep last-enabled-admin and protected-menu rules intact.

## Testing

Go tests are table-driven or handler-level with `httptest`; PostgreSQL/Redis integration tests use the `ZELIOR_TEST_*` variables and must exercise migrations, locking, rollback and authorization paths.
