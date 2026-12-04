# Repository Guidelines

## Project Structure

Use [`_docs/需求文档.md`](_docs/需求文档.md) as the product specification and [`_docs/详细设计.md`](_docs/详细设计.md) for the API and data model. `cmd/zelior/` dispatches to `internal/app/` to start the API or run migrations. Register HTTP routes in `internal/httpapi/router.go` and store SQL migrations in `migrations/`. Before developing the production frontend, wait for the user to create its framework scaffold.

## Development Commands and Go Style

Run `go build ./...`, `go vet ./...`, and `go test ./...` from the module root. Set `ZELIOR_DATABASE_URL` to a database dedicated to Zelior and run `go run ./cmd/zelior migrate`. Set `ZELIOR_JWT_SECRET` to a randomly generated secret of at least 32 bytes. `ZELIOR_REDIS_ADDR` defaults to `127.0.0.1:6379`. Set `ZELIOR_REDIS_PASSWORD` if the Redis instance requires it. Run `go run ./cmd/zelior` to start the API on port 8090 and check readiness at `http://localhost:8090/health/ready`.

Run `pnpm --dir frontend dev` and open `http://localhost:5173/` for the React frontend. Vite proxies `/api/v1` to the local Go server on port `8090`. Run `pnpm --dir frontend build` and `pnpm --dir frontend lint` before submitting frontend changes.

Format Go files with `gofmt -w <file.go>` and let it handle indentation. Use short lowercase package names, `MixedCaps` for exported identifiers, and `mixedCaps` for unexported identifiers.

## Architecture and Testing

The API uses Gin, Bearer JWT, Redis sessions, and GORM. Use the planned Casbin role authorization to check operation permissions granted through roles and menus. Keep browser and API requests on the same origin.

Use `*_test.go` and names such as `TestAuthenticationFlow`. Set `ZELIOR_TEST_DATABASE_URL` and `ZELIOR_TEST_REDIS_ADDR` to isolated test services to exercise the authentication flow. The test migrates and initializes the database, so use a fresh test database for each run.

## Commits and Pull Requests

Git history was unavailable when this guide was written. Use short, imperative commit subjects, such as `Clarify role permissions`. In pull requests, describe the change and how you verified it, link related issues when available, and include screenshots for visible UI changes.
