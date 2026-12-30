# AGENTS.md

Ayaka is a backend API template in Go 1.26 with Clean (Hexagonal) Architecture, using Fiber v2, GORM and PostgreSQL. See [README.md](README.md) for the full description and [TESTING.md](TESTING.md) for the test helpers.

## Starting a New Project

1. Clone the repository into a folder with the name of the new project.
2. Preview the rename: `go run ./scripts/rename -module <module path> -title "<Title>" -dry-run`. Run it again without `-dry-run`. It needs a clean working tree.
3. Copy `.env.sample` to `.env` and set `DATABASE_PASS` and `JWT_ACCESS_SECRET`.
4. Change the banner in `cmd/server.go` and delete `scripts/rename`.
5. Keep the auth and user code. Copy its shape for your own features.

## Commands

On Windows, `make` needs Git Bash or WSL. The `go run` commands work everywhere.

| Command | Purpose |
| --- | --- |
| `make run` or `go run . serve` | Start the API on `http://localhost:8000` |
| `make dev` | Start with hot reload |
| `make migrate-up` | Apply pending migrations |
| `make migrate-create name=<name>` | Create a migration |
| `make test` | Run the unit tests; no database or network needed |
| `go test ./internal/core/service/ -run <TestName> -v` | Run one test |
| `make test-integration` | Run the PostgreSQL tests; needs `TEST_DATABASE_URL` |
| `make swag` | Regenerate the Swagger docs |
| `make check` | Format, lint and test |

## Project Structure

- `cmd/`: CLI commands (`serve`, `migrate`, `user`, `tokens`).
- `config/` and `config.yaml`: settings, loaded and checked at startup.
- `internal/core/`: business logic: `entity`, `model`, `port` (interfaces), `service` (use cases), `apperror`.
- `internal/adapter/`: PostgreSQL, SMTP and JWT, which implement the ports.
- `internal/delivery/http/`: handlers, with request and response types in `dto/`.
- `internal/bootstrap/`: wiring (`container.go`) and routes (`routes.go`).
- `pkg/`: helpers without business meaning.
- `migrations/`: SQL files, embedded in the binary.

## Architecture

- `internal/core` never imports Fiber, GORM, `internal/adapter` or `internal/delivery`. It defines interfaces in `port/`, and the adapters implement them.
- A request goes: middleware → `internal/delivery/http/user_handler.go` → `internal/core/service/user_service.go` → `port.UserRepository` → `internal/adapter/repository/user_repo.go`.
- Everything is connected by hand in `internal/bootstrap/container.go`.

## Conventions

- Services and repositories return `apperror` values such as `apperror.NotFound(...)`. They never mention HTTP status codes; `internal/middleware/error_handler.go` is the only place that maps them.
- Handlers bind and validate a DTO, call the service, and `return err`. They do not log errors and never return an entity.
- Pass `c.UserContext()` from handlers to services, not `c.Context()`.
- Log with `logger.FromContext(ctx)`, so the line carries the request id.
- In repositories use `conn(ctx, r.db)` instead of `r.db`, or the query leaves the transaction. Pass errors through `translate`.
- A new error code goes in `internal/core/apperror/codes.go` with an Indonesian text in `internal/i18n/catalog.go`. A test fails without it. Existing codes never change.
- Tests use the helpers in `internal/testingutils` and the mocks in `internal/testingutils/mocks`.
- Commits: small, English, Conventional Commits (`feat:`, `fix:`, `docs:`). No `Co-Authored-By` line and no AI attribution.

## Common Tasks

### Add a feature

1. Create a migration and write its SQL, both up and down.
2. Add the entity in `internal/core/entity/`, with GORM tags that match the SQL.
3. Add the repository interface in `internal/core/port/`, the inputs and outputs in `internal/core/model/`, and the use case in `internal/core/service/`.
4. Add the repository in `internal/adapter/repository/`.
5. Add the DTOs in `internal/delivery/http/dto/` and the handler in `internal/delivery/http/`, with swag annotations.
6. Wire it in `container.go` and add the route in `routes.go`.
7. Add mocks and tests, run `make swag`, and update the API table in `README.md`.

### Add a setting

1. Add it to `config.yaml` as `${NAME:default}`, to the struct in `config/config.go`, and to `.env.sample`.
2. Add it to the configuration table in `README.md`.

## Boundaries

- Do not edit `docs/` by hand; `make swag` writes it.
- Do not edit a migration that is already committed; add a new one.
- Never commit `.env` or print secrets in logs.
- Ask before adding a dependency, or changing the response envelope or an error code, because clients rely on them.

## Before You Finish

```bash
make check
```
