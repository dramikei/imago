# Imago

Production-grade Go backend that converts JPG ↔ PNG via Temporal, with JWT auth,
RBAC quotas, rolling-24h limits, MinIO storage, and live WebSocket progress.

## Highlights

- **Constructor-injected DI with [`go.uber.org/fx`](https://pkg.go.dev/go.uber.org/fx)** — every dependency (Postgres pool, Mongo client, Redis, MinIO, Temporal client, JWT manager, validators, handlers) is declared as a provider in [internal/app/common.go](internal/app/common.go) and assembled at startup. Lifecycle hooks (`fx.Hook{OnStart, OnStop}`) guarantee graceful shutdown of every resource — connection pools drained, Mongo disconnected, Sentry flushed — in the reverse order they came up. No global state, no init-order land mines.
- **Two binaries, one wiring graph** — [cmd/api](cmd/api) and [cmd/worker](cmd/worker) compose `app.Common` with either [internal/apiapp](internal/apiapp) or [internal/workerapp](internal/workerapp). The API binary is 71 MB and intentionally does **not** transitively pull in `libvips`/CGO, so it builds on a clean Go toolchain.
- **Durable workflows via Temporal** — [ConvertImageWorkflow](internal/temporal/workflows/convert.go) breaks the pipeline into download → convert → upload → metadata → finalize, each its own activity with retry policy (3 attempts, exponential backoff). Worker crashes mid-conversion resume from the last completed activity instead of starting over.
- **Atomic Redis Lua for quotas** — [rollingQuotaScript](internal/redisx/quota.go) does `ZREMRANGEBYSCORE` + `ZCARD` + conditional `ZADD` + `PEXPIRE` in a single round-trip, so a burst of concurrent uploads can't race past the daily limit. The same pattern in [acquireScript](internal/redisx/concurrency.go) gives a fail-closed parallelism semaphore with a 10-minute TTL safety net.
- **Refresh-token chains** — every refresh issues an opaque 256-bit token alongside a chain ID. Logout, role change, or detected reuse revokes the chain, invalidating every descendant token at once. Implemented in [internal/auth/refresh.go](internal/auth/refresh.go) with `GETDEL`-based single-use semantics.
- **Single-use WS tickets** — JWTs never appear in WebSocket URLs or access logs. The client POSTs `/ws/ticket`, gets a 30-second one-shot token, then connects; the server `GETDEL`s the ticket on upgrade. See [internal/redisx/wsticket.go](internal/redisx/wsticket.go) and [internal/ws/hub.go](internal/ws/hub.go).
- **Zap multi-sink with a custom `zapcore.Core`** — [internal/logger/db_core.go](internal/logger/db_core.go) batches log entries in memory and bulk-inserts via Ent (`AuditLog.CreateBulk`) on a flush ticker. [internal/logger/ecs.go](internal/logger/ecs.go) implements a custom `zapcore.Encoder` that emits Elastic Common Schema JSON for Datadog/Filebeat scraping. Console, file (lumberjack rotation), DB, and ECS sinks toggle independently via config.
- **Generics-based validation middleware** — `middleware.BindJSON[T]` / `BindQuery[T]` ([internal/httpx/middleware/validate.go](internal/httpx/middleware/validate.go)) hides Gin's binding + `go-playground/validator` plumbing behind a typed wrapper, so handlers stay one-liners: `req, ok := middleware.BindJSON[dto.SignupRequest](c); if !ok { return }`. Validation errors come back as structured JSON listing `field`/`rule`/`param` triples.
- **Ent + Atlas schema management** — entity schemas in [internal/ent/schema](internal/ent/schema) generate a strongly-typed client, with versioned Atlas migrations as the production path and idempotent `Schema.Create` for dev. The migrate binary also seeds an admin user from env on first boot.
- **MIME sniffing, not header trusting** — [conversion.detectFormat](internal/conversion/service.go) reads the first 512 bytes through `http.DetectContentType` so clients can't forge a JPG by sending `Content-Type: image/jpeg`.
- **Workflow-deterministic semaphore release** — concurrency slots are released inside the workflow's `defer` using `workflow.NewDisconnectedContext`, so cancellation can't leak slots and a worker crash is caught by the Redis TTL.
- **`http.MaxBytesReader` upload cap** — multipart bodies are wrapped at the middleware layer ([httpx/router.go](internal/httpx/router.go)) so oversize uploads short-circuit before any allocation.
- **Tested with `miniredis`** — Redis Lua scripts, ticket round-trips, and refresh-token chain revocation all run against an in-process Redis in unit tests — no Docker required for `go test ./...`.

## Stack

| Concern        | Choice                                                            |
| -------------- | ----------------------------------------------------------------- |
| HTTP           | Gin, Swagger via [swaggo/swag](https://github.com/swaggo/swag)     |
| AuthN/AuthZ    | JWT (HS256) + Redis-backed refresh tokens, RBAC (free/paid/admin) |
| Workflows      | Temporal SDK (`go.temporal.io/sdk`)                               |
| Image proc     | libvips via [h2non/bimg](https://github.com/h2non/bimg)            |
| Postgres       | Ent ORM (`entgo.io/ent`), pgx driver                              |
| MongoDB        | Official `go.mongodb.org/mongo-driver`                            |
| Redis          | `redis/go-redis/v9` (quota Lua, semaphores, pub/sub, ws-tickets)  |
| Object storage | MinIO (`minio-go/v7`, S3-compatible)                              |
| Config         | Viper + `IMAGO_*` env overrides                                   |
| Logging        | Zap multi-sink: console / file / DB / ECS                         |
| Errors         | Sentry                                                            |
| DI             | `go.uber.org/fx`                                                  |
| Validation     | `go-playground/validator/v10`                                     |
| Tests          | `stretchr/testify`, miniredis                                     |

## Layout

```
imago/
├── cmd/
│   ├── api/main.go                  # HTTP server entrypoint (fx)
│   ├── worker/main.go               # Temporal worker entrypoint (fx)
│   └── migrate/main.go              # one-shot schema migration + admin seed
│
├── internal/
│   ├── app/common.go                # shared fx providers (db, redis, s3, …)
│   ├── apiapp/module.go             # API-only fx module (no CGO/libvips)
│   ├── workerapp/module.go          # worker-only fx module (pulls bimg)
│   │
│   ├── config/config.go             # Viper-backed Config struct
│   ├── logger/
│   │   ├── logger.go                # zapcore.Tee builder
│   │   ├── db_core.go               # batched Postgres sink
│   │   └── ecs.go                   # Elastic Common Schema encoder
│   ├── sentryx/sentry.go            # Sentry init + Gin middleware + Zap hook
│   │
│   ├── auth/
│   │   ├── jwt.go                   # HS256 access tokens
│   │   ├── password.go              # bcrypt hash/verify
│   │   ├── refresh.go               # Redis-backed refresh-token chains
│   │   └── rbac.go                  # Role enum + helpers
│   │
│   ├── redisx/
│   │   ├── quota.go                 # rolling-24h Lua script
│   │   ├── concurrency.go           # parallelism semaphore (Lua)
│   │   ├── wsticket.go              # single-use ws ticket store
│   │   └── pubsub.go                # progress publish/subscribe
│   │
│   ├── storage/s3.go                # MinIO client wrapper
│   ├── mongox/
│   │   ├── client.go                # Mongo Connect + Ping
│   │   └── metadata.go              # job_metadata repo
│   ├── entdb/
│   │   ├── client.go                # Postgres pool + Ent client
│   │   └── auditlog_writer.go       # logger.DBWriter implementation
│   ├── ent/                         # generated client (run `go generate`)
│   │   └── schema/                  # User, Job, AuditLog schemas
│   │
│   ├── httpx/
│   │   ├── server.go                # http.Server lifecycle hook
│   │   ├── router.go                # /api/v1 routes + Swagger
│   │   ├── middleware/              # auth, rbac, validate, recovery, …
│   │   ├── handlers/                # auth, admin, conversion, ws, health
│   │   └── dto/                     # request/response structs
│   │
│   ├── conversion/service.go        # Submit(): quota → upload → workflow
│   ├── temporal/
│   │   ├── client.go                # Temporal SDK client
│   │   ├── workflows/convert.go     # ConvertImageWorkflow
│   │   └── activities/activities.go # bimg-backed conversion activities
│   ├── ws/hub.go                    # gorilla/websocket ↔ Redis bridge
│   └── user/service.go              # Signup, Signin, ChangeRole
│
├── api/docs/docs.go                 # swag-generated OpenAPI (regen via scripts/swag.sh)
├── deploy/
│   ├── Dockerfile.api               # distroless, no CGO
│   ├── Dockerfile.worker            # libvips42 runtime for bimg
│   ├── Dockerfile.migrate           # one-shot migrator
│   ├── docker-compose.yml           # postgres, mongo, redis, minio, temporal, …
│   ├── config.yaml                  # default config
│   └── .env.example                 # required env overrides
└── scripts/swag.sh                  # regenerate Swagger docs
```

## First-time setup

```bash
# 1) Install Go ≥ 1.23
# 2) Generate Ent client + Swagger docs
go install github.com/swaggo/swag/cmd/swag@latest
go mod download
go generate ./internal/ent
./scripts/swag.sh

# 3) Spin everything up
cp deploy/.env.example deploy/.env   # fill in IMAGO_JWT_SECRET etc.
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up --build
```

## Endpoints (all under `/api/v1`)

| Method | Path                       | Auth     | Notes                            |
| ------ | -------------------------- | -------- | -------------------------------- |
| GET    | `/health`                  | none     | `{"status":"ok"}`                |
| GET    | `/docs/*`                  | none     | Swagger UI                       |
| POST   | `/auth/signup`             | none     | role = free                      |
| POST   | `/auth/signin`             | none     | returns access + refresh tokens  |
| POST   | `/auth/refresh`            | refresh  | rotates refresh, returns access  |
| POST   | `/auth/logout`             | JWT      | revokes refresh chain            |
| GET    | `/me`                      | JWT      | profile + remaining quota        |
| GET    | `/admin/users`             | admin    | list users                       |
| PATCH  | `/admin/users/:id/role`    | admin    | promote/demote                   |
| POST   | `/convert`                 | JWT      | multipart file upload            |
| GET    | `/jobs`                    | JWT      | user's jobs (admin sees all)     |
| GET    | `/jobs/:id`                | JWT      | status + metadata                |
| GET    | `/jobs/:id/download`       | JWT      | streams converted file           |
| POST   | `/ws/ticket`               | JWT      | single-use ticket bound to job   |
| GET    | `/ws/connect?ticket=...`   | ticket   | WebSocket — JSON progress frames |

## Quota

Rolling-24h daily quota + parallel-in-flight limit, both enforced in Redis
**before** the Temporal workflow starts. The concurrency semaphore is released
by the workflow's `defer` (success or failure), with a 10-minute Redis TTL as a
crash-safety net.

| Role  | Daily | Parallel  |
| ----- | ----- | --------- |
| free  | 10    | 1         |
| paid  | 100   | 10        |
| admin | ∞     | ∞         |

Adjust per-role via the `quota.*` config block or `IMAGO_QUOTA_FREE_DAILY_LIMIT` etc.

## Logging

Zap fan-out controlled by `log.{console,file,db,ecs}.enabled`:

- **console** — colored, human-readable, stdout
- **file** — JSON with lumberjack rotation
- **db** — batched inserts into the `audit_logs` Postgres table (via the Ent
  `AuditLog` schema). Use the `audit_log_writer.go` wiring or attach your own
  `logger.DBWriter`.
- **ecs** — Elastic Common Schema JSON file, scraped by Datadog/Filebeat
  sidecar for ECS or Datadog ingest

Sentry: when `sentry.enabled=true`, the Gin middleware reports panics and 5xx,
and the Zap hook forwards `Error+` log entries to Sentry.

## Testing

```bash
go test ./...
```

Covers JWT roundtrip + expiry, bcrypt salting, role parsing, Redis rolling
quota & concurrency Lua scripts (via miniredis), refresh-token rotation and
chain revocation, ws-ticket single-use, and image-format sniffing.

## Production notes

- **Atlas migrations** — `cmd/migrate` uses Ent's idempotent `Schema.Create`
  by default. For production-versioned migrations run:
  ```bash
  atlas migrate diff --to "ent://internal/ent/schema" \
    --dev-url "docker://postgres/16/dev?search_path=public" \
    --dir "file://migrations"
  atlas migrate apply --url $IMAGO_POSTGRES_DSN --dir file://migrations
  ```
- **`bimg`/`libvips`** — the worker image installs `libvips-dev` to compile
  and `libvips42` to run. Don't strip CGO from the worker build.
- **WS origin** — `internal/ws/hub.go` accepts any Origin; tighten the
  `CheckOrigin` function before exposing publicly.
- **Multipart cap** — `server.max_upload_bytes` (default 25 MiB) is enforced
  with `http.MaxBytesReader` so over-sized bodies short-circuit early.

## Manual end-to-end smoke

```bash
# Health
curl http://localhost:8080/api/v1/health

# Swagger UI
open http://localhost:8080/api/v1/docs/index.html

# Sign up + sign in
curl -X POST -H 'Content-Type: application/json' \
  -d '{"email":"a@b.c","password":"hunter2hunter"}' \
  http://localhost:8080/api/v1/auth/signup

TOKENS=$(curl -s -X POST -H 'Content-Type: application/json' \
  -d '{"email":"a@b.c","password":"hunter2hunter"}' \
  http://localhost:8080/api/v1/auth/signin)
ACCESS=$(echo "$TOKENS" | jq -r .access_token)

# Submit a conversion
JOB=$(curl -s -X POST -H "Authorization: Bearer $ACCESS" \
  -F file=@sample.jpg http://localhost:8080/api/v1/convert | jq -r .job_id)

# Ticket → ws
TICKET=$(curl -s -X POST -H "Authorization: Bearer $ACCESS" \
  -H 'Content-Type: application/json' \
  -d "{\"job_id\":\"$JOB\"}" \
  http://localhost:8080/api/v1/ws/ticket | jq -r .ticket)
wscat -c "ws://localhost:8080/api/v1/ws/connect?ticket=$TICKET"

# Download once status=succeeded
curl -O -H "Authorization: Bearer $ACCESS" \
  http://localhost:8080/api/v1/jobs/$JOB/download
```
