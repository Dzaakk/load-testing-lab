# Load Testing Lab

A deliberately small Go and PostgreSQL service for repeatable backend load-testing experiments. It exposes one read workload, one transactional write workload, and one aggregation workload without caching or unrelated product features.

The full application requirements are in [`docs/APP_SPEC.md`](docs/APP_SPEC.md).

## Workloads

| Method | Path | Database behavior |
| --- | --- | --- |
| `GET` | `/products/{id}` | Indexed product lookup |
| `POST` | `/orders` | Row lock and transactional order write |
| `GET` | `/reports/sales-summary` | Order and order-item aggregation |
| `GET` | `/healthz` | Liveness check; no database query |

The order transaction locks the selected product with `SELECT ... FOR UPDATE`, validates stock, inserts the order and item, decrements stock, and then commits. Concurrent requests for the same product therefore create intentional lock contention without overselling.

## Run with Docker Compose

Requirements:

- Docker with Compose v2
- Port `8080` available for the API
- Port `5432` available for PostgreSQL

Start the full environment:

```bash
docker compose up --build
```

On a fresh database volume, PostgreSQL applies the schema, the one-shot seed service creates at least 10,000 deterministic products, and then the API starts. Check it from another terminal:

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/products/1

curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"product_id":1,"quantity":1}' \
  http://localhost:8080/orders

curl "http://localhost:8080/reports/sales-summary?from=2026-08-01&to=2026-09-01"
```

`from` is inclusive and `to` is exclusive. Both accept `YYYY-MM-DD` or RFC 3339 and may be omitted.

Stop containers while preserving data:

```bash
docker compose down
```

To intentionally delete the local database and re-run the migration plus seed from scratch:

```bash
docker compose down -v
docker compose up --build
```

## Run Go locally

Requirements:

- Go 1.23 or newer
- A PostgreSQL database with the migration applied

Copy the environment template and adjust it if necessary:

```bash
cp .env.example .env
```

`make run` imports `.env` before starting the API:

```bash
docker compose up -d postgres
make run
```

Useful targets:

```text
make run              Run the API on the host
make build            Build API and seed binaries into bin/
make test             Run unit tests and integration tests when configured
make test-integration Run the repository integration package
make docker-up        Build and start the Compose environment
make docker-down      Stop the Compose environment
make migrate-up       Apply the initial migration to the Compose database
make migrate-down     Remove application tables from the Compose database
make seed             Ensure the configured product count exists
```

Set a larger deterministic dataset with `PRODUCTS`:

```bash
make seed PRODUCTS=100000
```

The seed operation is additive and idempotent with respect to the requested minimum row count. It serializes concurrent seed attempts with a PostgreSQL advisory lock and does not delete existing orders or products.

## Tests

Run unit tests:

```bash
go test ./...
```

Repository integration tests require a disposable PostgreSQL database. Each test run creates a uniquely named schema, applies the migration, and drops that schema during cleanup. When `TEST_DATABASE_URL` is absent, those tests report an explicit skip.

With the Compose PostgreSQL service running:

```bash
docker compose up -d postgres
TEST_DATABASE_URL="postgres://loadtest:loadtest@localhost:5432/loadtest?sslmode=disable" \
  go test -count=1 ./internal/repository
```

PowerShell equivalent:

```powershell
$env:TEST_DATABASE_URL = "postgres://loadtest:loadtest@localhost:5432/loadtest?sslmode=disable"
go test -count=1 ./internal/repository
```

The integration suite verifies product reads, successful order creation, stock decrement, rollback after a failed write, and concurrent ordering without overselling.

## Configuration

All runtime configuration comes from environment variables. Defaults are shown in `.env.example`; database host, name, and user are required.

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_PORT` | `8080` | HTTP listen port |
| `DB_HOST` | required | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_NAME` | required | Database name |
| `DB_USER` | required | Database user |
| `DB_PASSWORD` | empty | Database password |
| `DB_SSLMODE` | `disable` | pgx SSL mode |
| `DB_MAX_CONNS` | `20` | Maximum pool connections |
| `DB_MIN_CONNS` | `2` | Minimum pool connections |
| `DB_MAX_CONN_LIFETIME` | `30m` | Maximum connection lifetime |
| `HTTP_READ_TIMEOUT` | `5s` | HTTP request read timeout |
| `HTTP_WRITE_TIMEOUT` | `10s` | HTTP response write timeout |
| `HTTP_IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | Startup ping and graceful shutdown limit |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |

Prices and totals are integer values in the smallest currency unit. No floating-point values are used in storage or API responses.

## Project structure

```text
cmd/api/          API entrypoint and graceful shutdown
cmd/seed/         Parameterized deterministic product seed
internal/config/  Environment parsing and validation
internal/handler/ HTTP routing, validation, request IDs, and JSON logging
internal/model/   API and persistence data shapes
internal/service/ Application validation and use-case orchestration
internal/repository/ Explicit pgx queries and transactions
migrations/       Reversible PostgreSQL schema migration
docs/             Application specification
```

The dependency direction is `handler -> service -> repository -> PostgreSQL`. Narrow service dependencies exist only where they enable isolated behavior tests; SQL and transaction boundaries remain visible in the concrete repositories.

## Operational behavior

- Requests receive an `X-Request-ID`; a valid caller-provided value is preserved.
- Completion logs include request ID, method, path, status, and duration in milliseconds.
- Request and response bodies, credentials, and raw SQL errors are not exposed in logs or API errors.
- `SIGINT` and `SIGTERM` stop new traffic, allow active requests to finish within the configured shutdown timeout, and then close the database pool.
- `/healthz` is intentionally a liveness check and does not query PostgreSQL.
