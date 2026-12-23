# Nalar CBT

Aplikasi Computer Based Test (CBT) untuk sekolah, ditulis dari nol dengan Go.
Target: **100.000 peserta serentak**, Linux container.

- Rencana & arsitektur: [PLAN.md](PLAN.md)
- Daftar task & DoD: [docs/TASKS.md](docs/TASKS.md)
- Spesifikasi perilaku: [docs/spec/](docs/spec/)

## Pasang di VPS baru

Untuk VPS Linux (disarankan Ubuntu 24.04) yang belum berisi situs lain. Tempel di terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/Sahilul/Nalar-CBT/main/installer/pasang.sh | sudo bash
```

Skrip ini memasang Docker, mengunduh image Nalar, lalu menampilkan alamat `http://IP-server`. Buka alamat itu dan isi **Setup awal**. Setelah itu server dikelola dengan perintah `nalar`: restart, hidupkan, matikan, status, update, cadangan, password admin, domain, dan log. Rinciannya di [docs/PANDUAN-DEPLOY.md](docs/PANDUAN-DEPLOY.md#15-pasang-di-satu-vps-dengan-perintah-nalar).

## Stack

| Lapisan | Pilihan |
|---|---|
| Bahasa | Go 1.26 |
| HTTP | Fiber v2 |
| DB | PostgreSQL 16 + pgx/v5 + sqlc + goose |
| Cache/antrian | Redis 7 (cache, sesi, Streams) |
| Storage | Folder lokal (Dokploy, satu server) atau MinIO / S3 |
| UI admin | templ + htmx + Alpine.js + Tailwind |
| Exam client | TypeScript (Vite), di-embed ke binary |

## Development (Docker)

Ambil dan jalankan kodenya:

```sh
git clone https://github.com/Sahilul/Nalar-CBT.git
cd Nalar-CBT
make up
```

Setelah menyala, buka `http://localhost:9989`.

Kerjakan perubahan di branch sendiri (atau fork), lalu kirim pull request ke
`main`. Jangan push langsung ke `main` atau `tampilan-baru`: `main` dipakai untuk
membangun rilis, dan `tampilan-baru` bisa langsung terpasang di situs. Menu,
peran, dan API untuk mengerjakan tampilan ada di
[docs/DOKUMENTASI-FRONTEND.md](docs/DOKUMENTASI-FRONTEND.md).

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
2. Tab **Domains**: tambahkan domain untuk service `app`, port `9989`, HTTPS aktif.
3. Klik **Deploy**. Password database dibuat acak dan disimpan di volume `secrets`, migrasi database berjalan otomatis, dan file media disimpan di volume `media` (tanpa MinIO).
4. Buka domainnya. Halaman **Setup awal** meminta data sekolah dan akun admin. Setelah disimpan, halaman berikutnya menjelaskan alamat login siswa (`/`) dan admin (`/dapur`). Halaman setup tertutup setelah akun pertama dibuat.

Lupa password admin: isi `ADMIN_RESET_PASSWORD` di tab Environment, deploy, login di `/dapur` dengan username `admin` dan password itu, lalu kosongkan lagi isian tersebut. Sesi login akun admin yang lama ikut berakhir. Cara ini juga dipakai bila semua akun admin terhapus: halaman setup tidak terbuka lagi setelah setup pertama.

IP siswa dan admin di log, audit, dan batas salah password diambil dari header `X-Forwarded-For` hanya bila koneksi datang dari proxy di `TRUSTED_PROXIES` (daftar IP/CIDR dipisah koma). `docker-compose.yml` mengisinya dengan jaringan privat Docker (`10.0.0.0/8,172.16.0.0/12`) karena app hanya dijangkau Traefik. Untuk server LAN tanpa proxy biarkan kosong.

`/metrics` memakai token Bearer `METRICS_TOKEN`. Bila tidak diisi, `docker-compose.yml` membuat token acak di volume `secrets` (`/run/nalar/metrics_token` di dalam container app).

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
