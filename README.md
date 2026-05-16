# Imago

Production-grade Go backend that converts JPG ↔ PNG via Temporal, with JWT auth,
RBAC quotas, rolling-24h limits, MinIO storage, and live WebSocket progress.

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
cmd/api        — HTTP server entrypoint (fx)
cmd/worker     — Temporal worker entrypoint (fx)
cmd/migrate    — One-shot schema migration + admin seeding

internal/app             — fx modules (Common, API, Worker)
internal/config          — Viper-backed Config struct
internal/logger          — Zap multi-sink (console/file/DB/ECS)
internal/sentryx         — Sentry init + Gin middleware
internal/auth            — JWT, bcrypt, refresh tokens, RBAC
internal/redisx          — quota (Lua), concurrency, ws-tickets, pub/sub
internal/storage         — MinIO client wrapper
internal/mongox          — Mongo client + job-metadata repo
internal/entdb           — Postgres pool + Ent client + audit-log sink writer
internal/ent             — Ent schemas (run `go generate` to produce the client)
internal/httpx           — Gin engine + router + middleware + handlers + DTOs
internal/conversion      — Submit() service (quota → upload → workflow start)
internal/temporal        — Temporal client, worker, workflows, activities
internal/ws              — gorilla/websocket hub bridging Redis → clients
internal/user            — Signup/Signin/ChangeRole service

deploy/                  — Dockerfiles, docker-compose, default config, .env.example
api/docs/                — swag-generated OpenAPI (stub included; regenerate with `scripts/swag.sh`)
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
