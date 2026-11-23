# Nalar CBT

Aplikasi Computer Based Test (CBT) untuk sekolah, ditulis dari nol dengan Go.
Target: **100.000 peserta serentak**, Linux container.

- Rencana & arsitektur: [PLAN.md](PLAN.md)
- Daftar task & DoD: [docs/TASKS.md](docs/TASKS.md)
- Spesifikasi perilaku: [docs/spec/](docs/spec/)

## Stack

| Lapisan | Pilihan |
|---|---|
| Bahasa | Go 1.23 |
| HTTP | Fiber v2 |
| DB | PostgreSQL 16 + pgx/v5 + sqlc + goose |
| Cache/antrian | Redis 7 (cache, sesi, Streams) |
| Storage | MinIO / S3 |
| UI admin | templ + htmx + Alpine.js + Tailwind |
| Exam client | TypeScript (Vite), di-embed ke binary |

## Development (Docker)

Host hanya butuh `docker` + `make`. Semua perintah Go/sqlc/templ/goose dijalankan
di container `tools` (lihat PLAN §2.2a).

```sh
make up      # nyalakan postgres, redis, minio, app, worker
make dev     # up + ikuti log app
make check   # go vet + golangci-lint + go test ./...
make sh      # shell di container tools
make down    # matikan
make reset   # hapus volume data dev
```

Port dev: app `9989`, Postgres `5435`, PgBouncer `6435`, Redis `6380`,
MinIO `9010` (API) / `9011` (console).

## Struktur

```
cmd/server   HTTP + WebSocket (stateless, bisa banyak replika)
cmd/worker   job latar: flush jawaban, auto-submit, statistik
cmd/tool     CLI: migrate, seed, import-legacy, backup
internal/    config, db, domain, service, http, worker, storage, legacy
web/         templ components + exam client
deploy/      Dockerfile produksi & dev
docs/        spec perilaku + ADR
```
