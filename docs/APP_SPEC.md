# Load Testing Lab — Application Specification

## 1. Purpose

Build a small backend application specifically for load-testing experiments.

The application is **not** intended to be a complete e-commerce system. Its purpose is to provide a controlled environment for testing different backend bottlenecks:

1. Database read workload
2. Transactional database write workload
3. Expensive aggregation/report workload

The application should be simple enough that performance behavior is easy to understand and reproduce.

---

## 2. Tech Stack

- Language: Go
- Database: PostgreSQL
- HTTP: Go standard library or a lightweight router
- Database driver: `pgx`
- Configuration: environment variables
- Migration: SQL migration files
- Logging: structured logging
- Containerization: Docker
- Local development: Docker Compose

Avoid unnecessary frameworks and abstractions.

---

## 3. Scope

### In Scope

- HTTP API
- PostgreSQL persistence
- Database migrations
- Seed data
- Structured request logging
- Graceful shutdown
- Database connection pooling
- Dockerfile
- Docker Compose for local development
- Basic health endpoint
- Three endpoints specifically designed for load testing

### Out of Scope

Do **not** implement:

- Authentication
- Authorization
- User registration
- Payment
- Cart
- Product management CRUD
- Admin panel
- Message queue
- Redis
- Kubernetes
- Nginx
- Terraform
- Distributed tracing
- Complex domain architecture

Those can be introduced later as separate experiments.

---

## 4. Application Architecture

Keep the structure simple and explicit.

```text
cmd/
  api/
    main.go

internal/
  config/
  handler/
  service/
  repository/
  model/

migrations/
scripts/

Dockerfile
docker-compose.yml
.env.example
README.md
```

Preferred dependency flow:

```text
HTTP Handler
    ↓
Service
    ↓
Repository
    ↓
PostgreSQL
```

Do not introduce repository interfaces unless they provide a concrete benefit.

The code should prioritize readability over abstraction.

---

## 5. Database Schema

### products

```sql
CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    price BIGINT NOT NULL,
    stock INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

`price` represents the smallest currency unit.

Example:

```text
100000 = Rp1,000.00
```

Add an index:

```sql
CREATE INDEX idx_products_name ON products(name);
```

---

### orders

```sql
CREATE TABLE orders (
    id BIGSERIAL PRIMARY KEY,
    total_amount BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### order_items

```sql
CREATE TABLE order_items (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES orders(id),
    product_id BIGINT NOT NULL REFERENCES products(id),
    quantity INTEGER NOT NULL,
    unit_price BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

Indexes:

```sql
CREATE INDEX idx_order_items_order_id
ON order_items(order_id);

CREATE INDEX idx_order_items_product_id
ON order_items(product_id);

CREATE INDEX idx_orders_created_at
ON orders(created_at);
```

---

## 6. Seed Data

Provide a seed script.

Minimum dataset:

```text
products: 10,000 rows
orders: optional
order_items: optional
```

Product values can be generated automatically.

Example:

```text
Product 1
Product 2
Product 3
...
Product 10000
```

Use varied prices and stock quantities.

The seed command should be documented in `README.md`.

---

# 7. API Endpoints

The three endpoints below are the primary workload targets.

---

## 7.1 GET /products/{id}

### Purpose

Represent a simple database read workload.

### Request

```http
GET /products/123
```

### Behavior

Execute a database query:

```sql
SELECT
    id,
    name,
    price,
    stock,
    created_at
FROM products
WHERE id = $1;
```

Do not cache the result.

### Successful Response

HTTP `200`

```json
{
  "id": 123,
  "name": "Product 123",
  "price": 1500000,
  "stock": 95,
  "created_at": "2026-08-19T10:00:00Z"
}
```

### Not Found

HTTP `404`

```json
{
  "error": "product not found"
}
```

### Experiment Target

Used to observe:

- DB connection pool behavior
- Indexed query performance
- Application throughput
- CPU utilization
- Network overhead
- Horizontal application scaling

---

## 7.2 POST /orders

### Purpose

Represent a transactional write workload.

### Request

```http
POST /orders
Content-Type: application/json
```

```json
{
  "product_id": 123,
  "quantity": 2
}
```

### Validation

Requirements:

```text
product_id > 0
quantity > 0
```

Invalid input returns HTTP `400`.

---

### Transaction Behavior

The operation must run inside a PostgreSQL transaction.

Pseudo flow:

```text
BEGIN

SELECT product
FOR UPDATE

validate stock

INSERT order

INSERT order_item

UPDATE product stock

COMMIT
```

Recommended query:

```sql
SELECT
    id,
    price,
    stock
FROM products
WHERE id = $1
FOR UPDATE;
```

If:

```text
stock < requested quantity
```

return HTTP `409 Conflict`.

The stock update must be safe against concurrent requests.

---

### Successful Response

HTTP `201`

```json
{
  "order_id": 1001,
  "product_id": 123,
  "quantity": 2,
  "total_amount": 3000000
}
```

---

### Experiment Target

Used to observe:

- Transaction throughput
- Row locking
- Lock contention
- Database write performance
- Connection pool saturation
- Concurrent updates
- Application vs database bottlenecks

A useful load-test experiment later will intentionally send many requests against the **same product ID** to create lock contention.

Another experiment can use random product IDs to reduce contention.

---

## 7.3 GET /reports/sales-summary

### Purpose

Represent a more expensive database workload.

### Request

```http
GET /reports/sales-summary
```

Optional query parameters:

```text
from
to
```

Example:

```http
GET /reports/sales-summary?from=2026-08-01&to=2026-08-31
```

---

### Behavior

Run an aggregation query involving orders and order items.

Example:

```sql
SELECT
    COUNT(DISTINCT o.id) AS total_orders,
    COUNT(oi.id) AS total_items,
    COALESCE(SUM(oi.quantity * oi.unit_price), 0) AS total_revenue,
    COALESCE(AVG(o.total_amount), 0) AS average_order_value
FROM orders o
JOIN order_items oi
    ON oi.order_id = o.id
WHERE o.created_at >= $1
  AND o.created_at < $2;
```

Do not cache the result.

### Successful Response

HTTP `200`

```json
{
  "total_orders": 10000,
  "total_items": 25000,
  "total_revenue": 12500000000,
  "average_order_value": 1250000
}
```

---

### Experiment Target

Used to observe:

- Aggregation query cost
- CPU load
- Database CPU load
- Query planning
- Index effectiveness
- Effect of growing dataset size
- Slow-query behavior

---

# 8. Operational Endpoint

Operational endpoints are **not part of the three main workload endpoints**.

## GET /healthz

Response:

HTTP `200`

```json
{
  "status": "ok"
}
```

The endpoint should verify that the application is alive.

It does not need to execute a database query.

---

# 9. Configuration

All runtime configuration must come from environment variables.

Example:

```env
APP_PORT=8080

DB_HOST=localhost
DB_PORT=5432
DB_NAME=loadtest
DB_USER=loadtest
DB_PASSWORD=loadtest
DB_SSLMODE=disable

DB_MAX_CONNS=20
DB_MIN_CONNS=2
DB_MAX_CONN_LIFETIME=30m

HTTP_READ_TIMEOUT=5s
HTTP_WRITE_TIMEOUT=10s
HTTP_IDLE_TIMEOUT=60s

LOG_LEVEL=info
```

Provide:

```text
.env.example
```

Do not commit real secrets.

---

# 10. Database Connection Pool

Use `pgxpool`.

The pool configuration must be controlled through environment variables.

At minimum expose:

```text
DB_MAX_CONNS
DB_MIN_CONNS
DB_MAX_CONN_LIFETIME
```

This is important because connection pool size will later become one of the load-testing variables.

Avoid hard-coding pool values.

---

# 11. HTTP Server

The HTTP server must have configurable timeouts.

At minimum:

```text
ReadTimeout
WriteTimeout
IdleTimeout
```

Implement graceful shutdown using OS signals.

Expected behavior:

```text
SIGINT / SIGTERM
        ↓
stop accepting new requests
        ↓
finish active requests
        ↓
close database pool
        ↓
exit
```

---

# 12. Logging

Use structured logs.

Every request should include:

```text
request_id
method
path
status
duration_ms
```

Example:

```json
{
  "level": "info",
  "request_id": "abc123",
  "method": "GET",
  "path": "/products/123",
  "status": 200,
  "duration_ms": 12
}
```

Do not log request or response bodies by default.

Do not log secrets.

If the incoming request does not contain a request ID, generate one.

Header:

```text
X-Request-ID
```

---

# 13. Error Response Format

Use a consistent error format.

Example:

```json
{
  "error": "product not found"
}
```

Do not expose:

- SQL errors
- stack traces
- database credentials
- internal implementation details

Unexpected errors return:

HTTP `500`

```json
{
  "error": "internal server error"
}
```

The detailed error should only appear in server logs.

---

# 14. Docker

Provide a production-oriented multi-stage Dockerfile.

Expected stages:

```text
Go builder
    ↓
compile static-ish application binary
    ↓
small runtime image
```

Application container must listen on:

```text
8080
```

unless overridden by configuration.

---

# 15. Docker Compose

Provide a local environment containing:

```text
app
postgres
```

Example topology:

```text
localhost
    │
    ▼
Go App :8080
    │
    ▼
PostgreSQL :5432
```

Docker Compose should make it easy to:

```bash
docker compose up
```

and have the local application running.

Persistent PostgreSQL storage should use a Docker volume.

---

# 16. Makefile

Provide a small Makefile.

Suggested targets:

```text
make run
make test
make build
make docker-up
make docker-down
make migrate-up
make seed
```

Keep the commands simple.

---

# 17. Tests

Minimum automated tests:

### Unit Tests

Test service behavior for:

- invalid order quantity
- insufficient stock
- product not found

### Integration Tests

Test repository/database behavior for:

- get product
- create order
- stock decrement
- transaction rollback
- concurrent order creation

Do not aim for arbitrary code coverage targets.

Prioritize important behavior.

---

# 18. Performance Requirements

Do not optimize prematurely.

The initial implementation should prioritize correctness and observability.

However:

- avoid N+1 queries
- use prepared/parameterized queries
- configure connection pooling
- avoid unnecessary JSON allocations where practical
- do not add artificial sleeps
- do not add caching

The goal is to establish a clean baseline before performance optimizations are introduced.

---

# 19. Dataset Growth

The seed tool should allow specifying dataset size.

Example:

```bash
go run ./cmd/seed --products=10000
```

Future experiments may require:

```text
10K products
100K products
1M products
```

The application code should not assume a fixed number of rows.

---

# 20. Future Experiments

Do not implement these in the initial version, but design the project so they can be introduced later.

### Infrastructure

- Nginx reverse proxy
- Nginx load balancing
- Multiple application instances
- Multiple VPS nodes
- Terraform infrastructure
- Ansible provisioning

### Performance

- PostgreSQL index experiments
- connection pool tuning
- HTTP server tuning
- Redis caching
- read replicas
- application horizontal scaling

### Observability

- Prometheus metrics
- Grafana dashboards
- PostgreSQL metrics
- pprof
- tracing

### Load Testing

k6 scripts will later target:

```text
GET /products/{id}
POST /orders
GET /reports/sales-summary
```

Scenarios should include:

```text
constant load
ramping load
spike load
stress test
soak test
```

---

# 21. Implementation Principles

Codex should follow these rules while implementing the repository.

1. Keep the application intentionally small.
2. Prefer Go standard library and lightweight dependencies.
3. Do not implement features outside this specification unless required for correctness.
4. Do not create unnecessary abstractions.
5. SQL should remain visible and easy to inspect.
6. Configuration must be externalized.
7. Database behavior must be deterministic enough for repeatable experiments.
8. All three workload endpoints must hit PostgreSQL.
9. Do not introduce caching in the baseline implementation.
10. Prioritize code that is easy to profile and benchmark.

---

# 22. Definition of Done

The initial application is complete when all of the following work:

```bash
docker compose up
```

Application becomes available at:

```text
http://localhost:8080
```

Health check:

```bash
curl http://localhost:8080/healthz
```

Product read:

```bash
curl http://localhost:8080/products/1
```

Order creation:

```bash
curl \
  -X POST \
  -H "Content-Type: application/json" \
  -d '{"product_id":1,"quantity":1}' \
  http://localhost:8080/orders
```

Sales report:

```bash
curl \
  "http://localhost:8080/reports/sales-summary?from=2026-08-01&to=2026-09-01"
```

The repository must include enough seed data for all endpoints to produce meaningful results.

---

# 23. Initial Deliverable

For the first implementation, generate:

```text
Go application
PostgreSQL schema
SQL migrations
seed command
Dockerfile
docker-compose.yml
.env.example
Makefile
README.md
unit tests
integration tests
```

Do **not** generate Terraform, Nginx, k6, Redis, Prometheus, or Grafana yet.

Those will be added as separate stages after the baseline application is running correctly.
