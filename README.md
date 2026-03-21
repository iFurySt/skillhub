# skillhub

`skillhub` is a small open source skills registry built in Go.

It includes:

- `cmd/skillhub`: a Gin HTTP service with PostgreSQL/MySQL support through GORM
- `cmd/skillhub-cli`: a Cobra CLI for searching, installing, upgrading, listing, and self-upgrading skills
- optional Redis acceleration for single, Sentinel, and Cluster deployments
- MinIO-backed managed skill package storage
- embedded HTML for basic registry management
- `.env` / `env` configuration loading

## Features

- Database driver switch via config: `postgres` or `mysql`
- Stateless HTTP API suitable for multi-replica deployment
- Redis cache for skill detail, manifest, and list endpoints
- Skill zip upload, metadata extraction from `SKILL.md`, and object storage through MinIO/S3-compatible storage
- Skills CRUD with search support and multi-tag filtering
- Lockfile-based local skill installation
- Upgrade flow based on installed `config.json`
- Optional `openclaw` install mode

## Quick Start

Create `.env`:

```env
SKILLHUB_HTTP_ADDR=:8080
SKILLHUB_DB_DRIVER=postgres
SKILLHUB_DB_DSN=postgres://postgres:postgres@127.0.0.1:5432/skillhub?sslmode=disable
SKILLHUB_LOG_LEVEL=info
SKILLHUB_CLI_API_BASE_URL=http://127.0.0.1:8080
SKILLHUB_REDIS_ENABLED=true
SKILLHUB_REDIS_MODE=single
SKILLHUB_REDIS_ADDRS=127.0.0.1:6379
SKILLHUB_PUBLIC_BASE_URL=http://127.0.0.1:8080
SKILLHUB_STORAGE_ENABLED=true
SKILLHUB_STORAGE_ENDPOINT=127.0.0.1:9000
SKILLHUB_STORAGE_BUCKET=skillhub
SKILLHUB_STORAGE_ACCESS_KEY=minioadmin
SKILLHUB_STORAGE_SECRET_KEY=minioadmin
```

Run the server:

```bash
go run ./cmd/skillhub
```

Run the CLI:

```bash
go run ./cmd/skillhub-cli search prompt
go run ./cmd/skillhub-cli search prompt --tag prompt --tag ai
go run ./cmd/skillhub-cli install prompt-wizard
go run ./cmd/skillhub-cli list --tag prompt
```

Run with containers:

```bash
docker compose up --build
```

Then run the end-to-end smoke test:

```bash
./scripts/e2e.sh
```

Use MySQL instead of PostgreSQL:

```bash
docker compose --profile mysql up --build mysql redis app-mysql
```

Then test it:

```bash
BASE_URL=http://127.0.0.1:8081 ./scripts/e2e.sh
```

Use Redis Sentinel:

```bash
docker compose --profile redis-sentinel up --build postgres redis-master redis-replica-1 redis-replica-2 redis-sentinel-1 redis-sentinel-2 redis-sentinel-3 app-sentinel
```

Then set:

```env
SKILLHUB_REDIS_ENABLED=true
SKILLHUB_REDIS_MODE=sentinel
SKILLHUB_REDIS_ADDRS=127.0.0.1:26379,127.0.0.1:26380,127.0.0.1:26381
SKILLHUB_REDIS_MASTER_NAME=mymaster
```

Use Redis Cluster:

```bash
docker compose --profile redis-cluster up --build postgres redis-cluster app-cluster
```

Then set:

```env
SKILLHUB_REDIS_ENABLED=true
SKILLHUB_REDIS_MODE=cluster
SKILLHUB_REDIS_ADDRS=127.0.0.1:7000,127.0.0.1:7001,127.0.0.1:7002
```

## API

- `GET /healthz`
- `GET /`
- `GET /api/v1/skills` with `query`, `tag`, `tags`, `limit`, `offset`
- `POST /api/v1/skills`
- `POST /api/v1/skills/upload`
- `GET /api/v1/skills/:slug`
- `PUT /api/v1/skills/:slug`
- `DELETE /api/v1/skills/:slug`
- `GET /api/v1/skills/:slug/manifest`
- `GET /api/v1/skills/:slug/archive`

## Skill Metadata

Each uploaded skill zip must include a `SKILL.md` with YAML front matter.

- `name`: required, max 64 chars, lowercase letters/numbers/hyphens only, no XML tags, no `anthropic` or `claude`
- `description`: required, non-empty, max 1024 chars, no XML tags
- `label`: optional display name for UI/CLI, useful for Chinese labels

Example:

```md
---
name: prompt-wizard
label: 提示词向导
description: Generate prompts and use it when users need prompt drafting help.
---
```

The list/search API supports repeated `tag` filters and comma-separated `tags`, for example:

```bash
curl 'http://127.0.0.1:8080/api/v1/skills?tag=prompt&tag=ai'
curl 'http://127.0.0.1:8080/api/v1/skills?query=prompt&tags=prompt,ai'
```

## Tests

```bash
go test ./...
```
