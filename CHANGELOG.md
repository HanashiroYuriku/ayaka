# Changelog

All notable changes to this template are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

| Version | Branch | Status |
| :--- | :--- | :--- |
| 2.x | `main` | Active |
| 1.x | `v1` | Maintenance only (critical fixes) |

## [2.4.0] - 2026-12-26

### Added
- User administration for admins: `GET /users/:id`, `PUT /users/:id/role`,
  `POST /users/:id/disable` and `POST /users/:id/enable`
  (migration `20261226000000_add_user_disabled_at`).
- `disabled` on user responses, and the error codes `ACCOUNT_DISABLED` and
  `CANNOT_MODIFY_SELF`.
- Disabled users cannot sign in or refresh, and are signed out everywhere.

### Security
- Actions on other users check the admin's current role and status in the database, so an
  access token issued before a demotion or suspension cannot be used for them.

## [2.3.0] - 2026-12-26

### Added
- `scripts/rename` (`make rename`): turn the template into a new project by changing the
  module path and project name everywhere, with a dry run and a build check.

### Changed
- Go 1.26 is the minimum version, because Go 1.25 no longer gets security fixes. CI and the
  Docker image build with Go 1.27.
- CI scans with the Go version the project is built with. Before, govulncheck switched to a
  newer Go by itself and hid vulnerabilities in the standard library.
- Upgrade Go modules, GitHub Actions, golangci-lint (v2.16), swag and Alpine (3.25).
- The Docker image runs as the user `app` instead of a user named after the project.

### Fixed
- `.gitignore` only ignores the binary in the project root, not every directory with the
  same name.

## [2.2.0] - 2026-12-26

### Security
- Upgrade dependencies with known vulnerabilities reported by govulncheck:
  `pgx` v5.9.2 (GO-2026-5004, SQL injection), `golang.org/x/text` v0.41.0 (GO-2026-6629,
  GO-2026-5970), `klauspost/compress` v1.20.2 (GO-2026-6865) and `andybalholm/brotli`
  v1.2.7 (GO-2026-6888).

### Added
- `code` on error responses: a stable, machine-readable reason next to `status`
  (`INVALID_CREDENTIALS`, `EMAIL_NOT_VERIFIED`, `ACCOUNT_LOCKED`, `TOKEN_EXPIRED`, ...).
  The list lives in `internal/core/apperror/codes.go`. This is the `code` template
  extension of the Sandrone API contract.
- Indonesian translations of API messages, chosen with `Accept-Language` (`en` default,
  `id`). Field messages in `errorField` are translated too. Responses carry
  `Content-Language` and `Vary: Accept-Language`.
- PostgreSQL integration tests (`internal/integration`, build tag `integration`,
  `make test-integration`) running the real migrations: rollback/re-apply, partial unique
  index, role constraint, lockout SQL, concurrent counters, `FOR UPDATE` rotation lock,
  cascade on delete. A CI job runs them against a PostgreSQL service.

### Changed
- User-facing messages are full, capitalized sentences (e.g. `Incorrect email or
  password.` instead of `invalid email or password`). Clients should branch on `code`,
  not on `message`.
- Validation for `unique` / `incolumn` rules returns `ALREADY_EXISTS` /
  `REFERENCE_NOT_FOUND` codes.

### Notes
- Error codes are specific to each situation, so they can key translations. The Sandrone
  mock API uses `INVALID_CREDENTIALS` for a wrong current password and `INVALID_TOKEN` for
  emailed links; ayaka uses `INVALID_CURRENT_PASSWORD`, `INVALID_RESET_TOKEN` and
  `INVALID_VERIFICATION_TOKEN`.

## [2.1.0] - 2026-12-02

Aligns the backend with the Sandrone frontend API contract
(`docs/API-CONTRACT.md`, section 10 checklist).

### Added
- Roles `manager` and `cashier` (migration `20261202000000_add_manager_and_cashier_roles`),
  `entity.Roles()` / `Role.IsValid()`, and the `user set-role` command (`make set-role`).
- CORS allows the `Accept-Language`, `X-Tenant-ID` and `Idempotency-Key` headers.
- `.gitattributes` forcing LF line endings, so `gofmt` and golangci-lint work on Windows
  checkouts (`core.autocrlf=true`).

### Changed
- Validation errors for nested fields are keyed by their dotted JSON path
  (`lines.0.quantity`, `shippingAddress.city`) instead of the bare field name.
- The default page size is 10 (was 20); the maximum stays 100.

### Fixed
- Errors Fiber raises before routing (e.g. `413` body too large) now carry a `requestId`
  in the body and the `X-Request-ID` header.

## [2.0.0] - 2026-12-02

A production-readiness overhaul. Most of the code changed; read
[Upgrading From the Previous Version](README.md#upgrading-from-the-previous-version)
before moving a v1 project.

### Breaking changes
- Configuration: durations use Go syntax (`15m`, `168h`); `JWT_ACCESS_SECRET` is required
  (32+ characters outside development); `HTTP_PORT` is now `SERVER_PORT`;
  `JWT_REFRESH_SECRET` and `JWT_REFRESH_EXPIRED` are replaced by `AUTH_REFRESH_TTL`.
- Database: the schema is managed by SQL migrations (goose) instead of `AutoMigrate`.
- Endpoints: `GET /api/v1/user/profile` is now `GET /api/v1/users/me`.
- Refresh tokens are opaque and rotate on every refresh; clients must store the new one.
- Login requires a verified email by default (`AUTH_REQUIRE_EMAIL_VERIFICATION`).
- Code: `customerrors` is replaced by `apperror`; `logger.Log(...)` by
  `logger.FromContext(ctx)`; `pkg/jwt` by `internal/adapter/token`.
- CLI: the server command is `serve` (`svc` still works).

### Added
- Auth: register, login, refresh with rotation and reuse detection, logout,
  logout from all devices, change password, forgot/reset password, email verification,
  account lockout, `user create-admin` and `tokens prune` commands.
- Kind-based application errors mapped to HTTP in one place.
- Request-scoped structured logging (`slog`) with request and user IDs, access log,
  panic recovery.
- Security middleware: CORS allow-list, security headers, rate limiting, body limit.
- Pagination model and paginated admin user list.
- SQL migrations with `migrate up|down|status|create`, `serve --migrate`.
- Liveness and readiness probes (`/livez`, `/readyz`; `/health` kept as an alias).
- HTML email templates with async delivery and a `log` driver for development.
- Swagger docs, Makefile, golangci-lint, air, Dependabot, CI with race tests,
  vulnerability scan and Docker build.
- Test suite for every layer; `TESTING.md`.

### Changed
- Services no longer depend on HTTP DTOs; adapters implement core ports.
- Startup validates configuration and fails fast; the database connection is retried
  and the pool is configurable.
- Graceful shutdown also exits when the listener fails and waits for pending emails.
- Docker image: static binary, non-root user, healthcheck; Compose waits for a healthy
  database and runs migrations.

### Fixed
- Register route was not exposed.
- Server port from the environment was ignored.
- Panics could crash the server; unchecked type assertions in handlers.
- Swagger UI did not load.
- Errors raised by Fiber (404, 405) were reported as `SERVER_ERROR`.
- Passwords longer than 72 bytes returned 500 instead of 422.

## [1.0.0] - 2026-07-28

The original template, kept on the `v1` branch.

- Fiber + GORM + PostgreSQL with a layered (ports and adapters) structure.
- JWT access and refresh token generation, role middleware.
- Validator with database-aware rules (`unique`, `incolumn`) and password rules.
- Structured JSON logging with file rotation, request IDs.
- Health check endpoint, graceful shutdown.
- Transaction manager, pagination types, audit log entity.
- Docker, Docker Compose and GitHub Actions CI.

[2.4.0]: ../../compare/v2.3.0...v2.4.0
[2.3.0]: ../../compare/v2.2.0...v2.3.0
[2.2.0]: ../../compare/v2.1.0...v2.2.0
[2.1.0]: ../../compare/v2.0.0...v2.1.0
[2.0.0]: ../../compare/v1.0.0...v2.0.0
[1.0.0]: ../../tree/v1.0.0
