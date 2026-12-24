# Ikut mengembangkan Nalar CBT

Laporan bug dan usulan fitur ditulis di [Issues](https://github.com/Sahilul/Nalar-CBT/issues). Untuk bug, sertakan versi (`nalar status`), langkah kejadiannya, dan tangkapan layar tanpa data siswa.

## Menjalankan di komputer sendiri

Yang dibutuhkan hanya Docker dan `make`. Perintah Go, sqlc, templ, dan goose dijalankan di dalam container.

```sh
git clone https://github.com/Sahilul/Nalar-CBT.git
cd Nalar-CBT
make up
```

Buka `http://localhost:9989` dan isi Setup awal. Data contoh untuk mencoba layar siswa dimasukkan dengan `make seed-demo`; siswa dengan nomor ujian `DEMO001` perlu dibuat dulu di menu Peserta.

| Perintah | Kegunaan |
|---|---|
| `make up` | menyalakan app, worker, Postgres, Redis, dan MinIO |
| `make dev` | sama dengan `make up`, lalu menampilkan log app |
| `make templ` | membangun ulang templat setelah berkas `.templ` diubah |
| `make css` | membangun ulang CSS setelah `assets/css/input.css` diubah |
| `make check` | `go vet`, `golangci-lint`, dan semua tes |
| `make sh` | membuka shell di container pengembangan |
| `make down` | mematikan semua layanan |
| `make reset` | menghapus data pengembangan |

Port yang dipakai: app `9989`, Postgres `5435`, PgBouncer `6435`, Redis `6380`, MinIO `9010` (API) dan `9011` (konsol).

## Susunan kode

| Folder | Isi |
|---|---|
| `cmd/server` | server HTTP dan WebSocket |
| `cmd/worker` | pekerjaan latar: menyimpan jawaban, menutup ujian yang waktunya habis, statistik |
| `cmd/tool` | perintah migrasi, backup, dan impor |
| `internal/` | aturan ujian, database, halaman admin, dan aplikasi siswa |
| `assets/css` | sumber CSS halaman admin |
| `deploy/`, `installer/` | Dockerfile, compose produksi, Helm, dan pemasang VPS |
| `scripts/` | uji beban, uji browser, dan data contoh |

Menu, izin, dan API dijelaskan di [docs/DOKUMENTASI-FRONTEND.md](docs/DOKUMENTASI-FRONTEND.md). Contoh komponen halaman admin ada di `/dapur/acuan-ui` pada aplikasi yang sedang berjalan.

## Mengirim perubahan

1. Buat branch dari `main`, atau fork repo ini.
2. Jalankan `make check` sampai lulus. Ikutkan berkas hasil `make templ` dan `make css`.
3. Kirim pull request ke `main`, lengkap dengan tangkapan layar bila tampilannya berubah.

Setiap perubahan yang masuk `main` dan lulus CI langsung menjadi image rilis. Kode yang Anda kirim dirilis dengan lisensi yang sama dengan repo ini, [AGPL v3](LICENSE).
