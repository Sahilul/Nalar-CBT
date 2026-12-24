# Panduan Deploy Nalar CBT

Panduan ini menjelaskan cara memasang Nalar CBT di server produksi untuk tiga
profil skala.

## 1. Prasyarat

- Docker Engine 24+ dan Docker Compose v2 di server.
- Domain dan sertifikat TLS (Let's Encrypt atau sertifikat internal).
- Reverse proxy (nginx atau traefik) di depan aplikasi untuk TLS dan
  load balancing.
- RAM dan disk sesuai profil pada tabel di bawah.

## 2. Profil skala

| Profil | Peserta serentak | Komponen |
|---|---|---|
| `single` | sampai 3.000 | 1 VM: app, worker, Postgres, Redis, MinIO |
| `medium` | sampai 20.000 | 3-4 app, 1 worker, Postgres + replica + PgBouncer, Redis + replica |
| `large` | sampai 100.000 | 10-20 app (2 vCPU), 2 worker, Postgres 16 vCPU/64 GB + replica, Redis Sentinel/Cluster, MinIO 4 node |

Berkas `deploy/compose.prod.yml` menyediakan profil `single`, `medium`, dan
`large`. Profil `medium` dan `large` menambahkan PgBouncer; replika database dan
Redis cluster disiapkan terpisah di infrastruktur.

## 3. Build image

```
make image
docker tag nalar/server:dev registry.contoh.id/nalar/server:1.0.0
docker push registry.contoh.id/nalar/server:1.0.0
```

Image produksi memakai distroless dan berisi tiga binary: `server`, `worker`,
dan `tool`.

## 4. Menyiapkan konfigurasi

1. Salin contoh konfigurasi:

   ```
   cp .env.example .env
   ```

2. Sesuaikan nilai wajib berikut:

   | Variabel | Keterangan |
   |---|---|
   | `APP_ENV` | `production` |
   | `HTTP_PORT` | `9989` |
   | `DATABASE_URL` | DSN Postgres produksi |
   | `DATABASE_MAX_CONNS` | 20 untuk `single`, 50 untuk `medium`, 100 untuk `large` |
   | `REDIS_ADDR` | alamat Redis |
   | `S3_ENDPOINT` | endpoint MinIO/S3 |
   | `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_BUCKET` | kredensial objek storage |
   | `METRICS_TOKEN` | opsional; bila diisi, `/metrics` wajib `Authorization: Bearer <token>` |
   | `APP_KEY` | kunci server untuk mengenkripsi kunci API Koreksi AI; buat sekali dengan `head -c 32 /dev/urandom \| base64` dan jangan diganti setelah kunci API disimpan |

3. Jangan commit berkas `.env` ke repositori.

## 5. Menjalankan layanan

```
docker compose -f deploy/compose.prod.yml --profile single up -d
```

Untuk profil lain ganti `single` menjadi `medium` atau `large`.

## 6. Migrasi database dan akun admin

```
docker compose -f deploy/compose.prod.yml exec app /app/tool migrate
docker compose -f deploy/compose.prod.yml exec app /app/tool create-admin \
  -username admin -password 'GantiPasswordKuat' -name Administrator
```

Jalankan migrasi setiap kali ada versi baru. Migrasi bersifat maju (up) dan
idempoten.

## 7. Pemeriksaan kesehatan

- `GET /healthz` mengembalikan 200 bila proses hidup.
- `GET /readyz` mengembalikan 200 bila koneksi Postgres siap.
- `GET /metrics` menyediakan metrik Prometheus.

Healthcheck container memakai `tool healthcheck` yang memanggil `/healthz`.

## 8. Reverse proxy

Contoh konfigurasi nginx untuk profil `single`:

```
server {
    listen 443 ssl http2;
    server_name cbt.contoh.id;

    ssl_certificate     /etc/letsencrypt/live/cbt.contoh.id/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/cbt.contoh.id/privkey.pem;

    client_max_body_size 20m;

    location / {
        proxy_pass http://127.0.0.1:9989;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /ws {
        proxy_pass http://127.0.0.1:9989;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
    }
}
```

Untuk profil `medium` dan `large`, arahkan `proxy_pass` ke upstream berisi
beberapa alamat app.

## 9. Backup dan pemulihan

- Backup sistem: menu **Backup dan data** di Pengaturan. Hasilnya berkas
  zip berisi seluruh tabel dan media.
- Backup database terjadwal:

  ```
  docker compose -f deploy/compose.prod.yml exec -T postgres \
    pg_dump -U nalar nalar | gzip > backup-$(date +%F).sql.gz
  ```

- Backup objek media: salin volume `miniodata` atau gunakan `mc mirror`.

## 10. Pembaruan versi

1. Build dan push image versi baru.
2. Tarik image di server: `docker compose -f deploy/compose.prod.yml pull`.
3. Jalankan migrasi: `... exec app /app/tool migrate`.
4. Nyalakan ulang: `docker compose -f deploy/compose.prod.yml up -d`.

Lakukan pembaruan di luar jam ujian.

## 11. Catatan rilis image

Setiap rilis diberi tag versi semantik, misalnya `1.0.0`. Isi catatan rilis:

- Ringkasan fitur baru.
- Perubahan skema database beserta nomor migrasi.
- Perubahan konfigurasi atau variabel lingkungan.
- Langkah pembaruan khusus bila ada.

Tulis catatannya di halaman Releases GitHub.

## 12. Uji beban

Sebelum ujian berskala besar, jalankan uji beban k6 dengan skenario login,
memuat soal, autosave tiap 10 detik, lalu submit. Target:
p95 autosave di bawah 150 ms dan tingkat galat di bawah 0,1 persen.

## 13. Observabilitas

Aplikasi mengekspor metrik Prometheus di `/metrics`. Bila `METRICS_TOKEN`
diisi, endpoint ini wajib header `Authorization: Bearer <token>` (atur
`authorization.credentials_file` di Prometheus). Tanpa token, hanya permintaan
langsung dari IP loopback/privat tanpa header proxy (`X-Forwarded-For`,
`Forwarded`, `X-Real-Ip`) yang dilayani; selain itu 404.

Setelah upgrade dari versi lama, jalankan sekali
`tool fix-question-html` (coba dulu dengan `-dry-run`) untuk menormalkan teks
soal yang tersimpan ter-escape ganda.

Metrik yang tersedia:

| Metrik | Tipe | Label |
| --- | --- | --- |
| `nalar_http_requests_total` | counter | `method`, `route`, `status` |
| `nalar_http_request_duration_seconds` | histogram | `method`, `route` |
| `nalar_http_in_flight_requests` | gauge | - |
| `go_goroutines`, `go_memstats_*` | bawaan Go | - |
| `process_resident_memory_bytes`, `process_cpu_seconds_total` | bawaan proses | - |

Label `route` memakai pola route Fiber (mis. `/dapur/peserta/:id`), bukan URL
mentah, sehingga jumlah deret metrik tetap terkendali.

### 13.1 Menjalankan Prometheus dan Grafana

Keduanya berada pada profil `observability` dan dapat digabung dengan profil
skala mana pun:

```bash
docker compose -f deploy/compose.prod.yml --profile single --profile observability up -d
```

Port yang terbuka: Prometheus `9090`, Grafana `3000`. Kredensial Grafana diambil
dari `GRAFANA_USER` dan `GRAFANA_PASSWORD` (bawaan `admin`/`admin`); ganti
sebelum dipakai di produksi.

Berkas terkait:

- `deploy/prometheus/prometheus.yml`: target scrape `app:9989` dan `app-lb:9989`.
- `deploy/prometheus/alerts.yml`: 7 aturan alert.
- `deploy/grafana/provisioning/`: datasource dan provider dashboard otomatis.
- `deploy/grafana/dashboards/nalar.json`: dashboard "Nalar CBT - Ringkasan".

### 13.2 Aturan alert

| Alert | Ambang | Tingkat |
| --- | --- | --- |
| `NalarErrorRateTinggi` | rasio 5xx > 1 persen selama 5 menit | critical |
| `NalarLatensiP95Tinggi` | p95 seluruh route > 500 ms selama 5 menit | warning |
| `NalarLatensiAutosaveTinggi` | p95 `/api/peserta/jawab` > 150 ms selama 3 menit | critical |
| `NalarRequestMenggantung` | request berjalan > 200 selama 5 menit | warning |
| `NalarAppDown` | target gagal di-scrape > 1 menit | critical |
| `NalarMemoriTinggi` | RSS > 1,5 GB selama 10 menit | warning |
| `NalarGoroutineBocor` | goroutine > 5000 selama 10 menit | warning |

Validasi berkas aturan sebelum deploy:

```bash
docker run --rm -v "$PWD/deploy/prometheus:/cfg" --entrypoint promtool \
  prom/prometheus:v2.54.1 check rules /cfg/alerts.yml
```

### 13.3 Panel dashboard

Dashboard "Nalar CBT - Ringkasan" berisi: request per detik, rasio error 5xx,
latensi p95, request berjalan, deret waktu per status, p50/p95/p99, latensi
autosave `/api/peserta/jawab` dan `/api/peserta/mulai`, 10 route terlambat,
goroutine, memori residen, serta status target `up`. Variabel `instance` dapat
dipilih untuk memfilter satu replika aplikasi.

## 14. Deployment Kubernetes (Helm)

Chart ada di `deploy/helm/nalar`. Chart hanya mengelola komponen aplikasi
(Deployment app, Deployment worker, Service, Ingress, HPA, ConfigMap, Secret).
Postgres, Redis, dan object storage disediakan terpisah dan diisi lewat nilai
`externalDatabase`, `externalRedis`, dan `externalS3`.

### 14.1 Nilai wajib

| Nilai | Arti |
| --- | --- |
| `image.repository`, `image.tag` | image aplikasi |
| `externalDatabase.url` | DSN Postgres, mis. `postgres://user:pass@host:5432/nalar?sslmode=require` |
| `externalDatabase.replicaUrl` | DSN replika baca, opsional |
| `externalRedis.addr` | alamat Redis `host:port` |
| `externalRedis.password` | password Redis, opsional |
| `externalS3.endpoint` | endpoint S3/MinIO |
| `externalS3.accessKey`, `externalS3.secretKey` | kredensial S3 |
| `externalS3.bucket` | nama bucket, bawaan `nalar` |

Bila tidak ingin nilai rahasia masuk ke `values.yaml`, isi `existingSecret`
pada masing-masing blok. Secret tersebut harus punya kunci:

- database: `database-url`, opsional `database-replica-url`
- redis: `redis-addr`, opsional `redis-password`, `redis-db`
- s3: `s3-endpoint`, `s3-access-key`, `s3-secret-key`, opsional `s3-bucket`,
  `s3-region`, `s3-use-ssl`
- aplikasi: `exam-exo-secret` lewat `appSecret.existingSecret`

### 14.2 Perintah

```bash
helm lint deploy/helm/nalar
helm template nalar deploy/helm/nalar -f deploy/helm/nalar/values-contoh.yaml
helm upgrade --install nalar deploy/helm/nalar \
  --namespace nalar --create-namespace \
  -f nilai-produksi.yaml
```

`values-contoh.yaml` hanya untuk uji render, bukan untuk produksi.

### 14.3 Catatan operasional

- Migrasi database dijalankan sekali sebelum rilis, bukan oleh chart. Jalankan
  `goose -dir internal/db/migrations postgres "<DSN>" up` dari job terpisah.
- Probe memakai `/readyz` (kesiapan, termasuk cek dependensi) dan `/healthz`
  (liveness).
- `autoscaling.enabled: true` menaikkan replika app berdasarkan CPU; worker
  tidak di-autoscale karena memproses antrean.
- Container berjalan sebagai non-root dengan root filesystem read-only; satu
  `emptyDir` dipasang di `/tmp`.

## 15. Pasang di satu VPS dengan perintah nalar

Berkasnya ada di folder `installer/`:

| Berkas | Isi |
|---|---|
| `pasang.sh` | pemasang yang ditempel di terminal; perintahnya ada di [README](../README.md#pasang) |
| `nalar` | menu pengelola, dipasang ke `/usr/local/bin/nalar` |
| `compose.yml` | app, worker, Postgres, Redis, dan Caddy sebagai pintu masuk |

`nalar` dan `compose.yml` ikut di dalam image (`/app/installer`), jadi `nalar update` selalu memasang pasangan yang cocok. Setelan dan cadangan server ada di `/opt/nalar`.

Di server dengan memori di bawah 2 GB yang belum punya swap aktif, `pasang.sh` membuat `/swapfile` berukuran 2 GB dan mendaftarkannya di `/etc/fstab`. Swap yang sudah ada tidak diubah. Bila sisa disk di bawah 5 GB atau VPS tidak mengizinkan swap, misalnya kontainer LXC dan OpenVZ, `pasang.sh` menampilkan peringatan dan melanjutkan pemasangan tanpa swap.

`nalar update` tidak membuat swap. Untuk server yang dipasang sebelum fitur ini ada, jalankan `pasang.sh` sekali lagi; data dan setelannya tidak berubah. Periksa hasilnya dengan `swapon --show`.

### 15.1 Menu

| Nomor | Perintah | Keterangan |
|---|---|---|
| 1 | `nalar restart` | restart app, worker, dan Caddy |
| 2 | `nalar hidupkan` | |
| 3 | `nalar matikan` | tetap mati setelah server dinyalakan ulang |
| 4 | `nalar status` | alamat, versi, beban server dan tiap bagian |
| 5 | `nalar update` | cadangkan, pasang versi baru, kembali ke versi lama bila tidak menyala |
| 6 | `nalar cadangkan` | satu berkas `.tar` berisi database, media, dan kunci server |
| 7 | `nalar pulihkan` | pilih dari daftar, atau `nalar pulihkan <berkas>` |
| 8 | `nalar password` | password baru untuk akun `admin` |
| 9 | `nalar domain` | pasang, ganti, atau hapus domain |
| 10 | `nalar log` | `nalar log -f` untuk mengikuti |

Perintah yang memutus situs bertanya dulu bila ada siswa yang sedang mengerjakan.

### 15.2 Tanpa domain dan dengan domain

Setelah dipasang, situs dibuka lewat `http://IP` dan `COOKIE_SECURE=false`, karena browser tidak mengirim cookie `Secure` lewat http. Password terkirim tanpa enkripsi, jadi pakai domain sebelum dipakai untuk ujian sungguhan.

`nalar domain` memeriksa DNS, membuat sertifikat Let's Encrypt lewat Caddy, lalu mengalihkan alamat IP ke domain dan memakai `COOKIE_SECURE=true`. Selama sertifikat belum jadi, alamat lama tetap melayani. Port 80 dan 443 harus terbuka.

### 15.3 Rilis

Setiap push ke `main` yang lulus CI membangun image `ghcr.io/sahilul/nalar-cbt:latest` (amd64 dan arm64) lewat `.github/workflows/rilis.yml`. Server memasangnya saat `nalar update` dijalankan. `pasang.sh` diambil langsung dari `main`, jadi perubahannya berlaku begitu di-push. Paket image itu harus publik supaya VPS bisa mengunduhnya tanpa login.

## 16. Deploy ke Dokploy

Tidak ada yang perlu diisi di tab Environment.

1. Buat aplikasi **Compose** dari repo ini. Compose path: `./docker-compose.yml` (bawaan Dokploy).
2. Di tab **Domains**, tambahkan domain untuk service `app`, port `9989`, HTTPS aktif.
3. Klik **Deploy**. Password database dibuat acak dan disimpan di volume `secrets`, migrasi database berjalan otomatis, dan berkas media disimpan di volume `media` (tanpa MinIO).
4. Buka domainnya. Halaman **Setup awal** meminta data sekolah dan akun admin, lalu tertutup setelah akun pertama dibuat.

Bila password admin terlupa, isi `ADMIN_RESET_PASSWORD` di tab Environment, deploy, lalu login di `/dapur` dengan username `admin` dan password itu. Setelah masuk, kosongkan lagi isian tersebut. Sesi login admin yang lama ikut berakhir. Cara ini juga dipakai bila semua akun admin terhapus, karena halaman setup tidak terbuka lagi.

| Setelan | Keterangan |
|---|---|
| `TRUSTED_PROXIES` | Daftar IP/CIDR proxy, dipisah koma. IP di log, audit, dan batas salah password diambil dari `X-Forwarded-For` hanya bila koneksi datang dari daftar ini. `docker-compose.yml` mengisinya dengan jaringan privat Docker (`10.0.0.0/8,172.16.0.0/12`). Untuk server LAN tanpa proxy, biarkan kosong |
| `METRICS_TOKEN` | Token Bearer untuk `/metrics`. Bila kosong, token acak dibuat di volume `secrets` (`/run/nalar/metrics_token` di container app) |
| `STORAGE_DRIVER` | `s3` (bawaan) atau `local` dengan `STORAGE_DIR` |

Untuk banyak replika, MinIO, PgBouncer, dan pemantauan, pakai `deploy/compose.prod.yml` (bagian 2 sampai 13).
