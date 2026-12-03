# Uji beban dan E2E

Skrip uji di folder ini:

- `k6/exam.js`: uji beban alur ujian (F6.12).
- `e2e/exam.spec.js`: uji end-to-end Playwright (F6.13).
- `chaos/run.sh`: uji chaos, k6 sambil mematikan app, Redis, atau Postgres (F6S.7).

## Uji beban k6

Prasyarat: `k6` terpasang di host (`brew install k6`).

Siapkan peserta uji. Skrip memakai satu peserta per VU, jadi butuh peserta
sebanyak VU. Buat lewat menu Peserta atau SQL:

```sql
insert into students (exam_no, name, password_hash, is_active)
select 'B' || lpad(g::text, 4, '0'), 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(1, 200) g
on conflict (exam_no) do nothing;
```

Jalankan:

```bash
k6 run \
  -e BASE_URL=http://localhost:9989 \
  -e PREFIX=B -e PAD=4 \
  -e PASSWORD=<password peserta> \
  -e SCHEDULE_ID=<uuid jadwal> \
  -e TOKEN=<token jadwal> \
  -e VUS=100 -e RAMP=20s -e DURATION=40s \
  -e AUTOSAVE_SEC=2 -e MIN_SUBMIT_SEC=62 \
  scripts/k6/exam.js
```

Variabel:

| Variabel | Arti |
| --- | --- |
| `BASE_URL` | alamat aplikasi, default `http://localhost:9989` |
| `EXAM_NO` | nomor ujian tunggal bila `PREFIX` kosong |
| `PREFIX`, `PAD` | nomor ujian per VU: `PREFIX` + nomor VU dengan lebar `PAD` |
| `PASSWORD` | password peserta |
| `SCHEDULE_ID`, `TOKEN` | jadwal dan tokennya |
| `VUS`, `RAMP`, `DURATION` | beban dan durasi |
| `AUTOSAVE_SEC` | jeda antar autosave |
| `MIN_SUBMIT_SEC` | tunggu sebelum submit agar `min_submit_min` terpenuhi |

Ambang lulus: `http_req_failed < 0,1 persen`, `autosave_latency p(95) < 100 ms`,
`autosave_errors < 0,1 persen`.

Hasil terukur pada mesin pengembangan (profil single, 20 dan 100 VU):

| VU | Check | Gagal | Autosave p95 | Jawaban hilang |
| --- | --- | --- | --- | --- |
| 20 | 154 | 0 | 5,53 ms | 0 |
| 100 | 919 | 0 | 4,38 ms | 0 |

Catatan: satu peserta hanya boleh punya satu attempt aktif. Sebelum
mengulang uji, kosongkan attempt lama:

```sql
delete from attempt_answers;
delete from attempt_events;
delete from essay_reviews;
delete from exam_attempts;
```

### Uji terdistribusi 50k sampai 100k VU (F6S.6)

Satu proses k6 praktis dibatasi jumlah koneksi dan CPU host. Untuk beban
50.000 sampai 100.000 VU, jalankan beberapa instance k6 sekaligus dan bagi
rentang nomor peserta di antara instance tersebut.

Aturan pembagian: setiap instance mendapat `VUS` dan `PREFIX` berbeda, dan
`PAD` harus cukup lebar untuk menampung nomor VU tertinggi. Contoh untuk
100.000 VU dengan 5 instance masing-masing 20.000 VU:

| Instance | `PREFIX` | `VUS` | Nomor peserta |
| --- | --- | --- | --- |
| 1 | `B1` | 20000 | `B10001` - `B12000` |
| 2 | `B2` | 20000 | `B20001` - `B22000` |
| 3 | `B3` | 20000 | `B30001` - `B32000` |
| 4 | `B4` | 20000 | `B40001` - `B42000` |
| 5 | `B5` | 20000 | `B50001` - `B52000` |

Siapkan peserta sebanyak total VU:

```sql
insert into students (exam_no, name, password_hash, is_active)
select 'B' || g, 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(10001, 12000) g
union all
select 'B' || g, 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(20001, 22000) g
union all
select 'B' || g, 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(30001, 32000) g
union all
select 'B' || g, 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(40001, 42000) g
union all
select 'B' || g, 'Beban ' || g,
       (select password_hash from students where exam_no = '9002'), true
from generate_series(50001, 52000) g
on conflict (exam_no) do nothing;
```

Jalankan tiap instance di mesin terpisah (atau container terpisah) dengan
`PREFIX` dan `VUS` sesuai tabel. Semua instance menulis ke backend metrik yang
sama agar hasilnya tergabung:

```bash
k6 run \
  -e BASE_URL=http://<lb-host> \
  -e PREFIX=B1 -e PAD=4 -e VUS=20000 -e RAMP=5m -e DURATION=20m \
  -e PASSWORD=<password peserta> \
  -e SCHEDULE_ID=<uuid jadwal> -e TOKEN=<token jadwal> \
  -e AUTOSAVE_SEC=10 -e MIN_SUBMIT_SEC=62 \
  --out experimental-prometheus-rw \
  --tag instance=k6-1 \
  scripts/k6/exam.js
```

`--out experimental-prometheus-rw` memerlukan `K6_PROMETHEUS_RW_SERVER_URL`
yang menunjuk ke Prometheus dengan `--web.enable-remote-write-receiver`.
Alternatif tanpa remote write: jalankan tiap instance dengan
`--summary-export=hasil-1.json`, lalu jumlahkan manual.

Prasyarat kapasitas sebelum uji 100k:

- Profil `large` aktif: 4 replika app di belakang Traefik, PgBouncer, replika
  Postgres, Redis primary + replika + sentinel.
- `DATABASE_MAX_CONNS` per replika app disesuaikan agar total koneksi tidak
  melebihi `DEFAULT_POOL_SIZE` PgBouncer (200) dikali jumlah replika.
- Token jadwal belum kedaluwarsa; perpanjang dengan
  `update exam_schedules set token_expires_at = now() + interval '6 hours'`.
- Pantau dashboard Grafana selama uji: p95 `/api/peserta/jawab` harus di bawah
  150 ms dan rasio error 5xx di bawah 0,1 persen.

Ambang lulus uji terdistribusi sama dengan uji tunggal. Bila `answers_lost`
lebih dari 0, hentikan uji dan periksa log worker serta koneksi Redis.

## Uji E2E Playwright

Prasyarat: Node.js dan Playwright.

```bash
npm i -D @playwright/test
npx playwright install chromium
```

Jalankan:

```bash
BASE_URL=http://localhost:9989 \
ADMIN_PASS=<password admin> \
EXAM_NO=9002 EXAM_PASS=<password peserta> \
SCHEDULE_ID=<uuid jadwal> SCHEDULE_TOKEN=<token> \
npx playwright test scripts/e2e
```

Uji admin memakai halaman UI. Uji peserta memakai API `/api/peserta` karena
halaman ujian peserta dibangun terpisah.

## Uji chaos (F6S.7)

`chaos/run.sh` menjalankan k6 sambil mematikan komponen secara sengaja, lalu
membandingkan jumlah baris `attempt_answers` sebelum dan sesudah gangguan.
Lulus bila jumlah jawaban tidak berkurang dan k6 melaporkan `answers_lost = 0`.

Prasyarat: stack produksi berjalan dengan minimal dua replika app.

```bash
docker compose -f deploy/compose.prod.yml --profile medium up -d --scale app-lb=2
```

Jalankan:

```bash
PASSWORD=<password peserta> \
SCHEDULE_ID=<uuid jadwal> TOKEN=<token jadwal> \
BASE_URL=http://localhost VUS=50 \
scripts/chaos/run.sh app 120
```

Skenario yang tersedia:

| Skenario | Gangguan | Yang dibuktikan |
| --- | --- | --- |
| `app` | satu container `app-lb` dimatikan 20 detik | request dialihkan ke replika lain, autosave tetap tersimpan |
| `redis` | container `redis` atau `redis-primary` di-restart | sesi dan antrean tidak hilang permanen |
| `postgres` | container `postgres` di-restart | koneksi pulih, tidak ada jawaban hilang |
| `all` | ketiganya berurutan | ketiga hasil di atas |

Keluaran: log `/tmp/chaos-k6-<skenario>.log` dan ringkasan
`/tmp/chaos-k6-<skenario>.json`. Skrip keluar dengan kode bukan nol bila jumlah
jawaban berkurang.

Catatan: skrip ini mengganggu layanan. Jangan jalankan pada stack yang sedang
dipakai peserta sungguhan.
