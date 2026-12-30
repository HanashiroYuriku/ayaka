# Ayaka Backend Template

Ayaka is a production-ready backend API template written in Go, following Clean (Hexagonal) Architecture. It gives you authentication, structured logging, migrations, validation, consistent error handling, tests, Docker and CI out of the box, so you can start writing business logic on day one.

> **Status:** production-ready. What it does not do yet is listed under [Known Limitations](#known-limitations).
>
> **Versions:** this is **v2** (`main`). The original template is **v1.0.0**, kept on the
> [`v1`](../../tree/v1) branch with its own README. v2 is not a drop-in upgrade: see
> [CHANGELOG.md](CHANGELOG.md) and [Upgrading From the Previous Version](#upgrading-from-the-previous-version).
>
> **Using an AI agent?** This project includes an [AGENTS.md](AGENTS.md). Many agents read it by themselves. If yours does not, ask it: "Read AGENTS.md, then help me use this template."

## Technical Specifications

* **Language:** [Go](https://go.dev/) 1.26+
* **Web Framework:** [Fiber v2](https://gofiber.io/)
* **Database:** PostgreSQL + [GORM](https://gorm.io/)
* **Migrations:** [goose](https://github.com/pressly/goose) (SQL files embedded in the binary)
* **Configuration:** Viper + godotenv (YAML with `${ENV:default}` interpolation, validated at startup)
* **Logging:** `log/slog` (JSON/text), request-scoped with `request_id` / `user_id`
* **Auth:** short-lived JWT access tokens (HS256) + opaque, rotating refresh tokens stored hashed in the database
* **Validation:** go-playground/validator v10 with DB-aware custom rules
* **API Docs:** Swagger (swaggo)
* **Tooling:** Makefile, golangci-lint v2, air (hot reload), govulncheck, Dependabot
* **Containerization:** Multi-stage Docker build (static binary, non-root) + Docker Compose
* **CI:** GitHub Actions (lint, race-enabled tests with coverage, vulnerability scan, Docker build)

## Features

1. **Strict layered architecture** — `core` (entities, use cases, ports) has no dependency on HTTP or GORM. Adapters implement the ports; the composition root wires them.
2. **Complete auth module** — register with email verification, login, refresh-token rotation with reuse detection, logout / logout from all devices, change password, forgot / reset password, account lockout, role-based access and an admin bootstrap command. See [Authentication](#authentication).
3. **Centralized error handling** — one `apperror` type with a transport-agnostic `Kind`, mapped to HTTP in exactly one place. Internal error details are logged, never leaked to clients.
4. **Observability** — request IDs (propagated via `X-Request-ID`), one structured access log per request, panic recovery with stack traces.
5. **Security defaults** — CORS allow-list, security headers (helmet), rate limiting on `/auth`, account lockout, body size limit, timing-safe login, generic credential errors, refuses to start with a weak JWT secret (or the log mailer in production).
6. **Health probes** — `/livez` (liveness) and `/readyz` (readiness, pings the DB); `/health` kept as an alias.
7. **Versioned migrations** — SQL migrations with `migrate up|down|status|create`, optional `serve --migrate`.
8. **Transactions** — `TxManager` propagates a transaction through `context.Context`; repositories pick it up automatically (nested calls reuse the outer transaction).
9. **Pagination** — type-safe `model.Page[T]` in the core and a standard `meta` block in responses.
10. **Graceful shutdown** — stops accepting traffic, drains in-flight requests, closes the DB pool.

## Architecture

Ayaka follows Hexagonal Architecture: the business logic in `core` defines interfaces (ports), and the adapters around it implement them.

### Dependency Direction

An arrow means "imports". Helper packages in `pkg`, the configuration and minor links, such as the migration command that uses the database adapter directly, are left out.

```mermaid
flowchart TD
    CMD["cmd<br>CLI: serve, migrate"] --> BOOT["bootstrap<br>Composition root"]
    BOOT --> HTTP["delivery/http<br>Handlers and DTOs"]
    BOOT --> MW["middleware<br>Auth, logging, errors"]
    BOOT --> AD["adapter<br>PostgreSQL, SMTP, JWT"]
    BOOT --> SVC

    subgraph Core["core (no HTTP, no GORM)"]
        SVC["service<br>Use cases"] --> PORT["port<br>Interfaces"]
        PORT --> ENT["entity, model, apperror"]
        SVC --> ENT
    end

    HTTP --> SVC
    HTTP --> MW
    MW --> PORT
    AD -. implements .-> PORT
```

### Request Flow

```text
HTTP ─► middleware (request id → logging/errors → recover → security → auth)
     ─► handler (bind + validate DTO → model)
     ─► service (business rules, transactions)
     ─► port interface ─► adapter (GORM / JWT / SMTP)
errors bubble up as apperror ─► ErrorHandler ─► JSON envelope + log
```

### Kind-based application errors (`internal/core/apperror`)
Every error carries a **`Kind`** (what went wrong) instead of an HTTP status code (how to show it):

```go
// core / service: describes the problem, knows nothing about HTTP
var ErrPostNotFound = apperror.NotFound("post not found")   // Kind = KindNotFound

// delivery: the only place that maps Kind -> HTTP (internal/middleware/error_handler.go)
apperror.KindNotFound: fiber.StatusNotFound,               // -> 404 DATA_NOT_FOUND
```

Why:
* **The core stays transport-agnostic** — the same service can be reused by gRPC, a queue worker or a CLI, each with its own Kind mapping.
* **One mapping table** — changing how an error is rendered is a one-line change, not a hunt through handlers.
* **Broad or specific checks** — `errors.Is(err, apperror.ErrNotFound)` matches *any* not-found error; `errors.Is(err, service.ErrInvalidCredentials)` matches only that sentinel.
* **Safe by default** — the cause (`.Wrap(err)`) is logged but never sent to the client; unknown errors become `500 internal server error`.

Cheat sheet:

| Need | Use |
| :--- | :--- |
| Reusable domain error | `var ErrX = apperror.Conflict("...")` |
| Unexpected failure with cause | `return apperror.Internal(err)` |
| Per-field details | `apperror.Validation(map[string]string{"field": "msg"})` |
| Keep message, add cause | `ErrX.Wrap(err)` |

### Composition root (`internal/bootstrap/container.go`)
The container **assembles** the application: it creates the adapters (repositories, JWT provider, hasher), injects them into services, and injects services into handlers. It is the **only** place that knows concrete types — everything else depends on interfaces from `core/port`. Compile-time assertions (`var _ port.UserRepository = (*repository.UserRepo)(nil)`) make the build fail if an adapter stops satisfying its port.

```text
container.go:  repository ─► service ─► handler      (wiring)
routes.go:     handler ─► URL + middleware            (exposure)
bootstrap.go:  DB + Fiber + container + routes ─► App (lifecycle: run & graceful shutdown)
```

## Project Structure

```text
be-ayaka/
├── .github/                 # CI workflow + Dependabot
├── cmd/                     # CLI: serve, migrate (cobra)
├── config/                  # Config loading & validation
├── docs/                    # Generated Swagger docs (make swag)
├── migrations/              # SQL migrations (embedded into the binary)
├── internal/
│   ├── adapter/             # Infrastructure (implements core ports)
│   │   ├── database/        # PostgreSQL connection pool + migrator
│   │   ├── email/           # SMTP sender
│   │   ├── repository/      # GORM repositories + TxManager
│   │   └── token/           # JWT token provider
│   ├── bootstrap/           # Composition root: container, server, routes, lifecycle
│   ├── core/                # Business logic — framework agnostic
│   │   ├── apperror/        # Application error type & kinds
│   │   ├── entity/          # Persistent domain entities
│   │   ├── model/           # Use-case inputs/outputs (incl. pagination)
│   │   ├── port/            # Interfaces the core depends on
│   │   └── service/         # Use cases
│   ├── delivery/http/       # Fiber handlers (thin) + dto/ (request/response payloads)
│   ├── middleware/          # Auth, roles, request context/logging, errors, security
│   └── testingutils/        # Test helpers and mocks
├── pkg/                     # Reusable, domain-agnostic packages (hash, logger, validator, ...)
├── AGENTS.md                # Guide for AI agents (CLAUDE.md points to it)
├── config.yaml              # Configuration with ${ENV:default} placeholders
├── Makefile                 # Developer workflow (make help)
└── main.go
```

## Getting Started

### 1. Prerequisites
Go 1.26+, PostgreSQL 14+ and `make` (on Windows: Git Bash/WSL, or `choco install make`).

### 2. Configure
```bash
cp .env.sample .env   # then edit the values
```
`JWT_ACCESS_SECRET` is **required** and must be at least 32 characters outside `development` (`openssl rand -base64 48`). Every variable is explained in [Configuration](#configuration).

### 3. Create the schema
```bash
createdb ayaka_db       # or create it with your favourite tool
make migrate-up
```

### 4. Run
```bash
make run    # or: make dev  (hot reload)
```
Then open `http://localhost:8000/readyz` and `http://localhost:8000/swagger/index.html`.

> Create the first admin (already verified):
> `ADMIN_PASSWORD='S3cure!pass' make create-admin email=admin@example.com username=admin`
>
> With `EMAIL_DRIVER=log` (the default in development) verification and reset emails are printed to the log — copy the link from there.

### Run with Docker Compose

```bash
cp .env.sample .env
docker compose up --build    # or: make up
```
Compose waits for PostgreSQL to be healthy, then starts the app with `serve --migrate`, which applies pending migrations before serving traffic.

## Use as a Template

```bash
git clone https://github.com/HanashiroYuriku/ayaka.git shop-api && cd shop-api
go run ./scripts/rename -module github.com/acme/shop-api -title "Shop" -dry-run   # preview
go run ./scripts/rename -module github.com/acme/shop-api -title "Shop"
```

This changes the module path in every import and the project name in the configuration, database and container names, CLI, Docker files, Swagger docs and this README, then checks that the project builds. It works on Windows without `make` (with it: `make rename module=... title="Shop"`).

* `-name` sets the binary, database and container name (default: the last part of the module path).
* It refuses to run with uncommitted changes, so `git checkout .` undoes it.
* `.env`, `CHANGELOG.md`, `LICENSE` and the credits below are left alone. Afterwards, change the ASCII banner in `cmd/server.go` and delete `scripts/rename`.

## Configuration

Settings live in two files:

| File | Purpose | What to do with it |
| --- | --- | --- |
| [.env.sample](.env.sample) | Template with example values for local development | Copy to `.env` and edit; never commit `.env` |
| [config.yaml](config.yaml) | Every option, with its default as `${ENV_NAME:default}` | Read it for the advanced options; usually no edits needed |

A variable without a default is empty unless you set it. Durations use Go syntax (`15m`, `168h`).

### App and server

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_NAME` | `Ayaka Backend` | Application name |
| `APP_ENV` | `development` | `development`, `staging` or `production` |
| `SERVER_PORT` | `8000` | HTTP port |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` | Origins allowed to call the API, comma separated |
| `SWAGGER_ENABLED` | `true` | Serve the Swagger UI |

### Logging

| Variable | Default | Purpose |
| --- | --- | --- |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |

### Database

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_HOST` | `localhost` | PostgreSQL host |
| `DATABASE_PORT` | `5432` | PostgreSQL port |
| `DATABASE_USER` | `postgres` | Database user |
| `DATABASE_PASS` | none | Database password |
| `DATABASE_NAME` | `ayaka_db` | Database name |
| `DATABASE_SSLMODE` | `disable` | PostgreSQL SSL mode |
| `DATABASE_TIMEZONE` | `UTC` | Time zone of the connection |

### Authentication

| Variable | Default | Purpose |
| --- | --- | --- |
| `JWT_ACCESS_SECRET` | none | **Required.** At least 32 characters outside `development` |
| `JWT_ACCESS_EXPIRED` | `15m` | Access token lifetime |
| `AUTH_REFRESH_TTL` | `168h` | Refresh token lifetime, renewed on each refresh |
| `AUTH_REQUIRE_EMAIL_VERIFICATION` | `true` | Require a verified email |
| `AUTH_MAX_FAILED_LOGINS` | `5` | Failed logins before the account is locked |
| `AUTH_LOCKOUT_DURATION` | `15m` | How long a locked account stays locked |
| `AUTH_PASSWORD_RESET_TTL` | `30m` | Lifetime of a password reset link |
| `AUTH_EMAIL_VERIFICATION_TTL` | `24h` | Lifetime of a verification link |
| `AUTH_EMAIL_COOLDOWN` | `60s` | Minimum time between two emails of the same kind |
| `RATE_LIMIT_AUTH_MAX` | `10` | Requests to `/auth` per client IP in one window |
| `RATE_LIMIT_AUTH_WINDOW` | `1m` | Length of that window |

### Frontend and email

| Variable | Default | Purpose |
| --- | --- | --- |
| `FRONTEND_URL` | `http://localhost:3000` | Base URL of the links in emails |
| `FRONTEND_RESET_PASSWORD_PATH` | `/reset-password` | Password reset page |
| `FRONTEND_VERIFY_EMAIL_PATH` | `/verify-email` | Email verification page |
| `EMAIL_DRIVER` | `log` | `log` prints emails (development only), `smtp` sends them |
| `SMTP_HOST` | `smtp.gmail.com` | SMTP server |
| `SMTP_PORT` | `587` | SMTP port |
| `SMTP_USER` | none | SMTP user |
| `SMTP_PASS` | none | SMTP password |
| `SMTP_FROM` | none | Sender address |

## API

| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| GET | `/livez` | – | Liveness probe |
| GET | `/readyz` (`/health`) | – | Readiness probe (checks DB) |
| GET | `/swagger/index.html` | – | Swagger UI (when `SWAGGER_ENABLED=true`) |
| POST | `/api/v1/auth/register` | – | Create an account |
| POST | `/api/v1/auth/login` | – | Get access + refresh tokens |
| POST | `/api/v1/auth/refresh` | – | Exchange a refresh token for a new pair |
| POST | `/api/v1/auth/logout` | – | Revoke the session of a refresh token |
| POST | `/api/v1/auth/logout-all` | Bearer | Revoke every session of the user |
| PUT | `/api/v1/auth/password` | Bearer | Change password (revokes all sessions) |
| POST | `/api/v1/auth/password/forgot` | – | Email a password reset link |
| POST | `/api/v1/auth/password/reset` | – | Set a new password with the emailed token |
| POST | `/api/v1/auth/email/verify` | – | Verify the email with the emailed token |
| POST | `/api/v1/auth/email/resend` | – | Resend the verification email |
| GET | `/api/v1/users/me` | Bearer | Current user profile |
| GET | `/api/v1/users?page=1&pageSize=10` | Bearer (admin) | Paginated user list (default page size 10, max 100) |
| GET | `/api/v1/users/:id` | Bearer (admin) | One user |
| PUT | `/api/v1/users/:id/role` | Bearer (admin) | Change the role: `{ "role": "manager" }` |
| POST | `/api/v1/users/:id/disable` | Bearer (admin) | Block login and revoke every session of the user |
| POST | `/api/v1/users/:id/enable` | Bearer (admin) | Allow login again |

### Response envelope

```json
{
  "status": "SUCCESS",
  "message": "users retrieved",
  "data": [ ... ],
  "meta": { "totalRecords": 42, "totalPages": 3, "currentPage": 1, "pageSize": 20, "hasNext": true, "hasPrevious": false },
  "requestId": "REQ-01932c7e6f2a7c3b9f1d2e3a4b5c6d7e"
}
```

Errors use the same envelope; validation errors list fields in `errorField`, keyed by the request's JSON field names. Nested fields use dots (`shippingAddress.city`, `lines.0.quantity`):

```json
{
  "status": "UNPROCESSABLE_ENTITY",
  "code": "VALIDATION_FAILED",
  "message": "Validation failed",
  "errorField": { "email": "Email must be a valid email address", "lines.0.quantity": "Quantity must be 1 or greater" },
  "requestId": "REQ-..."
}
```

`errorField` is also sent with `409` / `404` when a `unique` / `incolumn` rule fails, so the client can show the message on the field. Every error, including those Fiber raises itself (404, 405, 413…), uses this envelope and carries a `requestId`.

### Error codes and languages
* **`code`** is a stable, machine-readable reason next to `status` (e.g. `INVALID_CREDENTIALS`, `EMAIL_NOT_VERIFIED`, `ACCOUNT_LOCKED`, `TOKEN_EXPIRED`). Clients branch on `code` when present, `status` otherwise. The full list, with HTTP statuses, is in [internal/core/apperror/codes.go](internal/core/apperror/codes.go). Codes never change; new situations get new codes.
* **`message`** is meant to be shown to users and follows `Accept-Language`: English (default) or Indonesian (`id`). Field messages in `errorField` are translated too. The response carries `Content-Language` and `Vary: Accept-Language`. `code` is the same in every language.
* Translations live in [internal/i18n/catalog.go](internal/i18n/catalog.go) (keyed by `code`) and, for field rules, in [pkg/validator/validator.go](pkg/validator/validator.go). A unit test fails when a code has no Indonesian translation.
* To add an error: declare the code in `codes.go`, create the sentinel with `apperror.X("English message.").WithCode(apperror.CodeY)`, add the Indonesian text to the catalog.

| Error kind (`apperror`) | HTTP | `status` |
| :--- | :--- | :--- |
| `KindBadRequest` | 400 | `BAD_REQUEST` |
| `KindUnauthorized` | 401 | `UNAUTHORIZED` |
| `KindForbidden` | 403 | `FORBIDDEN` |
| `KindNotFound` | 404 | `DATA_NOT_FOUND` |
| `KindConflict` | 409 | `DATA_CONFLICT` |
| `KindValidation` | 422 | `UNPROCESSABLE_ENTITY` |
| `KindTooManyRequests` | 429 | `TOO_MANY_REQUESTS` |
| `KindInternal` / unknown | 500 | `SERVER_ERROR` |

## Authentication

### Sessions and tokens

| Token | Format | Lifetime | Stored | Sent as |
| :--- | :--- | :--- | :--- | :--- |
| Access token | JWT (HS256) with `sub`, `role`, `sid` (session), `typ=access`, `jti` | `JWT_ACCESS_EXPIRED` (15m) | Not stored | `Authorization: Bearer <token>` |
| Refresh token | Opaque 256-bit random string | `AUTH_REFRESH_TTL` (7d, renewed on each refresh) | SHA-256 hash in `refresh_tokens` | JSON body of `/auth/refresh` and `/auth/logout` |

* **Login** starts a *session* (a refresh-token family).
* **Refresh rotates** the token: the old refresh token is revoked and a new one is returned. **Clients must replace the stored refresh token after every refresh.**
* **Reuse detection** — presenting an already rotated refresh token means it was stolen or replayed: the whole session is revoked and a warning is logged.
* **Logout** revokes one session; **logout-all** revokes every session; **changing or resetting the password** revokes every session.

### Email flows
Registration sends a verification link; forgot-password sends a reset link. Links point to the frontend (`FRONTEND_URL` + `FRONTEND_VERIFY_EMAIL_PATH` / `FRONTEND_RESET_PASSWORD_PATH`) with `?token=...`; the frontend posts that token to `/auth/email/verify` or `/auth/password/reset`.

* Tokens are single-use (redeemed atomically), stored hashed, expire (`AUTH_EMAIL_VERIFICATION_TTL`, `AUTH_PASSWORD_RESET_TTL`), and requesting a new one invalidates the previous ones.
* `forgot` and `resend` always answer `200` with the same message, so they cannot reveal which emails are registered. Emails of the same kind are sent at most once per `AUTH_EMAIL_COOLDOWN` per user.
* A successful password reset also marks the email as verified and unlocks the account.
* Emails are rendered from [internal/adapter/email/templates](internal/adapter/email/templates) and sent in the background. `EMAIL_DRIVER=log` prints them to the log (development); use `smtp` elsewhere.

### Account protection
* **Lockout** — after `AUTH_MAX_FAILED_LOGINS` wrong passwords the account is locked for `AUTH_LOCKOUT_DURATION` (`429`), and the password is not even checked while locked.
* **Email verification** — with `AUTH_REQUIRE_EMAIL_VERIFICATION=true`, unverified users get `403` at login (only after a correct password, so it leaks nothing).
* **Rate limit** — every `/auth` endpoint is limited per IP (`RATE_LIMIT_AUTH_MAX` per `RATE_LIMIT_AUTH_WINDOW`).
* **Generic errors and timing** — unknown email and wrong password return the same `401` in similar time.
* **Passwords** — bcrypt (cost 12); the policy enforces 8–64 characters, mixed classes and bcrypt's 72-byte limit.

### Roles
`admin`, `manager`, `cashier` and `user` (the same set the Sandrone frontend uses in `src/config/roles.ts`). New accounts get `user`. Protect routes with `middleware.RequireRole(...)`; a signed-in user without the role gets `403 FORBIDDEN`. A role change applies from the user's next login or token refresh.

### Managing users
Admins list, view, disable and enable users and change roles under `/api/v1/users`. User responses carry `disabled`.

* A disabled user cannot sign in (`403`, code `ACCOUNT_DISABLED`, only after a correct password) or refresh, and is signed out everywhere. Access tokens already issued stay valid until they expire (`JWT_ACCESS_EXPIRED`).
* That does not apply to changing users: these actions read the admin's role and status from the database again, so a demoted or disabled admin loses them at once (`403`, `PERMISSION_DENIED`).
* Admins cannot change their own role or status (`403`, `CANNOT_MODIFY_SELF`). Together with the check above, this always leaves at least one active admin. The `user set-role` command is meant for operators and skips these rules.
* Every change is logged with the admin (`user_id`) and the target (`target_user_id`).

### Admin and maintenance commands
```bash
ADMIN_PASSWORD='S3cure!pass' go run . user create-admin --email admin@example.com --username admin
go run . user set-role --email someone@example.com --role manager
go run . tokens prune            # delete expired/revoked/used tokens (schedule daily)
```

### CORS
The browser origins in `CORS_ALLOWED_ORIGINS` may call the API with methods `GET, POST, PUT, PATCH, DELETE, OPTIONS` and headers `Authorization, Content-Type, Accept, Accept-Language, X-Request-ID, X-Tenant-ID, Idempotency-Key`; `X-Request-ID` is exposed to the client. `*` is rejected outside development.

## Custom Validation Tags

```go
type RegisterRequest struct {
    // unique=table->column : value must not exist yet (soft-deleted rows are ignored) → 409
    Email    string `json:"email" validate:"required,email,unique=users->email"`
    // incolumn=table->column : value must exist (FK check) → 404
    RoleID   string `json:"roleId" validate:"required,incolumn=roles->id"`
    // username : letters, numbers, underscores, hyphens and dots
    Username string `json:"username" validate:"required,username"`
    // complexpassword : 8-64 chars, upper, lower, number and special character
    Password string `json:"password" validate:"required,complexpassword"`
    // whitespace : rejects any whitespace
    Code     string `json:"code" validate:"whitespace"`
}
```
DTOs may implement `Normalize()` (trim/lowercase) which runs before validation. Rules live in [pkg/validator/validator.go](pkg/validator/validator.go).

> `unique` gives friendly errors, but the database unique index is the real guarantee (it also covers concurrent requests); repositories map unique violations to `409 Conflict`.

## Upgrading From the Previous Version

If you started from the earlier version of this template:

| Area | Before | Now | Action |
| :--- | :--- | :--- | :--- |
| JWT durations | `JWT_ACCESS_EXPIRED='24'` (minutes) | Go durations: `'15m'`, `'168h'` | Update `.env` — plain numbers fail to start |
| JWT secret | Defaults (`secret_default`) | `JWT_ACCESS_SECRET` required, ≥ 32 chars outside development | Set it in `.env` |
| Refresh tokens | JWT signed with `JWT_REFRESH_SECRET`, lifetime `JWT_REFRESH_EXPIRED` | Opaque tokens stored hashed; lifetime `AUTH_REFRESH_TTL` | Remove `JWT_REFRESH_SECRET` / `JWT_REFRESH_EXPIRED`, set `AUTH_REFRESH_TTL`; clients must store the new `refreshToken` after **every** refresh |
| Email verification | – | Required to log in by default (`AUTH_REQUIRE_EMAIL_VERIFICATION`) | Existing users: `UPDATE users SET email_verified_at = NOW();` or disable the flag |
| Email delivery | – | `EMAIL_DRIVER=log|smtp` (`log` is rejected in production) | Set `EMAIL_DRIVER=smtp` + `SMTP_*` outside development |
| Server port | `HTTP_PORT` in `config.yaml` | `SERVER_PORT` everywhere | Use `SERVER_PORT` |
| Schema | `AutoMigrate` on startup | goose SQL migrations | Run `make migrate-up` (or `serve --migrate`) |
| `users` table | No `display_name`, non-partial unique constraints | Created by `migrations/…_create_users_table.sql` | Dev DB: `DROP TABLE users;` then `make migrate-up`. Existing data: write a migration that adds `display_name` and the partial unique indexes |
| Profile endpoint | `GET /api/v1/user/profile` | `GET /api/v1/users/me` | Update clients |
| Errors | `customerrors` + long switch in the error handler | `apperror` + Kind mapping | Replace `customerrors.ErrX` with `apperror` sentinels |
| Logging | `logger.Log("SYSTEM", "INFO", msg, requestId)` | `logger.FromContext(ctx).Info(msg, "key", val)` | Use the context logger |
| Responses | `errorField` built by parsing strings | `errorField` is a `map[string]string` | No client change (same JSON shape) |
| Run command | `go run main.go svc` | `go run . serve` (`svc` still works) | — |

## Development

### Adding a feature
1. **Migration** — `make migrate-create name=create_posts_table`, write the SQL, `make migrate-up`.
2. **Entity** — `internal/core/entity/` (persistent struct, keep gorm tags in sync with the SQL).
3. **Port** — repository interface in `internal/core/port/`.
4. **Use case** — inputs/outputs in `internal/core/model/`, logic in `internal/core/service/`. Return `apperror` values (e.g. `apperror.NotFound("post not found")`).
5. **Adapter** — repository in `internal/adapter/repository/` (use `conn(ctx, r.db)` so transactions work, and `translate()` for errors).
6. **Delivery** — DTOs in `internal/delivery/http/dto/`, handler in `internal/delivery/http/` (bind → service → DTO; just `return err`).
7. **Wire** — add it to `internal/bootstrap/container.go` and a route in `routes.go`.
8. **Docs & tests** — add swag annotations, run `make swag`, write tests (see [TESTING.md](TESTING.md)).

### Conventions
* Handlers never log errors — they return them; the global `ErrorHandler` logs 5xx with the cause and renders the response.
* Log with `logger.FromContext(ctx)` so every line carries `request_id` (and `user_id`).
* Pass `c.UserContext()` (not `c.Context()`) from handlers into services.
* Never expose entities directly in responses — map them to DTOs.

### Pre-Push Checklist

Before committing and pushing, run the verification suite locally:

```bash
make check   # fmt + lint + test (the same checks CI runs)
TEST_DATABASE_URL=postgres://postgres:secret@localhost:5432/postgres?sslmode=disable make test-integration
```

## Known Limitations

* Access tokens are stateless: after logout or a password change they remain valid until they expire (`JWT_ACCESS_EXPIRED`, default 15 minutes). Keep them short-lived, or check the session (`sid` claim) against the database in `RequireAuth` if you need instant revocation.
* Refresh rotation is strict: two concurrent refreshes with the same token count as reuse and revoke the session. Clients should serialize refresh calls.
* Emails are sent from an in-process background goroutine (waited for on shutdown, not retried). For guaranteed delivery use a job queue / outbox.
* The rate limiter uses in-memory storage; use a shared store (e.g. Redis) when running multiple instances.
* Emails are sent in English regardless of `Accept-Language` (only API messages are translated).

## License

[MIT](LICENSE)

## Credits & Acknowledgements

* **Hanashiro Yuriku | Dionisius Geovanni Caesario**
* **Gemini** - *AI Pair Programmer*
  Served as a technical consultant and coding assistant, providing architectural insights and collaborative debugging throughout the development journey.
* **Claude (Anthropic)** - *AI Pair Programmer*
  Reviewed the template and implemented the production-readiness overhaul: transport-agnostic error model, auth module, SQL migrations, structured request logging, security middleware, test suite, and the Docker/CI/Makefile developer workflow.
* **Yuriku & Agents** - *Personal AI team, powered by Claude*
  Tokiha (Application Maintainer): checks this README against the shared format, and its entry in the shared project list.

  **Disclaimer:** *The names Ayaka used in this architectural blueprint are inspired by characters from Genshin Impact. This project is open-source, purely for personal/educational purposes, and is not affiliated with, endorsed, or sponsored by HoYoverse/Cognosphere.*
