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
| Storage | Folder lokal (Dokploy, satu server) atau MinIO / S3 |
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

## Deploy ke Dokploy

Tidak ada yang perlu diisi di tab Environment.

1. Buat aplikasi **Compose** dari repo ini. Compose path: `./docker-compose.yml` (bawaan Dokploy).
2. Klik **Deploy**. Saat pertama kali jalan, password database dibuat acak dan disimpan di volume `secrets`, migrasi database berjalan, dan akun admin pertama dibuat. File media (gambar, audio) disimpan di volume `media`; tidak ada MinIO.
3. Buka tab **Logs**, pilih service `setup`. Di sana tertulis username (`admin`) dan password login pertama.
4. Tab **Domains**: tambahkan domain untuk service `app`, port `9989`, HTTPS aktif. Login di `https://<domain>/dapur`, lalu ganti password di menu Profil.

Deploy berikutnya memakai password yang sama dan tidak membuat admin baru. Bila ingin menentukan password sendiri, isi `POSTGRES_PASSWORD` atau `ADMIN_PASSWORD` di tab Environment **sebelum deploy pertama**; setelah itu nilainya tidak dipakai lagi.

Untuk banyak replika, MinIO, PgBouncer, dan observability pakai `deploy/compose.prod.yml`. Penyimpanan dipilih lewat `STORAGE_DRIVER` (`s3` bawaan, atau `local` dengan `STORAGE_DIR`).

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
