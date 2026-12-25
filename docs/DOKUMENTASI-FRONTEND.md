# Dokumentasi menu, izin, dan API

Dokumen ini berisi semua menu, peran, izin, fungsi, dan API Nalar CBT, dibaca
langsung dari kode per 23 Desember 2026. Tampilan siswa dan admin sudah dibangun ulang
di stack yang sama; dokumen ini tetap menjadi acuan bila tampilannya diubah lagi.
Aturan tampilan admin ada di halaman Acuan UI (`/dapur/acuan-ui`).

Nalar CBT adalah aplikasi ujian sekolah berbasis web. Ada dua aplikasi dalam satu server:

| Aplikasi | Alamat | Pemakai | Perangkat utama |
|---|---|---|---|
| Aplikasi ujian | `/` | Siswa | HP |
| Area admin | `/dapur` | Admin, operator, guru | Laptop, sebagian lewat HP |

## Daftar isi

1. [Baca ini dulu: apa yang siap dan apa yang belum](#1-baca-ini-dulu-apa-yang-siap-dan-apa-yang-belum)
2. [Peran dan izin](#2-peran-dan-izin)
3. [Peta menu admin](#3-peta-menu-admin)
4. [Alur kerja dari nol sampai nilai](#4-alur-kerja-dari-nol-sampai-nilai)
5. [Fungsi per halaman: Umum](#5-fungsi-per-halaman-umum)
6. [Fungsi per halaman: Master](#6-fungsi-per-halaman-master)
7. [Fungsi per halaman: Pelaksanaan](#7-fungsi-per-halaman-pelaksanaan)
8. [Fungsi per halaman: Evaluasi](#8-fungsi-per-halaman-evaluasi)
9. [Fungsi per halaman: Pengaturan](#9-fungsi-per-halaman-pengaturan)
10. [Aplikasi ujian siswa: layar dan perilaku](#10-aplikasi-ujian-siswa-layar-dan-perilaku)
11. [API siswa](#11-api-siswa)
12. [Tipe soal, isi soal, dan format jawaban](#12-tipe-soal-isi-soal-dan-format-jawaban)
13. [Aturan teknis area admin](#13-aturan-teknis-area-admin)
14. [Endpoint baru bila admin dibuat sebagai SPA](#14-endpoint-baru-bila-admin-dibuat-sebagai-spa)
15. [Yang bebas diubah dan yang tidak boleh hilang](#15-yang-bebas-diubah-dan-yang-tidak-boleh-hilang)
16. [Daftar layar untuk didesain](#16-daftar-layar-untuk-didesain)
17. [Letak kode](#17-letak-kode)

---

## 1. Baca ini dulu: apa yang siap dan apa yang belum

### Teknologi sekarang

| Bagian | Dipakai |
|---|---|
| Backend | Go 1.26, Fiber v2, PostgreSQL 16, Redis 7 |
| Halaman admin | HTML dari server (templ), Tailwind v4, JavaScript tanpa framework |
| Aplikasi ujian | Satu halaman, seluruh layar digambar `exam.js` dari API JSON, gaya di `exam.css` (tanpa Tailwind) |
| Rumus | KaTeX, disimpan di server sendiri. Di aplikasi ujian baru dimuat setelah siswa masuk |
| Berkas halaman ujian | Digabung server menjadi `ujian.css`, `ujian.js`, dan `matematika.js`, dikirim dengan gzip (`internal/web/static_file.go`) |

### Kesiapan API

| Bagian | API JSON | Artinya untuk frontend baru |
|---|---|---|
| Aplikasi ujian siswa | Lengkap | Bisa dibangun ulang dengan React, Vue, Svelte, atau lainnya tanpa mengubah backend |
| Admin: Monitor, Koreksi, Hasil ujian, Analisis soal, Ledger, Pengaturan | Sebagian besar ada | Isi halaman sudah JSON. Pilihan jadwal, event, jurusan, dan grup masih ditulis di HTML |
| Admin: Peserta, Group, Sesi, Jurusan, Agama, Matpel, Pengguna, Bank soal, Soal, Referensi, Event, Jadwal, Kartu ujian, Administrasi, Hak akses, Audit log, Token, Profil, Dashboard | Belum ada | Data dikirim sebagai HTML, simpan lewat form POST yang berakhir redirect |

### Pilihan cara mengerjakan admin

| | A. Ganti tampilan di stack yang sama | B. Admin baru sebagai SPA |
|---|---|---|
| Yang dikerjakan | Ubah berkas `.templ`, CSS Tailwind, dan JS | Frontend baru di framework pilihan |
| Perubahan backend | Hampir tidak ada | Perlu endpoint JSON baru, lihat [bagian 14](#14-endpoint-baru-bila-admin-dibuat-sebagai-spa) |
| Cocok bila | Ingin tampilan baru tanpa menyentuh logika | Pembuat frontend tidak memakai Go dan ada yang mengerjakan API |

Urutan yang disarankan: aplikasi ujian siswa dulu karena API-nya sudah lengkap,
lalu admin dengan cara A atau B.

### Batas yang berlaku untuk keduanya

- **Satu alamat.** Login memakai cookie `SameSite=Lax` dan server tidak mengaktifkan
  CORS. Frontend dan API harus berada di domain yang sama. Saat pengembangan,
  pakai proxy dari dev server ke backend.
- **Alamat tak dikenal diarahkan ke `/`.** Server mengalihkan alamat di luar `/api/`,
  `/dapur`, dan `/static/` ke halaman utama. Router SPA dengan alamat bersih perlu
  perubahan di server; router berbasis `#` tidak.
- **Jangan bergantung pada CDN.** Sekolah bisa menjalankan server di jaringan lokal
  tanpa internet. Font, ikon, dan pustaka sebaiknya ikut di server.
- **Tidak bisa dipasang di iframe.** Server mengirim `X-Frame-Options: DENY`.

---

## 2. Peran dan izin

### Peran admin

| Kode | Nama di layar | Tugas |
|---|---|---|
| `admin` | Head Master | Semua menu. Selalu memegang semua izin dan izinnya tidak bisa dikurangi |
| `operator` | Operator | Proktor: event, jadwal, token, monitor, kartu ujian, administrasi, hasil |
| `guru` | Pengampu | Bank soal miliknya, jadwal, koreksi, hasil, analisis, ledger |

Siswa (peserta) bukan peran admin. Siswa login di aplikasi ujian memakai nomor
ujian dan password, dan tidak bisa membuka area admin.

### Aturan izin

- Izin diperiksa di server pada setiap permintaan. Frontend hanya menyembunyikan
  menu dan tombol yang tidak diizinkan.
- Admin bisa mengubah izin operator dan guru lewat menu **Hak akses**. Jangan
  menulis "kalau guru maka..." untuk menampilkan menu; pakai daftar izinnya.
- Akun yang dinonaktifkan, dihapus, atau diganti perannya langsung keluar pada
  permintaan berikutnya.

### Batas data khusus guru

Batas ini bergantung pada peran, bukan izin:

- **Bank soal**: guru hanya melihat dan mengubah bank miliknya. Saringan "pembuat" tidak tampil.
- **Koreksi dan Hasil ujian**: guru hanya bisa membuka jadwal yang memakai bank soal
  miliknya atau mapel yang ia koreksi.
- **Analisis soal**: guru hanya melihat bank miliknya.

### Matriks izin bawaan

Tanda ✓ berarti peran itu memegang izin saat aplikasi pertama dipasang.

| Modul | Izin | Untuk | Head Master | Operator | Pengampu |
|---|---|---|:-:|:-:|:-:|
| Peserta | `peserta.view` | Lihat daftar peserta | ✓ | ✓ | ✓ |
|  | `peserta.create` | Tambah peserta | ✓ |  |  |
|  | `peserta.update` | Ubah, aktifkan, nonaktifkan, unggah foto | ✓ |  |  |
|  | `peserta.delete` | Hapus peserta | ✓ |  |  |
| Group | `group.view` | Lihat group | ✓ | ✓ |  |
|  | `group.create` | Tambah group | ✓ |  |  |
|  | `group.update` | Ubah group, atur anggota | ✓ |  |  |
|  | `group.delete` | Hapus group | ✓ |  |  |
| Sesi | `sesi.view` | Lihat sesi | ✓ | ✓ |  |
|  | `sesi.create` | Tambah sesi | ✓ | ✓ |  |
|  | `sesi.update` | Ubah sesi | ✓ | ✓ |  |
|  | `sesi.delete` | Hapus sesi | ✓ | ✓ |  |
| Jurusan | `jurusan.view` | Lihat jurusan | ✓ | ✓ | ✓ |
|  | `jurusan.create` | Tambah jurusan | ✓ |  |  |
|  | `jurusan.update` | Ubah jurusan | ✓ |  |  |
|  | `jurusan.delete` | Hapus jurusan | ✓ |  |  |
| Agama | `agama.view` | Lihat agama | ✓ | ✓ | ✓ |
|  | `agama.create` | Tambah agama | ✓ |  |  |
| Matpel | `matpel.view` | Lihat mata pelajaran | ✓ | ✓ | ✓ |
|  | `matpel.create` | Tambah mata pelajaran | ✓ |  |  |
|  | `matpel.update` | Ubah mata pelajaran | ✓ |  |  |
|  | `matpel.delete` | Hapus mata pelajaran | ✓ |  |  |
| Pengguna | `user.view` | Lihat pengguna | ✓ | ✓ |  |
|  | `user.create` | Tambah pengguna | ✓ |  |  |
|  | `user.update` | Ubah pengguna | ✓ |  |  |
|  | `user.delete` | Hapus pengguna | ✓ |  |  |
| Bank soal | `bank.view` | Lihat bank soal | ✓ |  | ✓ |
|  | `bank.create` | Tambah bank soal | ✓ |  | ✓ |
|  | `bank.update` | Ubah bank soal | ✓ |  | ✓ |
|  | `bank.delete` | Hapus bank soal | ✓ |  | ✓ |
|  | `bank.backup` | Backup/restore bank soal | ✓ |  |  |
|  | `bank.duplicate` | Duplikat bank soal | ✓ |  | ✓ |
|  | `bank.import` | Import bank soal | ✓ |  | ✓ |
|  | `bank.key` | Kunci dan buka kunci bank soal | ✓ |  | ✓ |
| Soal dan referensi | `soal.view` | Lihat soal | ✓ |  | ✓ |
|  | `soal.create` | Tambah soal | ✓ |  | ✓ |
|  | `soal.update` | Ubah soal | ✓ |  | ✓ |
|  | `soal.delete` | Hapus soal | ✓ |  | ✓ |
| Media | `media.view` | Lihat media library | ✓ |  | ✓ |
|  | `media.upload` | Upload media | ✓ |  | ✓ |
| Event dan ruang | `event.view` | Lihat event | ✓ | ✓ |  |
|  | `event.create` | Tambah event | ✓ | ✓ |  |
|  | `event.update` | Ubah event, atur ruang dan pesertanya | ✓ | ✓ |  |
|  | `event.delete` | Hapus event | ✓ | ✓ |  |
| Jadwal | `jadwal.view` | Lihat jadwal ujian | ✓ | ✓ | ✓ |
|  | `jadwal.create` | Tambah jadwal ujian | ✓ | ✓ | ✓ |
|  | `jadwal.update` | Ubah jadwal, buka dan tutup sesi | ✓ | ✓ | ✓ |
|  | `jadwal.delete` | Hapus jadwal ujian | ✓ | ✓ | ✓ |
|  | `jadwal.pause` | Jeda dan lanjutkan jadwal | ✓ |  |  |
| Token | `token.view` | Lihat token ujian | ✓ | ✓ |  |
|  | `token.create` | Buat token ujian | ✓ | ✓ |  |
|  | `token.delete` | Hapus token ujian | ✓ | ✓ |  |
| Monitor | `monitor.view` | Lihat monitor ujian | ✓ | ✓ |  |
|  | `monitor.finish` | Selesaikan paksa ujian peserta | ✓ | ✓ |  |
|  | `monitor.reset` | Buka blokir, tambah waktu, reset ujian, reset login, hentikan ulang | ✓ | ✓ |  |
| Kartu ujian | `kartu.view` | Lihat kartu peserta | ✓ | ✓ |  |
|  | `kartu.print` | Cetak kartu peserta | ✓ | ✓ |  |
| Administrasi | `administrasi.view` | Lihat dan cetak berita acara serta daftar hadir | ✓ | ✓ |  |
| Koreksi | `koreksi.view` | Lihat daftar jawaban yang bisa dikoreksi | ✓ |  | ✓ |
|  | `koreksi.save` | Simpan koreksi, antre Koreksi AI, nilai ulang jadwal | ✓ |  | ✓ |
| Hasil ujian | `hasil.view` | Lihat hasil ujian | ✓ | ✓ | ✓ |
|  | `hasil.detail` | Lihat detail hasil ujian | ✓ | ✓ | ✓ |
| Analisis soal | `summary.view` | Lihat analisis soal | ✓ | ✓ | ✓ |
|  | `summary.generate` | Hitung analisis soal | ✓ |  |  |
| Ledger nilai | `ledger.view` | Lihat ledger | ✓ |  | ✓ |
| Setting | `setting.view` | Lihat setting | ✓ |  |  |
|  | `setting.update` | Ubah setting | ✓ |  |  |
|  | `setting.ai` | Atur penyedia Koreksi AI | ✓ |  |  |
|  | `setting.backup` | Backup/restore sistem | ✓ |  |  |
|  | `setting.device` | Verifikasi device | ✓ |  |  |
|  | `setting.menu` | Hak akses | ✓ |  |  |
|  | `setting.shortcut` | Kelola shortcut | ✓ |  |  |
| Audit log | `audit.view` | Lihat audit log | ✓ |  |  |

### Izin yang tercatat tetapi belum dipakai

Izin berikut ada di database, tetapi tidak ada rute atau tombol yang memeriksanya.
Mengubahnya di Hak akses tidak berpengaruh.

`bank.support`, `group.member`, `kompetensi.create`, `kompetensi.delete`, `kompetensi.header`, `kompetensi.update`, `kompetensi.view`, `media.delete`, `media.update`, `peserta.export`, `peserta.photo`, `peserta.toggle`, `peserta.upload`, `ruang.create`, `ruang.delete`, `ruang.update`, `ruang.view`, `summary.detail`, `user.upload`.

Akibatnya:

- Mengatur anggota group memerlukan `group.update`. Dengan izin bawaan, operator hanya bisa melihat anggota.
- Mengaktifkan, menonaktifkan, dan mengunggah foto peserta memerlukan `peserta.update`.
- Mengatur ruang memerlukan `event.update`.
- Export peserta cukup `peserta.view`; import memerlukan izin `create` di menu masing-masing.

---

## 3. Peta menu admin

Empat kelompok menu. Tiap kelompok punya warna dan ikon sendiri. Menu tanpa izin
tidak ditampilkan, dan kelompok yang seluruh menunya tersembunyi ikut hilang.

```text
Beranda                         /dapur/

Master (biru)
├── Peserta                     /dapur/peserta          peserta.view
├── Group                       /dapur/group            group.view
├── Sesi                        /dapur/sesi             sesi.view
├── Jurusan                     /dapur/jurusan          jurusan.view
├── Agama                       /dapur/agama            agama.view
├── Matpel                      /dapur/matpel           matpel.view
└── Pengguna                    /dapur/pengguna         user.view

Pelaksanaan (hijau)
├── Banksoal                    /dapur/banksoal         bank.view
│   ├── Soal                    /dapur/banksoal/:id/soal        soal.view
│   ├── Validasi soal (import)  /dapur/banksoal/:id/import/...  bank.import
│   └── Referensi               /dapur/banksoal/:id/referensi   soal.view
├── Event                       /dapur/event            event.view
│   └── Detail event (ruang)    /dapur/event/:id        event.view
├── Jadwal                      /dapur/jadwal           jadwal.view
├── Token                       /dapur/token            token.view
├── Monitor peserta             /dapur/monitor          monitor.view
├── Kartu ujian                 /dapur/kartu            kartu.view
└── Administrasi                /dapur/administrasi     administrasi.view

Evaluasi (nila)
├── Koreksi  (angka sisa)       /dapur/koreksi          koreksi.view
├── Hasil ujian                 /dapur/hasil            hasil.view
├── Analisis soal               /dapur/summary          summary.view
└── Ledger nilai                /dapur/ledger           ledger.view

Pengaturan (kuning)
├── Sekolah                     /dapur/setting                   setting.view
├── Tampilan ujian              /dapur/setting/tampilan          setting.view
├── Aturan ujian                /dapur/setting/aturan            setting.view
├── Perangkat siswa             /dapur/setting/perangkat         setting.device
├── Koreksi AI                  /dapur/setting/koreksi-ai        setting.ai
├── Shortcut beranda            /dapur/setting/shortcut-beranda  setting.shortcut
├── Hak akses                   /dapur/hak-akses                 setting.menu
├── Backup dan data             /dapur/setting/backup            setting.backup
└── Audit log                   /dapur/audit                     audit.view

Pojok kanan atas
├── Profil saya (modal)         /dapur/profil
└── Keluar                      POST /logout
```

Menu Koreksi dan kelompok Evaluasi menampilkan angka jawaban yang belum dikoreksi.
Untuk guru, angka itu hanya menghitung jadwal yang boleh ia koreksi.

### Menu yang terlihat per peran (izin bawaan)

| Kelompok | Head Master | Operator | Pengampu |
|---|---|---|---|
| Master | Semua | Semua, sebagian besar hanya lihat | Peserta, Jurusan, Agama, Matpel (hanya lihat) |
| Pelaksanaan | Semua | Event, Jadwal, Token, Monitor, Kartu ujian, Administrasi | Banksoal, Jadwal |
| Evaluasi | Semua | Hasil ujian, Analisis soal | Koreksi, Hasil ujian, Analisis soal, Ledger nilai |
| Pengaturan | Semua | Tidak ada | Tidak ada |

---

## 4. Alur kerja dari nol sampai nilai

1. **Setup awal** (`/setup`, sekali saja): nama sekolah dan akun admin pertama.
2. **Data master**: jurusan, agama, matpel, sesi.
3. **Peserta**: import Excel atau tambah satu per satu. Tiap peserta punya satu sesi.
4. **Group**: kumpulan peserta, biasanya kelas. Jadwal ditujukan ke group.
5. **Bank soal**: buat bank, tentukan komposisi (berapa soal per tipe), isi soal lewat editor atau Word.
6. **Event**: kegiatan ujian, misalnya "PAS Ganjil", beserta ruang dan peserta tiap ruang.
7. **Jadwal**: satu mapel dalam satu event. Berisi bank soal, tanggal, durasi, group, dan aturan ujian.
8. **Kartu ujian dan administrasi** dicetak.
9. **Hari ujian**: buka sesi pada jadwal, umumkan token, pantau di Monitor.
10. **Setelah ujian**: koreksi uraian, lihat hasil, analisis soal, ledger nilai.

### Istilah

| Istilah | Arti |
|---|---|
| Peserta | Siswa |
| Group | Kelas atau kumpulan peserta. Bisa bertingkat (punya induk) |
| Sesi | Gelombang ujian, misalnya Sesi 1 pagi dan Sesi 2 siang. Melekat pada peserta |
| Buka sesi | Membolehkan peserta sesi tertentu memulai jadwal. Satu jadwal membuka satu sesi pada satu waktu; "Tertutup" berarti belum bisa dimulai |
| Token | Kode yang diketik siswa sebelum mulai. Satu token berlaku untuk semua jadwal yang mewajibkannya |
| Attempt | Satu pengerjaan satu peserta pada satu jadwal |
| Bagian (part) | Jadwal lama bisa memakai lebih dari satu bank soal; tiap bank menjadi satu bagian yang dikerjakan berurutan |
| KKM | Nilai minimal. Dipakai fitur ulang otomatis |
| Keluar layar (blur) | Siswa meninggalkan aplikasi ujian |

### Status pengerjaan

| Kode | Label di layar | Arti |
|---|---|---|
| `not_started` | Belum mulai | Belum pernah mulai atau sudah di-reset |
| `in_progress` | Mengerjakan | Waktu berjalan |
| `paused` | Jeda | Dijeda admin, waktu berhenti |
| `transition` | Pindah bagian | Jeda antar bagian |
| `blocked` | Terblokir | Terlalu sering keluar layar |
| `submitted` | Selesai | Dikumpulkan; nilai bisa masih menunggu koreksi |
| `graded` | Dinilai | Nilai akhir sudah ada |

---

## 5. Fungsi per halaman: Umum

Semua alamat pada tabel rute bagian 5 sampai 9 berada di bawah `/dapur`, kecuali
ditulis lain. Kolom Izin "-" berarti cukup login.

### 5.1 Setup awal

Tampil hanya bila belum ada pengguna. Isian: `school_name` (wajib), `school_city`,
`school_address`, `admin_name` (wajib), `username` (wajib), `password`,
`password_confirm`. Setelah selesai, tampil halaman berisi alamat login siswa dan admin.

Alamatnya di luar `/dapur`: `/setup` (GET dan POST) dan `/setup/selesai` (GET).

### 5.2 Login admin

- Alamat `/dapur` sendiri: belum login melihat form, sudah login melihat dashboard.
- Isian: `username`, `password`, dan token CSRF khusus login.
- Salah password berulang menunda percobaan berikutnya selama beberapa menit; pesannya perlu tampil jelas.
- Sesi login bertahan 12 jam dan diperpanjang selama dipakai.

### 5.3 Beranda

- Tanggal hari ini dan **jam server** yang berjalan (jam server tampil di semua halaman).
- **Sedang berlangsung**: jadwal yang sesinya dibuka, dengan bulatan per peserta (mengerjakan, belum mulai, selesai, perlu perhatian).
- **Token aktif**, sisa koreksi, dan jadwal terdekat, sesuai izin.
- **Shortcut** sesuai peran, diatur di Pengaturan, Shortcut beranda.
- **Mulai dari nol**: langkah panduan dengan tanda selesai. Hilang setelah semuanya selesai.

### 5.4 Profil

Modal dari nama pengguna di kanan atas. Username dan role hanya dibaca. Yang bisa
diubah: `name`, `email`, `new_password` (minimal 8 karakter, kosong berarti tidak diganti).

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/profil` | - | Form profil |
| POST | `/profil` | - | Simpan |

### 5.5 Perilaku yang sama di semua tabel

- Cari (`q`), saringan, halaman (`page`), dan baris per halaman (`per`) disimpan di alamat, jadi hasil saringan bisa dibagikan dan tombol Kembali berfungsi.
- Centang baris lalu pakai aksi massal. Jumlah terpilih selalu terlihat.
- Aksi berbahaya selalu meminta konfirmasi dengan kalimat yang menyebut akibatnya.
- Tabel kosong menjelaskan langkah berikutnya, bukan hanya "Tidak ada data".
- Daftar yang gagal dimuat menampilkan sebabnya dan tombol Coba lagi.
- Isian modal yang ditolak ditandai di bawah kolomnya.
- Tambah dan ubah data pendek dibuka sebagai modal di halaman yang sama.

---

## 6. Fungsi per halaman: Master

### 6.1 Peserta

Data siswa.

- **Kolom**: No Ujian, Nama, Jurusan, Agama, Sesi, Status (Aktif atau Nonaktif).
- **Cari**: nomor ujian atau nama.
- **Saringan**: jurusan, group, event, ruang (mengikuti event), sesi.
- **Aksi baris**: Ubah.
- **Aksi massal**: Aktifkan, Nonaktifkan, Hapus terpilih.
- **Tombol**: Tambah, Import Excel, Upload foto, Export Excel.
- **Isian form**: `exam_no` (wajib, unik, disimpan huruf besar), `name` (wajib), `major_id`, `religion_id`, `session_id` (wajib), `password`, `is_active`.
- Password baru yang dikosongkan memakai password bawaan. Password tercetak di kartu ujian, jadi form Ubah menampilkannya bila tersimpan.
- Peserta yang sudah punya hasil ujian tidak bisa dihapus.

**Import Excel** berjalan dalam tiga langkah:

1. Unggah `.xlsx`. Kolom: No Ujian*, Nama*, Kode Jurusan, Kode Agama, Kode Sesi*, Password (* wajib).
2. Hasil pemeriksaan: jumlah total, siap, kosong, ganda, sudah ada, beserta daftar masalah per baris.
3. Import berjalan di latar dengan bilah progres.

**Upload foto**: satu `.zip` maksimal 100 MB berisi JPG atau PNG, nama berkas sama dengan nomor ujian.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/peserta` | peserta.view | Daftar |
| GET, POST | `/peserta/baru` | peserta.create | Tambah |
| GET, POST | `/peserta/:id/edit` | peserta.update | Ubah |
| POST | `/peserta/hapus` | peserta.delete | `ids` |
| POST | `/peserta/aktif` | peserta.update | `ids` |
| POST | `/peserta/nonaktif` | peserta.update | `ids` |
| GET | `/peserta/template` | peserta.create | Unduh templat Excel |
| POST | `/peserta/import/cek` | peserta.create | `file` → JSON `token`, `report{total,valid,empty,dup,exists,issues[],warnings[]}` |
| POST | `/peserta/import/mulai` | peserta.create | `token` → JSON `job`, `total` |
| GET | `/peserta/import/progres` | peserta.create | JSON `status` (`jalan`, `selesai`, `gagal`), `total`, `done`, `created`, `failed`, `errors[]` |
| POST | `/peserta/import` | peserta.create | Import langsung tanpa pemeriksaan |
| GET | `/peserta/export` | peserta.view | Excel sesuai saringan |
| GET | `/peserta/foto/:id` | peserta.view | Berkas foto |
| GET, POST | `/peserta/foto-upload` | peserta.update | `file` (.zip) |

### 6.2 Group

Kelas atau kumpulan peserta. Bisa bertingkat, ditampilkan menjorok sesuai kedalaman.

- **Kolom**: Nama, Induk, Anggota (jumlah).
- **Aksi baris**: Anggota, Ubah, Hapus.
- **Isian form**: `name` (wajib), `parent_id`.
- **Import Excel**: Group*, Induk, No Ujian Anggota.

**Halaman Anggota** berisi No ujian, Nama, Jurusan, dengan dua cara menambah:

- **Tambah**: modal cari dan centang peserta, dengan saringan jurusan. Hasil dibatasi 100 baris; bila lebih, muncul anjuran mempersempit pencarian.
- **Impor nomor ujian**: tempel daftar nomor, periksa hasilnya (baru, sudah anggota, tidak ditemukan, ganda), hilangkan centang bila perlu, lalu tambahkan.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/group` | group.view | Daftar |
| POST | `/group/baru` | group.create | Tambah |
| GET, POST | `/group/:id/edit` | group.update | Ubah |
| POST | `/group/hapus` | group.delete | `ids` |
| GET | `/group/template` | group.create | Templat Excel |
| POST | `/group/import` | group.create | `file` → JSON `summary`, `errors[]` |
| GET | `/group/:id/anggota` | group.view | Daftar anggota |
| POST | `/group/:id/anggota` | group.update | `ids` |
| POST | `/group/:id/anggota/hapus` | group.update | `ids` |
| GET | `/group/:id/anggota/calon` | group.update | `q`, `major`, `page`, `per` → JSON `students[]`, `total`, `page`, `per_page` |
| POST | `/group/:id/anggota/impor/cek` | group.update | `raw` → potongan HTML hasil pencocokan |

### 6.3 Sesi

- **Kolom**: Kode, Nama, Peserta (jumlah).
- **Isian form**: `code` (dipakai kolom Kode Sesi di Excel peserta), `name`.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/sesi` | sesi.view | Daftar |
| POST | `/sesi/baru` | sesi.create | Tambah |
| GET, POST | `/sesi/:id/edit` | sesi.update | Ubah |
| POST | `/sesi/hapus` | sesi.delete | `ids` |

### 6.4 Jurusan

- **Kolom**: Kode, Nama. **Isian form**: `code`, `name`.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/jurusan` | jurusan.view | Daftar |
| GET, POST | `/jurusan/baru` | jurusan.create | Tambah |
| GET, POST | `/jurusan/:id/edit` | jurusan.update | Ubah |
| POST | `/jurusan/hapus` | jurusan.delete | `ids` |

### 6.5 Agama

- **Kolom**: Kode, Nama. Hanya bisa ditambah; belum ada ubah dan hapus.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/agama` | agama.view | Daftar |
| POST | `/agama/baru` | agama.create | `code`, `name` |

### 6.6 Matpel (mata pelajaran)

- **Kolom**: Kode, Nama, Agama, Jurusan, Korektor.
- **Isian form**: `code`, `name`, `religion_ids[]`, `major_ids[]`, `corrector_ids[]`. Korektor menentukan guru yang boleh mengoreksi mapel itu.
- **Import Excel**: Kode*, Nama*, Kode Agama, Kode Jurusan, Username Pengoreksi (tiga terakhir boleh lebih dari satu, dipisah koma).

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/matpel` | matpel.view | Daftar |
| GET, POST | `/matpel/baru` | matpel.create | Tambah |
| GET, POST | `/matpel/:id/edit` | matpel.update | Ubah |
| POST | `/matpel/hapus` | matpel.delete | `ids` |
| GET | `/matpel/template` | matpel.create | Templat Excel |
| POST | `/matpel/import` | matpel.create | `file` → JSON `summary`, `errors[]` |

### 6.7 Pengguna

Akun admin, operator, dan guru.

- **Kolom**: Username, Nama, Email, Role, Status, Login terakhir.
- **Saringan**: role.
- **Isian form**: `username`, `name`, `email`, `role`, `password` (wajib saat tambah, kosong berarti tidak diubah saat ubah), `is_active`.
- **Import Excel**: Username*, Nama*, Email, Role*, Password.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/pengguna` | user.view | Daftar |
| GET, POST | `/pengguna/baru` | user.create | Tambah |
| GET, POST | `/pengguna/:id/edit` | user.update | Ubah |
| POST | `/pengguna/hapus` | user.delete | `ids` |
| GET, POST | `/pengguna/import` | user.create | `file` |
| GET | `/pengguna/import/template` | user.create | Templat Excel |

---

## 7. Fungsi per halaman: Pelaksanaan

### 7.1 Banksoal

- **Kolom**: Kode, Nama, Mapel, Pembuat, Tipe (jumlah tipe soal), Status (Terbuka atau Terkunci).
- **Saringan**: matpel; pembuat (selain guru).
- **Aksi baris**: Soal, Ubah, Kunci atau buka kunci, Duplikat.
- **Tombol**: Tambah, Restore backup, Hapus terpilih.
- Bank yang dipakai jadwal tidak bisa dihapus. Bank terkunci bisa dilihat tetapi tidak bisa diubah.

**Form bank soal** (halaman penuh): `code`, `name`, `subject_id`, `sequence`, `description`, dan
**komposisi per tipe** (minimal satu tipe). Untuk tiap tipe `N`: `max_N` (jumlah soal), `weight_N`
(bobot persen), `options_N` (jumlah pilihan bawaan 2 sampai 6, hanya tipe 1 dan 4). Nomor soal
disusun dari komposisi ini. Saat mengubah, ada bagian **Transfer pemilik** (`author_id`).

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/banksoal` | bank.view | Daftar |
| GET, POST | `/banksoal/baru` | bank.create | Tambah |
| GET, POST | `/banksoal/:id/edit` | bank.update | Ubah |
| POST | `/banksoal/hapus` | bank.delete | `ids` |
| POST | `/banksoal/:id/kunci` | bank.key | Kunci atau buka |
| POST | `/banksoal/:id/duplikat` | bank.duplicate | Salin bank |
| POST | `/banksoal/:id/transfer` | bank.update | `author_id` |
| GET | `/banksoal/:id/cetak` | bank.view | Naskah; `?kunci=1` dengan kunci jawaban |
| GET | `/backup/bank` | bank.backup | `?bank_id=` → berkas .zip |
| POST | `/backup/bank/restore` | bank.backup | `file` → JSON `bank_id` |

### 7.2 Soal (editor)

Satu nomor per layar: `/dapur/banksoal/:id/soal?n=5`.

- **Kepala halaman**: jumlah nomor terisi, tombol Referensi, Import, Backup, dan Cetak naskah (tanpa atau dengan kunci).
- **Navigasi nomor**: sebelumnya, berikutnya, dan popup semua nomor yang dikelompokkan per tipe. Tanda warna: sudah diisi, belum diisi, sedang dibuka, belum lengkap. Ada pintasan ke nomor kosong berikutnya.
- **Tombol**: Simpan, Simpan & Selanjutnya, Pratinjau, Hapus.
- **Peringatan**: soal belum lengkap (audio atau posisi label), soal sudah dijawab peserta (nilai lama tidak berubah sebelum Nilai ulang), bank terkunci.
- Teks soal, opsi, dan pasangan memakai editor teks kaya: gambar, audio, tabel, dan rumus.

Isian bersama: `n`, `question_type`, `text`, `next` (1 untuk lanjut). Isian per tipe:

| Tipe | Isian editor |
|---|---|
| 1 Pilihan ganda | `option_count`, `option_key_i`, `option_text_i`, `option_correct` (indeks) |
| 3 Listening | Seperti tipe 1, ditambah `audio_id` dan `max_play` (0 = tanpa batas) |
| 4 Pilihan ganda kompleks | Seperti tipe 1, kunci `option_correct_i=1` per opsi |
| 2 Uraian | `reference` (jawaban rujukan), `rubric` (pedoman penilaian) |
| 9 Setuju/Tidak | `statement_count`, `statement_text_i`, `reference`, `rubric` |
| 8 Benar/Salah | `statement_count`, `statement_text_i`, `statement_value_i` (`true`/`false`) |
| 5 Menjodohkan | `pair_count`, `pair_left_i`, `pair_right_i` |
| 10 Menjodohkan banyak | Seperti tipe 5, ditambah `distractor_count`, `distractor_i` (pengecoh kanan) |
| 6 Isian singkat | `text_count`, `text_key_i` (beberapa jawaban yang diterima) |
| 7 Mengurutkan | `item_count`, `item_text_i` dalam urutan benar |
| 11 Matriks teks | `column_count`, `column_i`, `row_count`, `row_label_i`, `row_cell_i_j` (teks) |
| 12 Matriks checkbox | Seperti tipe 11, `row_cell_i_j=1` bila benar |
| 13 Mengelompokkan | `category_count`, `category_name_i`, `category_item_count_i`, `category_item_i_j` |
| 14 Isi rumpang | `cloze_text` dengan penanda `[1]` atau `{{1}}`, `blank_count`, `blank_i` |
| 16 Label gambar | `image_id`, `label_count`, `label_key_i`, `label_x_i`, `label_y_i` (persen) |

Tambahan: `absolute_eval` (semua benar baru dapat poin) untuk tipe 4, 5, 7, 8, 10, 11, 12, 13, 14, 16;
`case_sensitive` (peka huruf besar/kecil) untuk tipe 6, 11, 14.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/banksoal/:id/soal` | soal.view | Editor, `?n=` nomor |
| POST | `/banksoal/:id/soal/isi` | soal.view | Simpan. Soal baru perlu soal.create, soal lama perlu soal.update |
| GET | `/banksoal/:id/soal/:qid/preview` | soal.view | Pratinjau tampilan siswa |
| POST | `/banksoal/:id/soal/hapus` | soal.delete | `ids`, `n` |

**Import dari Word** (satu-satunya format):

1. Unduh templat Word yang sudah berisi semua nomor sesuai komposisi.
2. Unggah `.docx`, maksimal 10 MB. Belum ada yang disimpan.
3. Halaman **Validasi soal**: ringkasan (siap, ada pengingat, bermasalah, menimpa soal lama), peta nomor, saringan, dan kartu pratinjau tiap soal beserta letak masalahnya.
4. Simpan. Nomor bermasalah dilewati dan soal lama di nomor itu tidak berubah.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET, POST | `/banksoal/:id/import` | bank.import | `file` |
| GET | `/banksoal/:id/import/templat-word` | bank.import | Templat .docx |
| GET | `/banksoal/:id/import/validasi/:token` | bank.import | `?saring=bermasalah`, `pengingat`, `siap`, `semua` |
| GET | `/banksoal/:id/import/validasi/:token/gambar/:n` | bank.import | Gambar dari berkas |
| POST | `/banksoal/:id/import/validasi/:token/simpan` | bank.import | Simpan ke bank |
| POST | `/banksoal/:id/import/validasi/:token/batal` | bank.import | Batalkan |

### 7.3 Referensi

Bacaan, gambar, atau audio yang dipakai bersama beberapa soal.

- **Kolom**: Kode, Jenis (Bacaan, Gambar, Audio), Nama, Ringkasan, Dipakai (jumlah soal).
- **Isian form**: `code` (kosong berarti otomatis), `kind` (`text`, `image`, `audio`), `name`, `media_id`, `content`.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/banksoal/:id/referensi` | soal.view | Daftar |
| GET, POST | `/banksoal/:id/referensi/baru` | soal.create | Tambah |
| GET, POST | `/banksoal/:id/referensi/:sid/edit` | soal.update | Ubah |
| POST | `/banksoal/:id/referensi/hapus` | soal.delete | `ids` |

### 7.4 Media

Bukan menu. Dipakai editor soal sebagai jendela pilih atau unggah gambar dan audio.
Batas ukuran: gambar 10 MB, audio 50 MB.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| POST | `/media/upload.json` | media.upload | `file`, `kind` → JSON `media{id,name,mime,kind,url}` |
| GET | `/media/pick.json` | media.view | `q`, `kind`, `page` → JSON `items[]`, `total`, `page` (60 per halaman) |
| GET | `/media/:id/file` | media.view | Berkas, mendukung Range untuk audio |

### 7.5 Event

Kegiatan ujian.

- **Kolom**: Kode, Nama, Periode, Ruang (jumlah), Jadwal (jumlah), Status.
- **Isian form**: `code`, `name`, `starts_on`, `ends_on`, `description`, `is_active`.

**Detail event** berisi daftar ruang (Nama, Lokasi, Kapasitas, Peserta) dengan aksi tambah
ruang, hapus ruang, lihat dan keluarkan peserta, tempel daftar nomor ujian lalu periksa hasilnya (baru, pindah
dari ruang lain, sudah di ruang ini, tidak ditemukan) seperti di Anggota group, dan unggah
daftar `.txt` atau `.csv`. Ada tautan ke Kartu ujian dan Administrasi event itu.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/event` | event.view | Daftar |
| GET, POST | `/event/baru` | event.create | Tambah |
| GET | `/event/:id` | event.view | Detail dan ruang |
| GET, POST | `/event/:id/edit` | event.update | Ubah |
| POST | `/event/hapus` | event.delete | `ids` |
| POST | `/event/:id/ruang` | event.update | `name`, `capacity`, `location` |
| POST | `/event/ruang/:id/hapus` | event.update | Hapus ruang |
| GET, POST | `/event/ruang/:id/anggota` | event.update | GET modal peserta; POST `ids` |
| POST | `/event/ruang/:id/anggota/cek` | event.update | `raw` (tempelan nomor ujian); balasan panel centang |
| POST | `/event/ruang/:id/anggota/hapus` | event.update | `ids` |
| POST | `/event/ruang/:id/unggah` | event.update | `file` |

### 7.6 Jadwal

- **Kolom**: Tanggal, Jam, Nama (dengan label "Ulang · KKM 75" bila aktif), Event, Bank soal, Sesi (yang sedang dibuka), Ruang, Durasi.
- **Saringan**: event, status sesi (dibuka, tertutup), tanggal ujian.
- **Aksi baris**: menu Sesi (Buka Sesi 1, Buka Sesi 2, Tutup), Ubah, Duplikat.
- **Aksi massal**: buka atau tutup sesi, pindahkan ke event lain, hapus.
- **Hapus semua**: seluruh jadwal satu event atau semua event. Ditolak bila ada satu saja yang sudah dikerjakan.
- Sesi ditolak dibuka bila jadwal belum siap (misalnya soal belum lengkap); alasannya ditampilkan.

**Isian form** (halaman penuh):

| Isian | Arti |
|---|---|
| `event_id` | Event; tidak bisa diganti setelah dibuat |
| `name` | Nama jadwal |
| `bank_id` | Bank soal |
| `exam_date`, `start_time` | Tanggal dan jam; tanggal dibatasi periode event |
| `room_id` | Ruang, kosong berarti semua ruang |
| `duration_min` | Durasi dalam menit |
| `min_submit_min` | Baru boleh dikumpulkan setelah sekian menit |
| `group_ids[]` | Group peserta, boleh lebih dari satu |
| `shuffle_questions`, `shuffle_options` | Acak soal, acak opsi |
| `show_result` | Siswa boleh melihat nilai |
| `use_token` | Wajib token |
| `allow_void` | Boleh mengumpulkan dengan soal kosong |
| `ai_grading` | Koreksi uraian dengan AI; tampil hanya bila Koreksi AI aktif |
| `retake_enabled`, `kkm`, `max_retakes` | Ulang otomatis bila di bawah KKM. 0 = tanpa batas |

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/jadwal` | jadwal.view | `event_id`, `status`, `tanggal`, `q` |
| GET, POST | `/jadwal/baru` | jadwal.create | Tambah |
| GET, POST | `/jadwal/:id/edit` | jadwal.update | Ubah |
| POST | `/jadwal/hapus` | jadwal.delete | `ids` |
| POST | `/jadwal/hapus-semua` | jadwal.delete | `event_id`, kosong berarti semua event |
| POST | `/jadwal/transfer` | jadwal.update | `ids`, `target` |
| POST | `/jadwal/buka-sesi` | jadwal.update | `ids`, `bulk_session_id`, kosong berarti tutup |
| POST | `/jadwal/:id/sesi` | jadwal.update | `session_id`, kosong berarti tutup |
| POST | `/jadwal/:id/duplikat` | jadwal.create | Salin |
| GET | `/jadwal/ai-ringkasan` | jadwal.view | `?bank_id=` → JSON `summary{manual,without_guide,with_image}`, `vision` |

### 7.7 Token

- Token aktif ditampilkan besar agar bisa dibacakan atau diproyeksikan.
- Hitung mundur ke pergantian berikutnya, atau keterangan manual bila interval 0.
- Token sebelumnya masih diterima selama masa tenggang; jamnya ditampilkan.
- Tombol **Buat token baru sekarang** dan **Cabut token**.
- **Riwayat**: Token, Mulai, Berakhir, Dibuat oleh, Status (Aktif, Masih diterima, Dicabut, Habis), Dipakai.
- Halaman memuat ulang keadaan token setiap 30 detik.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/token` | token.view | Halaman |
| GET | `/token/aktif.json` | token.view | JSON `active`, `interval`, `next_at`, `next_text`, `previous`, `grace_text`, `server_time` |
| POST | `/token/baru` | token.create | Buat token |
| POST | `/token/cabut` | token.delete | Cabut token |

### 7.8 Monitor peserta

Halaman terpenting saat ujian, diperbarui langsung lewat WebSocket.

- **Pilihan jadwal**: "Semua jadwal berlangsung" atau satu jadwal. Bisa dibuka langsung dengan `?jadwal=ID`.
- **Kartu per jadwal**: jumlah mengerjakan, belum mulai, selesai, perlu perhatian. Menunya berisi buka sesi, tutup, jeda, kirim pesan.
- **Tab beserta angka**: Semua, Perlu perhatian, Mengerjakan, Belum mulai, Selesai.
- **Saringan**: cari nama atau nomor, ruang, sesi (bawaan "Sesi yang dibuka"), jurusan, grup.
- **Kolom**: Peserta, Jadwal, Ruang, Status, Bagian, Keluar layar, Sisa waktu.
- **Aksi baris**: Buka blokir (tombol utama bila terblokir), Tambah waktu, Selesaikan, Hentikan ulang, Reset ujian, Reset login.
- **Aksi massal**: Tambah waktu, Reset login, Selesaikan, Reset ujian. Hasil melaporkan berhasil, dilewati, dan gagal.
- **Jeda dan Lanjutkan jadwal**: menghentikan waktu semua peserta.
- **Kirim pesan**: maksimal 500 karakter, dengan contoh cepat dan riwayat.
- **Label tambahan**: "Menunggu AI", "Harus diulang", "Percobaan 2".

"Perlu perhatian" berarti salah satu dari: terblokir, harus mengulang, keluar layar mencapai
batas, atau sisa waktu kurang dari 5 menit.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/monitor` | monitor.view | Halaman |
| GET | `/monitor/ws` | monitor.view | WebSocket, `?schedule_id=` ID atau `all` |
| GET | `/monitor/snapshot` | monitor.view | Satu halaman peserta, lihat parameternya di bawah |
| GET | `/monitor/messages` | monitor.view | `schedule_id` → `messages[]` |
| POST | `/monitor/broadcast` | monitor.view | `schedule_id`, `message` |
| POST | `/monitor/unblock` | monitor.reset | `attempt_id` |
| POST | `/monitor/extend` | monitor.reset | `attempt_id`, `?minutes=` 1 sampai 240 |
| POST | `/monitor/reset` | monitor.reset | `attempt_id`; jawaban dihapus |
| POST | `/monitor/reset-login` | monitor.reset | `student_id` |
| POST | `/monitor/reset-login-all` | monitor.reset | `schedule_id` (ID atau `all`); saringan `major_id` dan `group_id` di query string |
| POST | `/monitor/stop-retake` | monitor.reset | `attempt_id` |
| POST | `/monitor/force-finish` | monitor.finish | `attempt_id` |
| POST | `/monitor/bulk/extend` | monitor.reset | JSON `targets[{schedule_id,student_id}]`, `minutes` |
| POST | `/monitor/bulk/reset-login` | monitor.reset | JSON `targets[]` |
| POST | `/monitor/bulk/reset` | monitor.reset | JSON `targets[]` |
| POST | `/monitor/bulk/finish` | monitor.finish | JSON `targets[]` |
| POST | `/monitor/sesi` | jadwal.update | `schedule_id`, `session_id` kosong berarti tutup |
| POST | `/monitor/sesi-hari-ini` | jadwal.update | `session_id`, untuk semua jadwal hari ini |
| POST | `/monitor/pause` | jadwal.pause | `schedule_id` |
| POST | `/monitor/resume` | jadwal.pause | `schedule_id` |

Aksi massal dibatasi 2.000 peserta per permintaan dan menjawab `done`, `skipped`, `failed`.

**Isi snapshot**

Server menyaring, mengurutkan, dan memotong daftar; browser hanya memegang satu halaman.

| Parameter | Isi |
|---|---|
| `schedule_id` | ID jadwal, atau `all` untuk semua yang berlangsung |
| `jadwal` | Mempersempit tab dan tabel ke satu jadwal; kartu jadwal tetap semua |
| `tab` | `all`, `attention`, `running`, `waiting`, `done` |
| `q`, `room` | Cari nama atau nomor; nama ruang |
| `sesi` | `open` (sesi yang dibuka), nama sesi, atau kosong untuk semua |
| `major_id`, `group_id` | Jurusan dan grup |
| `page`, `per` | Nomor halaman dan jumlah baris (bawaan 25) |
| `opsi=1` | Menyertakan `options`: pilihan ruang dan sesi, serta jumlah peserta |

```json
{
  "ok": true,
  "blur_limit": 3,
  "schedules": [{
    "id": "...", "name": "Matematika", "event_name": "PAS Ganjil",
    "counts": { "attn": 1, "run": 29, "wait": 4, "done": 2 },
    "paused": false, "paused_at": null,
    "open_session_id": "...", "open_session": "Sesi 1",
    "sessions": [{ "id": "...", "name": "Sesi 1" }]
  }],
  "page": 1, "per_page": 25, "matched": 36, "total": 36,
  "tabs": { "all": 36, "attention": 1, "running": 30, "waiting": 4, "done": 2 },
  "rows": [{
    "schedule_id": "...", "student_id": "...", "attempt_id": "...",
    "exam_no": "2026-001", "student_name": "...", "room_name": "Ruang 1",
    "session_id": "...", "session_name": "Sesi 1",
    "status": "in_progress", "current_part": 0, "part_total": 1,
    "blur_count": 0, "blocked": false, "score": null,
    "started_at": "...", "deadline_at": "...", "submitted_at": null, "updated_at": "...",
    "try_no": 1, "retake_state": "", "ai_pending": false
  }],
  "options": {
    "rooms": ["Ruang 1"], "sessions": ["Sesi 1"],
    "reach": { "all": 36, "<id jadwal>": 36 }, "students": 36
  }
}
```

Di `counts` tiap peserta dihitung sekali. Di `tabs`, peserta yang perlu perhatian juga
dihitung di tab statusnya. `matched` adalah jumlah baris yang cocok di semua halaman.

`attempt_id` kosong bila peserta belum mulai. Kenali baris dari pasangan
`schedule_id` + `student_id`, karena satu peserta bisa muncul di beberapa jadwal.

**Pesan WebSocket**: `{type, schedule_id, data, at}`

| `type` | Yang dilakukan frontend |
|---|---|
| `row` | Perbarui baris itu dari `data` bila sedang tampil, lalu ambil ulang `/monitor/snapshot` |
| `refresh` | Ambil ulang `/monitor/snapshot` |
| `broadcast` | Pesan pengawas terkirim |

Bila koneksi terputus: sambung ulang dengan jeda makin panjang, tampilkan statusnya
("Langsung" atau "Terputus, menyambung ulang..."), dan ambil snapshot tiap 20 detik.

Pengambilan ulang karena pesan digabung: paling sering tiap 5 detik, dan lebih jarang bila
server lambat menjawab. Tab browser yang tidak dilihat tidak mengambil apa pun.

### 7.9 Kartu ujian

- **Saringan**: event (wajib), ruang, sesi, jurusan, group, cari.
- **Kolom**: No ujian, Nama, Jurusan, Ruang, Sesi, Foto (ada atau belum).
- **Cetak kartu**: semua hasil saringan atau peserta terpilih. Delapan kartu per lembar A4, memuat password.
- **Pemberitahuan**: jumlah peserta tanpa ruang, tanpa foto, dan tanpa password yang bisa dicetak, dengan tautan perbaikannya.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/kartu` | kartu.view | Daftar |
| GET | `/kartu/foto/:id` | kartu.view | Foto peserta |
| GET, POST | `/kartu/cetak` | kartu.print | GET dengan saringan, POST `ids` |

### 7.10 Administrasi

Berita acara dan daftar hadir. Satu baris adalah satu jadwal di satu ruang dan satu sesi.

- **Saringan**: event (wajib), tanggal (hari ini terpilih otomatis), ruang, sesi, cari.
- **Kolom**: Tanggal, Jam, Jadwal, Ruang, Sesi, Peserta, Hadir.
- **Cetak per baris dan terpilih**: Berita acara (terisi), Berita acara kosong, Daftar hadir.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/administrasi` | administrasi.view | Daftar |
| GET, POST | `/administrasi/berita-acara` | administrasi.view | `rows` atau `ids`; `?kosong=1` |
| GET, POST | `/administrasi/daftar-hadir` | administrasi.view | `rows` atau `ids` |

---

## 8. Fungsi per halaman: Evaluasi

### 8.1 Koreksi

Menilai jawaban Uraian (tipe 2) dan Setuju/Tidak (tipe 9), nilai 0 sampai 100.

- **Pilih jadwal**: jadwal dengan sisa koreksi berada di atas, dengan progres.
- **Dua cara**: Per soal (satu nomor untuk semua peserta) atau Per peserta.
- Soal, jawaban rujukan, dan pedoman penilaian tampil sekali di atas daftar.
- **Input cepat**: ketik nilai lalu Enter, kursor pindah ke jawaban berikutnya. Tombol 0, 50, 100 langsung menyimpan. Catatan boleh diisi.
- **Tab**: Belum dikoreksi, Sudah, Semua, dan bila ada isinya: Dinilai AI, Perlu dicek, Gagal AI.
- **Koreksi AI**: Koreksi dengan AI, Ulangi yang gagal. Nilai AI berlabel beserta alasannya; nilai guru selalu menggantikan nilai AI.
- Bila antrean AI berhenti, muncul banner berisi penyebabnya.
- Bisa dibuka langsung: `/dapur/koreksi?jadwal=ID&peserta=ID&soal=ID`.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/koreksi` | koreksi.view | Halaman |
| GET | `/koreksi/schedules` | koreksi.view | `schedules[{id,name,event_name,total,done}]` |
| GET | `/koreksi/banks` | koreksi.view | `banks[]` |
| GET | `/koreksi/answers` | koreksi.view | `schedule_id`, `question_id`, `student_id`, `state`, `page`, `per` → `view` |
| POST | `/koreksi/save` | koreksi.save | `attempt_id`, `question_id`, `score`, `note`, `submitted_at`, `agreed` → `review` |
| GET | `/koreksi/reviews` | koreksi.view | `attempt_id` → riwayat koreksi |
| GET | `/koreksi/ai` | koreksi.view | `schedule_id` → `enabled`, `halt`, `jobs{open,done,failed}` |
| POST | `/koreksi/ai` | koreksi.save | `schedule_id`, `mode` (`antre` atau `ulangi`) → `queued`, `teacher` |

Isi `view`:

- `questions[]`: `id`, `sequence`, `bank_code`, `question_type`, `payload`, `answer_key`, `total`, `done`
- `students[]`: `id`, `exam_no`, `name`, `total`, `done`
- `items[]`: `attempt_id`, `question_id`, `student_id`, `exam_no`, `student_name`, `question_type`, `answer`, `score`, `note`, `reviewer_name`, `reviewed_at`, `submitted_at`, `source`, `ai_score`, `ai_note`, `ai_flag`, `ai_status`, `ai_error`
- Hitungan: `total`, `done`, `pending_count`, `done_count`, `ai_count`, `check_count`, `ai_failed_count`, `item_total`
- Nilai `state`: `pending`, `done`, `ai`, `check`, `ai_failed`, atau kosong untuk semua

`submitted_at` harus dikirim kembali persis seperti diterima. Bila peserta di-reset atau
mengulang, server menolak dengan `STALE_ATTEMPT` dan halaman perlu dimuat ulang.

### 8.2 Hasil ujian

- **Ringkasan**: Peserta, Selesai dinilai, Rata-rata, Tertinggi, Terendah, Menunggu koreksi (dengan tautan Koreksi sekarang).
- **Tab beserta angka**: Semua, Selesai, Menunggu koreksi, Sedang mengerjakan (bila ada), Belum ikut.
- **Saringan**: cari, ruang, jurusan, grup.
- **Kolom**: Peserta, Jurusan, Ruang, Status, Keluar layar, Selesai, Percobaan, Nilai.
- **Detail** (modal): jawaban per soal dengan kunci dan putusan (Benar, Salah, Sebagian 50%, Menunggu koreksi), saringan Salah saja dan Ragu, nilai per bagian, riwayat percobaan, serta cetak tanpa atau dengan kunci.
- **Nilai ulang**: menghitung ulang nilai satu jadwal dengan kunci terbaru.
- **Sebaran nilai**: jumlah peserta per puluhan (0 sampai 100) di sebelah ringkasan.
- **Unduh Excel** sesuai saringan.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/hasil` | hasil.view | Halaman |
| GET | `/hasil/list` | hasil.view | `schedule_id`, `state`, `q`, `room`, `major_id`, `group_id`, `page`, `per` → `results[]`, `summary`, `counts`, `rooms[]`, `total` |
| GET | `/hasil/detail` | hasil.detail | `attempt_id` → `detail`, `parts`, `items`, `tries[]` |
| GET | `/hasil/cetak` | hasil.detail | `attempt_id`, `kunci=1` |
| GET | `/hasil/export` | hasil.view | Excel, saringan sama dengan `/hasil/list` |
| POST | `/hasil/nilai-ulang` | koreksi.save | `schedule_id` → `notice` |

- `state`: `done`, `pending`, `running`, `absent`
- `summary`: `registered`, `finished`, `pending`, `running`, `absent`, `average`, `highest`, `lowest`, `bins[10]` (jumlah peserta per puluhan nilai)
- `items` memetakan ID soal ke skor 0 sampai 1; angka negatif berarti menunggu koreksi

### 8.3 Analisis soal

Statistik butir per bank soal.

- Waktu terakhir dihitung dan jumlah hasil baru sejak itu. Tombol **Hitung analisis**.
- Ringkasan: rata-rata (dengan terendah dan tertinggi), simpangan baku, reliabilitas, dan jumlah soal yang perlu revisi.
- **Peta soal**: tiap soal satu bulatan, mendatar menurut kesukaran dan tegak menurut daya beda. Soal yang perlu revisi berwarna merah.
- **Tab**: Semua, Perlu revisi, Sukar, Mudah.
- **Kolom**: No, Soal, Kesukaran (p), Daya beda, Pengecoh, tombol Buka soal.
- Bisa dibuka langsung: `/dapur/summary?bank=ID`.

| Kategori | Syarat |
|---|---|
| Sukar | p kurang dari 0,3 |
| Mudah | p lebih dari 0,7 |
| Perlu revisi | p kurang dari 0,3, p lebih dari 0,9, atau daya beda kurang dari 0,2 |

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/summary` | summary.view | Halaman |
| GET | `/summary/banks` | summary.view | `banks[]` |
| GET | `/summary/bank` | summary.view | `bank_id` → `statistic`, `schedules[]`, `new_results` |
| GET | `/summary/items` | summary.view | `bank_id` → `items[{question_id,sequence,question_type,sample_size,correct_count,p_value,discrimination,distractors,payload,answer_key}]` |
| POST | `/summary/generate` | summary.generate | `bank_id` → `statistic` |
| GET | `/summary/export` | summary.view | Excel |

### 8.4 Ledger nilai

Rekap nilai semua jadwal dalam satu event.

- Baris peserta, kolom jadwal, lalu Total, Rata-rata, dan Peringkat. Baris terakhir berisi rata-rata kelas.
- Bisa diurutkan menurut peserta atau peringkat. Jumlah kolom mengikuti jumlah jadwal, jadi tabel perlu bisa digeser ke samping.
- Isi sel: nilai, "Menunggu" (belum dikoreksi), "Mengerjakan", atau "-" (belum ikut).

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/ledger` | ledger.view | Halaman |
| GET | `/ledger/event` | ledger.view | `event_id`, `major_id`, `group_id` → `ledger{columns[],rows[],class_average[]}` |
| GET | `/ledger/export` | ledger.view | Excel |
| GET | `/ledger/cetak` | ledger.view | Halaman cetak |

`rows[].cells[].state` bernilai `scored`, `pending`, `running`, atau lainnya untuk belum ikut.

---

## 9. Fungsi per halaman: Pengaturan

Tiap menu berisi satu urusan dan punya alamat sendiri. Halaman Sekolah, Tampilan ujian,
dan Aturan ujian masing-masing hanya menyimpan isian yang ada di halaman itu. Pengguna
dengan `setting.view` tanpa `setting.update` bisa membuka ketiganya, tetapi isiannya terkunci.

Alamat tab lama (`/setting#shortcut`, `#device`, `#backup`, `#ai`) dialihkan ke halaman barunya.

### 9.1 Sekolah

Bagian Identitas, lalu Kop dan tanda tangan.

| Kunci | Label | Jenis |
|---|---|---|
| `school.name` | Nama sekolah | teks |
| `school.city` | Kota | teks |
| `school.address` | Alamat | teks |
| `school.logo` | Logo instansi | gambar, maksimal 2 MB |
| `school.header` | Kop cetak, satu baris per baris kop | teks |
| `school.head_name` | Nama kepala sekolah | teks |
| `school.head_nip` | NIP kepala sekolah | teks |
| `school.head_title` | Jabatan penanda tangan kartu | teks |

### 9.2 Tampilan ujian

Bagian Warna dan tema, lalu Teks untuk siswa. Contoh layar login di samping form ikut
berubah saat diisi.

| Kunci | Label | Jenis |
|---|---|---|
| `exam.theme` | Tema ujian: `terang` atau `gelap` | pilihan |
| `exam.color` | Warna utama aplikasi ujian dan admin | warna |
| `exam.welcome_text` | Teks sambutan di login siswa | teks |
| `exam.finish_text` | Teks di layar selesai | teks |

`exam.theme` dikirim ke aplikasi ujian, tetapi tampilan sekarang hanya memakai
`exam.color`. Warna itu menjadi warna dasar semua layar siswa dan semua halaman admin; warna tua, tipis,
dan garisnya dihitung `applyColor` di `exam.js` untuk siswa dan `Theme.CSS` di
`internal/web/theme.go` untuk admin, dengan rumus yang sama. Warna yang terlalu terang untuk teks putih
digelapkan secukupnya. Merah, kuning, dan hitam tidak ikut berubah.

### 9.3 Aturan ujian

Berlaku untuk semua jadwal. Bagiannya: Login dan perangkat, Layar ujian, Token dan kode
keluar, Jawaban uraian. Setting yang belum punya tempat di formulir mana pun tampil di
bagian Lainnya.

| Kunci | Label | Jenis |
|---|---|---|
| `security.login_once` | Satu akun hanya bisa login di satu perangkat | ya/tidak |
| `security.verify_device` | Perangkat harus diverifikasi admin | ya/tidak |
| `security.logout_code` | Kode yang diminta saat siswa keluar | teks |
| `security.token_interval_min` | Interval ganti token dalam menit, 0 = manual | angka |
| `security.auto_block` | Blokir otomatis bila sering keluar layar | ya/tidak |
| `security.max_blur` | Batas keluar layar. 3 berarti terblokir pada keluar ke-4 | angka |
| `security.fullscreen` | Wajib layar penuh | ya/tidak |
| `security.answer_upload` | Izinkan unggah gambar jawaban uraian | ya/tidak |
| `security.browser_agents` | Browser yang diizinkan, kosong berarti semua. Di layar satu nama per baris | JSON (daftar teks) |

### 9.4 Perangkat siswa, Koreksi AI, Shortcut beranda, Backup dan data

- **Perangkat siswa**: QR berisi alamat aplikasi ujian (bisa dicetak) dan daftar perangkat siswa (peserta, perangkat, IP, terakhir aktif, status) dengan aksi verifikasi dan hapus.
- **Koreksi AI**: aktif atau tidak, format API (Anthropic atau Kompatibel OpenAI), model, alamat API, kunci API, bisa membaca gambar, permintaan bersamaan, batas waktu, dan pemakaian 30 hari. Tombol Uji koreksi membuka popup untuk mencoba satu jawaban dengan isian yang belum disimpan. Kunci API tidak pernah dikirim ke browser; server hanya memberi tahu ada atau tidak (`has_key`).
- **Shortcut beranda**: tautan cepat dashboard per peran. Isian `role_code`, `label`, `href`, `icon`.
- **Backup dan data**: unduh backup sistem, restore dari `.zip`, dan hapus data transaksi dengan mengetik `HAPUS DATA`.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/setting`, `/setting/tampilan`, `/setting/aturan` | setting.view | Halaman Sekolah, Tampilan ujian, Aturan ujian |
| GET | `/setting/perangkat` | setting.device | Halaman |
| GET | `/setting/koreksi-ai` | setting.ai | Halaman |
| GET | `/setting/shortcut-beranda` | setting.shortcut | Halaman |
| GET | `/setting/backup` | setting.backup | Halaman |
| GET | `/setting/data` | setting.view | `settings[{key,label,group,kind,default,help,value}]`, `groups` |
| POST | `/setting/save` | setting.update | Nama isian sama dengan kunci setting |
| POST | `/setting/logo` | setting.update | `file` → `url` |
| GET, POST | `/setting/shortcuts` | setting.shortcut | Daftar dan tambah |
| POST | `/setting/shortcuts/delete` | setting.shortcut | `id` |
| GET | `/devices` | setting.device | `q`, `state` (`wait` atau `ok`), `page`, `per` → `devices[]`, `total`, `page`, `per_page` |
| POST | `/devices/verify` | setting.device | `id`, `verified` |
| POST | `/devices/delete` | setting.device | `id` |
| GET | `/devices/qr` | setting.device | Gambar QR alamat aplikasi ujian |
| GET | `/devices/qr/cetak` | setting.device | Lembar cetak QR |
| GET | `/ai/data` | setting.ai | `settings`, `usage`, `sample`, `defaults` |
| POST | `/ai/save` | setting.ai | Isian form; `api_key_action` = `set` atau `clear` |
| POST | `/ai/test` | setting.ai | Isian form ditambah `question`, `reference`, `rubric`, `answer` → `test` |
| POST | `/ai/resume` | setting.ai | Lanjutkan antrean |
| GET | `/ai/usage` | setting.ai | `usage` |
| GET | `/backup/system` | setting.backup | Unduh .zip |
| POST | `/backup/system/restore` | setting.backup | `file` |
| GET, POST | `/purge` | setting.backup | GET `counts`, `confirm_text`; POST JSON `confirm` |

### 9.5 Hak akses

Satu baris per menu, dikelompokkan menurut Master, Pelaksanaan, Evaluasi, dan Pengaturan.
Kolomnya Lihat, Tambah, Ubah, Hapus, dan Izin khusus. Tiap kotak berisi huruf depan peran
(O untuk Operator, P untuk Pengampu): hitam berarti boleh. Admin tidak ditampilkan karena
selalu memegang semua izin.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/hak-akses` | setting.menu | Matriks |
| POST | `/hak-akses` | setting.menu | `role_<id>` penanda peran ikut dikirim, `perm_<id>` daftar ID izin |

### 9.6 Audit log

Catatan siapa melakukan apa. Kolom: Waktu, Pengguna, Aksi (kalimat dan kodenya), ID data, IP. Bisa dicari menurut username atau aksi.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/audit` | audit.view | `q`, `page`, `per` |

### 9.7 Acuan UI

Untuk pengembang, jadi tidak ada di menu; buka lewat alamatnya. Isinya contoh semua komponen halaman admin beserta kelas dan aturan pakainya. Komponen baru
ditambahkan di sini dulu sebelum dipakai di halaman lain.

| Metode | Alamat | Izin | Keterangan |
|---|---|---|---|
| GET | `/acuan-ui` | setting.menu | Contoh komponen |

---

## 10. Aplikasi ujian siswa: layar dan perilaku

### Urutan layar

```text
Login → Daftar jadwal → Detail jadwal (+ token) → Mengerjakan → Konfirmasi → Selesai
             ↑  tab Jadwal / Hasil                    │                         │
             │                                        ├─ Transisi bagian        ├─ Kerjakan ulang
             │                                        ├─ Dijeda pengawas        │  (di bawah KKM)
             └────────────────────────────────────────┴─ Terblokir ─────────────┘
```

Saat dibuka atau dimuat ulang: ambil `/config`, lalu `/status`. Bila ada ujian yang
berjalan, langsung kembali ke soal. Bila tidak, ke daftar jadwal. Bila belum login, ke login.

### Susunan menurut lebar layar

Gaya ditulis untuk HP lebih dulu. Layar yang lebih lebar hanya menambah aturan di `exam.css`:

| Lebar | Susunan |
|---|---|
| di bawah 700px | HP, satu kolom penuh |
| 700px ke atas | Satu kolom di tengah |
| 760px ke atas | Login dua panel: lembar jawaban di kiri, formulir di kanan |
| 960px ke atas | Laptop dan komputer lab: jadwal dan detail dua kolom, daftar nomor selalu tampil di samping soal, konfirmasi kumpulkan dua kolom |
| 960px ke atas, tinggi sampai 760px | Jarak dirapatkan supaya layar pesan muat tanpa digulir |

- Setiap layar memberi nama susunannya lewat `kolom` (`masuk`, `jadwal`, `detail`, `ujian`), yang menjadi kelas `app-<nama>`.
- Panel samping di layar soal (`.samping`) digambar `drawSide()`, dipanggil dari `renderNav()`, hanya bila lebarnya 960px ke atas. Di bawah itu daftar nomor dibuka dari garis nomor.
- Lebar kolom tabel jawaban dihitung ulang saat ukuran jendela berubah.

### 10.1 Login

- Isian nomor ujian dan password. Tampilkan logo, nama sekolah, kota, dan teks sambutan dari `/config`.
- Kirim identitas perangkat yang tetap (disimpan di `localStorage`, kunci `nalar_device_id`).
- Pesan galat berbeda untuk: salah password, akun nonaktif, terlalu banyak percobaan, sudah login di perangkat lain, perangkat belum diverifikasi, browser tidak diizinkan.

### 10.2 Daftar jadwal

Tab **Jadwal** dan **Hasil**. Daftar dimuat ulang tiap 30 detik selama ada yang ditunggu.

| Keadaan | Kapan | Aksi |
|---|---|---|
| Siap | Sesi siswa dibuka | Mulai |
| Lanjutkan | Sudah mulai, belum selesai | Lanjutkan |
| Menunggu | Sesi belum dibuka | Tidak ada, tampilkan jam |
| Sesi lain | Yang dibuka sesi lain | Tidak ada |
| Terblokir | Diblokir | Hubungi pengawas |
| Harus mengulang | Nilai di bawah KKM | Kerjakan ulang |
| Terkunci | Ada jadwal lain yang wajib diulang | Tidak ada |

Bila ada jadwal yang wajib diulang, hanya jadwal itu yang tampil dan tab disembunyikan.
Jadwal yang sudah selesai pindah ke tab Hasil, dikelompokkan per tanggal.

### 10.3 Detail jadwal

Durasi, jumlah bagian, ruang, sesi, batas minimal pengumpulan, dan isian token bila
`use_token`. Token hanya diminta saat pertama mulai, tidak saat melanjutkan.

### 10.4 Mengerjakan

- **Kepala**: nama ujian, sisa waktu (merah saat tersisa 5 menit atau kurang), status simpan dan koneksi.
- **Soal**: satu soal per layar, tombol sebelumnya dan berikutnya, ragu-ragu, bilah progres.
- **Huruf pilihan** (A, B, C, ...) mengikuti urutan tampil, bukan `key`, karena opsi bisa diacak. Yang dikirim ke server tetap `key`.
- **Daftar nomor**: terjawab, ragu, kosong, sedang dibuka.
- **Ukuran huruf**: enam tingkat, pilihan diingat.
- **Pesan pengawas**: banner dari `broadcast` pada `/status`.
- **Soal, jawaban, dan status dimuat bersamaan.** Bila jawaban gagal dimuat, soal tidak boleh ditampilkan, karena siswa bisa mengira jawabannya hilang dan menimpanya.
- **Audio**: jumlah putar dibatasi `max_play` (0 = tanpa batas).

### 10.5 Simpan otomatis dan offline

| Aturan | Nilai sekarang |
|---|---|
| Pilihan disimpan | Seketika |
| Ketikan disimpan | 700 ms setelah berhenti mengetik |
| Gagal karena jaringan | Masuk antrean `localStorage` per attempt dan percobaan |
| Coba lagi | Tiap 10 detik dan saat koneksi kembali |
| `version` | Waktu klien dalam milidetik, harus selalu naik |

Tanggapan untuk kode galat dari `/jawab`:

| Kode | Yang dilakukan |
|---|---|
| `STALE` | Server punya jawaban lebih baru; ambil ulang dari `/jawaban` |
| `STALE_TRY` | Ujian sudah diulang dari awal; muat ulang ujian |
| `INVALID_STATE` | Ujian dijeda atau diblokir; tahan antrean dan cek `/status` |
| `BAD_ANSWER`, `WRONG_PART`, `TOO_LARGE` | Buang dari antrean, tidak akan pernah berhasil |

Antrean harus kosong sebelum mengumpulkan dan sebelum keluar.

### 10.6 Waktu

- Hitung dari `remaining_sec` dan `server_time`, bukan jam perangkat.
- Ambil `/status` tiap 30 detik selama mengerjakan, dan tiap 15 detik saat dijeda, diblokir, pindah bagian, atau koneksi putus, untuk menangkap tambahan waktu, jeda, blokir, dan pesan. Setelan jadwal di jawabannya boleh terlambat 5 detik.
- Saat waktu habis, kumpulkan otomatis dengan `auto: true`.
- Waktu tetap berjalan walau siswa keluar atau menutup aplikasi. Ini disengaja.

### 10.7 Mengumpulkan

- Tombol Selesai terkunci sampai `submit_open_at`, dengan keterangan jamnya.
- Dialog konfirmasi menampilkan jumlah terjawab, kosong, dan ragu.
- Bila `allow_void` false, semua soal wajib dijawab.
- Bila server menjawab `QUEUED`, tombol berisi keterangan menunggu giliran dan kirimannya diulang sendiri.
- Bila balasannya hilang (koneksi putus, 502), cek `/status` dulu: ujiannya bisa saja sudah dikumpulkan.
- Jadwal dengan beberapa bagian: selesaikan bagian, tunggu hitung mundur transisi, lanjut. Bagian sebelumnya tidak bisa dibuka lagi.

### 10.8 Selesai

- Tampilkan `finish_text`, dan nilai bila `show_result`.
- Bila nilai di bawah KKM dan `retake.state` adalah `can_retake`: tampilkan KKM dan nilai, dan **hanya** tombol Kerjakan ulang. Siswa baru boleh kembali ke jadwal setelah lulus atau kesempatannya habis.
- Bila `grading` bernilai `ai_pending` (uraian dinilai AI) atau `pending` (nilai belum dihitung): tampilkan keterangan menunggu dan ambil `/status` dengan jarak yang makin renggang (3 sampai 15 detik), maksimal 2 menit.

### 10.9 Anti-curang

Kejadian dilaporkan ke `POST /api/peserta/blur`. Server yang menghitung dan memblokir.

| Kejadian | Cara mendeteksi |
|---|---|
| Pindah tab atau aplikasi, layar mati | `visibilitychange` |
| Panel notifikasi, jendela mengambang, layar terbagi | `blur` jendela dan `document.hasFocus()` tiap 1 detik, toleransi 300 ms. Tidak dipakai di iPhone dan iPad |
| Keluar layar penuh | `fullscreenchange`, bila `fullscreen` aktif |
| Terjemahan otomatis browser | Deteksi perubahan halaman, tampilkan layar penutup |

Pengecualian yang sudah terbukti perlu:

- Satu kejadian keluar dihitung sekali walau memicu beberapa event (jeda 1,5 detik).
- Papan ketik HP yang muncul bukan pelanggaran (toleransi 2 detik).
- Di iPhone dan iPad (semua browser memakai WebKit) `document.hasFocus()` menjadi `false` begitu papan ketik ditutup, dan tidak berubah saat panel notifikasi ditarik. Karena itu kehilangan fokus tidak dihitung di sana. Panel notifikasi di iPhone tidak bisa dideteksi dari halaman web.
- Memilih gambar jawaban dikecualikan sampai 120 detik.
- Memuat ulang halaman tidak dihitung.
- Dropdown bawaan browser (`<select>`) bisa mencuri fokus dan terhitung keluar layar. Pakai dropdown buatan sendiri di aplikasi ujian.

Di area soal, salin, potong, klik kanan, dan seleksi teks dimatikan. Halaman memakai
`lang="id"` dan `translate="no"`.

---

## 11. API siswa

- Dasar alamat: `/api/peserta`. Login memakai cookie HttpOnly `nalar_peserta`, berlaku 8 jam.
- Kirim JSON. Tidak perlu token CSRF.
- Berhasil: `{"ok": true, ...}`. Gagal: `{"ok": false, "code": "...", "error": "pesan untuk siswa"}`.
- `error` sudah berbahasa Indonesia dan boleh ditampilkan langsung. Pakai `code` untuk logika.

| Metode | Alamat | Kirim | Terima |
|---|---|---|---|
| GET | `/config` | - | `theme`, `color`, `welcome_text`, `finish_text`, `school_name`, `school_city`, `school_logo`, `logout_code` (ya/tidak), `fullscreen`, `answer_upload` |
| POST | `/login` | `exam_no`, `password`, `device_id`, `device_os`, `device_name` | `exam_no`, `name` |
| POST | `/antrean` | `exam_no` | `ahead`, `wait_ms` (lihat antrean login di bawah) |
| POST | `/logout` | `code` bila `logout_code` aktif | - |
| GET | `/jadwal` | - | `schedules[]`, `server_time` |
| GET | `/hasil` | - | `results[]` |
| POST | `/token` | `schedule_id`, `token` | Token benar atau galat |
| POST | `/mulai` | `schedule_id`, `token` | `attempt_id`, `status`, `deadline_at`, `server_time`, `transition_sec`, `allow_void` |
| POST | `/ulang` | `schedule_id` (boleh kosong) | Sama dengan `/mulai`, ditambah `try_no` |
| GET | `/soal` | - | `parts[]`, `try_no` |
| GET | `/jawaban` | - | `answers[]`, `try_no` |
| POST | `/jawab` | `question_id`, `answer`, `doubtful`, `version`, `try_no` | `version` |
| POST | `/ragu` | Sama dengan `/jawab` | `version` |
| POST | `/part` | - | Selesaikan bagian → `status`, `current_part` |
| POST | `/part?continue=1` | - | Lanjut setelah transisi |
| POST | `/blur` | `?jenis=` `tersembunyi`, `layar_penuh`, `fokus`; `?sebab=terjemah` | `blur_count`, `blocked` |
| POST | `/selesai` | `auto: true` bila waktu habis | `status`, `show_result`, `score`, `retake`, `grading` |
| GET | `/status` | - | Lihat di bawah |
| GET | `/media/:id` | - | Gambar atau audio soal |
| POST | `/upload` | `file` multipart: JPG, PNG, GIF, WEBP, maksimal 5 MB | `id` |

**Antrean login**: saat ramai, `/login` menjawab 202 dengan `ok: false`, `code: "QUEUED"`, `exam_no`,
`ahead` (jumlah siswa di depan), dan `wait_ms` (perkiraan menunggu). Kirim `POST /antrean` dengan
`exam_no` itu sampai `ahead` 0, lalu ulangi `/login`. Nomor antrean melekat pada nomor ujian selama
30 menit sejak terakhir dilihat, jadi memuat ulang halaman tidak menggeser posisi. Bila antreannya
di bawah 3 detik, aplikasi menunggu tanpa layar tunggu. Pengatur lajunya `internal/exam/turn_queue.go`;
pensil di layar tunggu ada di `static/antre.js`.

**Antrean mengumpulkan**: saat ramai, `/selesai` juga menjawab 202 dengan `code: "QUEUED"`, `ahead`,
dan `wait_ms`. Ujiannya belum dikumpulkan. Tunggu selama `wait_ms` (paling lama 10 detik), lalu kirim
`/selesai` yang sama lagi; nomornya melekat pada attempt. Lajunya 50 per detik untuk tiap inti CPU.

**Nilai setelah mengumpulkan**: ujian ditutup dulu, baru nilainya dihitung. `/selesai` menunggu nilai
paling lama 1,5 detik. Bila belum jadi, `grading` berisi `pending` dan nilainya diambil lewat `/status`.
Kiriman ulang untuk ujian yang sudah dikumpulkan aman dan tidak menghitung nilai dari awal.
Penghitungnya `internal/service/grader.go`; yang gagal diulang worker setelah 30 detik.

**Isi `schedules[]`**: `id`, `name`, `event_name`, `session_name`, `open_session`, `session_open`,
`room_name`, `start_time`, `duration_min`, `min_submit_min`, `use_token`, `show_result`,
`part_count`, `status`, `attempt_id`, `retake`, `retake_open`, `locked_by`.
`room_name` adalah ruang siswa di event itu, atau ruang jadwal bila siswa belum dibagi ke ruang.

**Isi `results[]`**: `attempt_id`, `schedule_id`, `name`, `event_name`, `duration_min`, `status`,
`show_result`, `score`, `started_at`, `submitted_at`.

**Isi `/status`**: `{"status":"none"}` bila tidak ada ujian. Bila ada: `attempt_id`, `status`,
`current_part`, `blur_count`, `blocked`, `remaining_sec`, `server_time`, `deadline_at`,
`submitted_at`, `submit_open_at`, `show_result`, `score`, `finish_text`, `allow_void`,
`transition_left`, `retake`, `try_no`, `grading`, `broadcast{at,message}`.

**Objek `retake`**: `kkm`, `max_retakes` (0 = tanpa batas), `try_no`, `state` (kosong, `passed`,
`can_retake`, `exhausted`, `stopped`), `score` (tertinggi), `tries_left`, `final_score`.

### Kode galat

| Alamat | Kode |
|---|---|
| `/login` | `BAD_REQUEST`, `QUEUED` (202, bukan galat: lihat antrean login), `LOGIN_FAILED`, `INACTIVE`, `TOO_MANY`, `BROWSER_DENIED`, `DEVICE_UNVERIFIED`, `ALREADY_LOGGED_IN`, `SERVER` |
| `/logout` | `LOGOUT_CODE` |
| `/token` | `TOKEN_INVALID`, `TOKEN_EXPIRED`, `NOT_ENROLLED`, `NOT_FOUND` |
| `/mulai` | `NOT_OPEN`, `OTHER_SESSION`, `PAUSED`, `ALREADY_SUBMITTED`, `REMEDIAL_PENDING`, `NOT_ENROLLED`, dan kode token |
| `/ulang` | `RETAKE_NOT_ALLOWED`, `NOT_OPEN`, `PAUSED`, `INVALID_STATE`, `BLOCKED`, `BUSY` |
| `/jawab`, `/ragu` | `STALE`, `STALE_TRY`, `INVALID_STATE`, `WRONG_PART`, `BAD_ANSWER`, `TOO_LARGE` (batas 64 KB) |
| `/part` | `VOID_NOT_ALLOWED`, `LAST_PART`, `TRANSITION_WAIT`, `PAUSED` |
| `/selesai` | `QUEUED` (202, bukan galat: lihat antrean mengumpulkan), `MIN_TIME` (menyertakan `submit_open_at`), `VOID_NOT_ALLOWED`, `NOT_YET`, `INVALID_STATE` |

---

## 12. Tipe soal, isi soal, dan format jawaban

`/soal` mengirim `parts[{index, bank_id, bank_name, weight, questions[{id, type, payload}]}]`.
Payload tidak memuat kunci jawaban. Bidang bersama: `text` (HTML), `media_id`, `image_id`, `layout`.

| Tipe | Nama | Isi `payload` | Format `answer` |
|---|---|---|---|
| 1 | Pilihan ganda | `options[{key,text,media_id}]` | `{"choice":"A"}` |
| 2 | Uraian | - | `{"text":"...","images":["id"]}`, maksimal 5 gambar |
| 3 | Listening | `options`, `audio_id`, `max_play` | `{"choice":"A"}` |
| 4 | Pilihan ganda kompleks | `options` | `{"choices":["A","C"]}` |
| 5 | Menjodohkan | `lefts[]`, `rights[]` | `{"pairs":[{"left":"...","right":"..."}]}` |
| 6 | Isian singkat | - | `{"text":"..."}` |
| 7 | Mengurutkan | `items[]` | `{"order":["...","..."]}` |
| 8 | Benar/Salah | `statements[]` | `{"booleans":[true,false,null]}` |
| 9 | Setuju/Tidak | `statements[]` | `{"text":"1. Setuju - <pernyataan>\n2. Tidak setuju - <pernyataan>"}` |
| 10 | Menjodohkan banyak | `lefts[]`, `rights[]` termasuk pengecoh | Sama dengan tipe 5 |
| 11 | Matriks teks | `columns[]`, `rows[]` | `{"cells":["..."]}`, urut baris demi baris |
| 12 | Matriks checkbox | `columns[]`, `rows[]` | `{"checks":[true,false]}`, urut baris demi baris |
| 13 | Mengelompokkan | `items[]`, `categories[]` | `{"groups":["kategori item ke-1","..."]}` |
| 14 | Isi rumpang | `cloze_text`, `blank_count` | `{"blanks":["...","..."]}` |
| 16 | Label gambar | `image_id`, `points[{x,y}]` persen, `label_keys[]` | `{"labels":["...","..."]}` |

Hal yang perlu diperhatikan:

- Tipe 15 sudah dihapus. Tipe 2 dan 9 dinilai guru atau AI, sisanya otomatis.
- Untuk tipe 5, 7, 10, dan 13, kirim kembali teks **persis** seperti diterima, termasuk HTML-nya. Server mencocokkan teks itu.
- Rumpang ditandai `[1]` atau `{{1}}` di dalam `cloze_text`.
- Rumus memakai pembatas `$$...$$`, `\[...\]`, `$...$`, `\(...\)` dan dirender KaTeX.
- `text` adalah HTML dan bisa berisi gambar, tabel, dan daftar. Gambar lebar dan tabel perlu bisa digeser atau diperbesar di HP.
- Di HP, tipe 5, 7, 10, dan 13 perlu cara menjawab dengan ketuk. Seret saja sulit di layar kecil.

---

## 13. Aturan teknis area admin

- **Login**: cookie HttpOnly `nalar_session`. Belum login diarahkan ke `/dapur`; permintaan dengan `Accept: application/json` mendapat 401.
- **CSRF**: setiap permintaan selain GET wajib membawa token lewat header `X-CSRF-Token` atau isian `_csrf`. Token ada di `<meta name="csrf-token">`.
- **Alamat dasar**: JavaScript membaca `/dapur` dari `<meta name="admin-base">`. Jangan menulisnya langsung di banyak tempat.
- **Keluar**: `POST /logout` dengan token CSRF.
- **Endpoint JSON** menjawab `{"ok": true, ...}` atau `{"ok": false, "code": "...", "error": "..."}`.
- **Form POST biasa** berakhir redirect ke daftar dengan `?ok=pesan` atau `?err=pesan`.
- **Form di modal** dikirim lewat fetch dengan header `X-Nalar-Modal: 1`. Jawabannya:

| Keadaan | Jawaban |
|---|---|
| Buka form (GET) | Potongan HTML isi modal |
| Tambah berhasil | `{"redirect": "/dapur/..."}` |
| Ubah berhasil | `{"ok": "pesan"}` |
| Isian salah | Status 422, `{"error": "pesan"}` |

- **Aksi massal** mengirim isian `ids` berulang.
- **Batas unggah** server 220 MB; batas tiap fitur lebih kecil dan disebut di masing-masing bagian.
- **Alamat umum lain**: `/pub/logo` (logo sekolah, tanpa login), `/healthz`, `/readyz`.
- **Alamat yang hanya mengalihkan**, tidak perlu layar baru:

| Alamat | Dialihkan ke |
|---|---|
| `/dapur/ujian-peserta`, `/dapur/login-peserta` | Monitor |
| `/dapur/event/:id/kartu` | Kartu ujian |
| `/dapur/event/:id/hadir` | Administrasi |
| `/dapur/jadwal/:id` | Form ubah jadwal |
| `/dapur/banksoal/:id/soal/baru`, `/dapur/banksoal/:id/soal/:qid/edit` | Editor soal |

---

## 14. Endpoint baru bila admin dibuat sebagai SPA

Semua endpoint di bagian ini **belum ada**. Nama alamatnya usulan. Logika simpan dan
validasinya sudah tersedia di `internal/service`, jadi yang ditambah adalah lapisan JSON.

**Wajib lebih dulu**

| Usulan | Isi |
|---|---|
| `POST /api/admin/login` | Login dengan jawaban JSON |
| `GET /api/admin/me` | Pengguna, peran, daftar izin, token CSRF, menu, angka sisa koreksi |
| `GET /api/admin/pilihan` | Isi dropdown: jurusan, agama, sesi, group, mapel, event, ruang, jadwal, peran |

**Data master dan pelaksanaan** (daftar berhalaman, ambil satu, tambah, ubah, hapus)

| Bagian | Tambahan di luar tambah, ubah, hapus |
|---|---|
| Peserta | Aktifkan, nonaktifkan, foto. Pemeriksaan import sudah JSON |
| Group | Pohon group, anggota, dan hasil cek nomor ujian (sekarang HTML) |
| Sesi, Jurusan, Agama, Matpel, Pengguna | - |
| Bank soal | Komposisi, kunci, duplikat, transfer |
| Soal | Daftar nomor beserta statusnya, isi satu soal, simpan, pratinjau, hasil validasi import |
| Referensi | - |
| Event | Ruang dan anggota ruang |
| Jadwal | Buka sesi, pindah event, duplikat, hapus semua |
| Kartu ujian, Administrasi | Daftar saja; halaman cetak bisa tetap dari server |

**Pengaturan dan lainnya**: matriks hak akses, audit log, profil, isi dashboard, riwayat token.

Halaman cetak (kartu, berita acara, daftar hadir, naskah, hasil, ledger) sebaiknya tetap
memakai versi server. Ukuran dan pemisah halamannya sudah disesuaikan untuk kertas A4.

---

## 15. Yang bebas diubah dan yang tidak boleh hilang

### Bebas diubah

- Warna, huruf, ikon, tata letak, animasi, dan gaya navigasi.
- Susunan menu dan pengelompokannya, selama semua fungsi tetap bisa ditemukan.
- Bentuk tabel di HP, misalnya menjadi kartu.
- Isi dan susunan Beranda.
- Kalimat di layar, selama artinya tetap.

### Tidak boleh hilang

**Aplikasi ujian**

1. Jawaban tersimpan otomatis, bertahan saat offline, dan pulih setelah halaman dimuat ulang.
2. Status simpan selalu terlihat siswa.
3. Waktu mengikuti server dan otomatis mengumpulkan saat habis.
4. Deteksi keluar layar beserta semua pengecualiannya.
5. Siswa di bawah KKM hanya melihat tombol Kerjakan ulang.
6. Berjalan baik di HP murah, layar 360 px, dan jaringan lambat.

**Admin**

1. Tombol dan menu mengikuti izin, bukan nama peran.
2. Konfirmasi sebelum hapus, reset ujian, selesaikan paksa, cabut token, dan hapus data.
3. Monitor diperbarui langsung dan tetap berjalan saat WebSocket putus.
4. Koreksi bisa dikerjakan cepat hanya dengan papan ketik.
5. Import selalu menampilkan hasil pemeriksaan sebelum menyimpan.
6. Pesan galat menyebut penyebab dan cara memperbaikinya.

**Aksesibilitas**: fokus terlihat, modal bisa ditutup dengan Esc, status tidak hanya
dibedakan warna, dan target sentuh minimal 44 px di aplikasi ujian.

---

## 16. Daftar layar untuk didesain

**Aplikasi ujian**

- [ ] Login, termasuk semua pesan galat
- [ ] Daftar jadwal: siap, lanjutkan, menunggu, sesi lain, terblokir, harus mengulang, terkunci, kosong
- [ ] Tab Hasil
- [ ] Detail jadwal dan isian token
- [ ] Mengerjakan: 15 tipe soal
- [ ] Daftar nomor, ukuran huruf, pesan pengawas
- [ ] Status koneksi: tersimpan, menyimpan, offline
- [ ] Konfirmasi kumpulkan
- [ ] Transisi bagian
- [ ] Dijeda, terblokir, wajib layar penuh, terjemahan aktif
- [ ] Selesai: dengan nilai, tanpa nilai, menunggu AI, harus mengulang, kesempatan habis
- [ ] Dialog keluar dengan kode

**Admin**

- [ ] Setup awal dan halaman selesai setup
- [ ] Login
- [ ] Kerangka: kepala, navigasi, profil, navigasi di HP
- [ ] Dashboard
- [ ] Pola tabel: cari, saringan, aksi massal, paginasi, kosong, memuat, galat
- [ ] Pola modal: form, konfirmasi, import bertahap dengan progres
- [ ] Peserta, Group, Anggota group, Sesi, Jurusan, Agama, Matpel, Pengguna
- [ ] Banksoal, form komposisi, editor 15 tipe soal, pratinjau, validasi import, referensi, pemilih media
- [ ] Event, detail event dan ruang
- [ ] Jadwal dan form jadwal
- [ ] Token, dengan mode besar untuk proyektor
- [ ] Monitor
- [ ] Kartu ujian, Administrasi
- [ ] Koreksi, Hasil ujian dan detail, Analisis soal, Ledger nilai
- [ ] Pengaturan (7 halaman), Hak akses, Audit log
- [ ] Akses ditolak (403), tidak ditemukan (404), galat server (500)

---

## 17. Letak kode

| Yang dicari | Letak |
|---|---|
| Aplikasi ujian siswa | `internal/web/static/exam.js`, `internal/web/static/exam.css`, kerangka `internal/web/exam.templ`. Berkas baru untuk halaman ini ditambahkan ke daftar `bundles` di `internal/web/static_file.go` |
| Halaman admin | `internal/web/*.templ` |
| Menu | `internal/web/menu.go` |
| JS halaman operasional (Monitor, Koreksi, Hasil, Analisis, Ledger, Pengaturan) | `internal/web/static/pages.js` |
| JS umum (modal, dropdown, tabel) | `internal/web/static/ui.js` |
| Editor soal | `internal/web/static/editor.js` |
| CSS admin | `assets/css/input.css`, hasil di `internal/web/static/app.css` |
| Warna dasar admin | `internal/web/theme.go`, dipasang `internal/server/theme.go` |
| Contoh komponen admin | `internal/web/styleguide*.templ` (`/dapur/acuan-ui`, tidak ada di menu) |
| Rute dan handler | `internal/server/*_handlers.go` |
| Logika dan validasi | `internal/service` |
| Alamat dasar admin | `internal/paths` |
| Izin bawaan | `internal/db/migrations` |

Perintah pengembangan: `make up` menyalakan semua layanan, `make templ` membangun ulang
templat, `make css` membangun CSS, `make check` menjalankan semua pemeriksaan.

Dokumen lain yang terkait:

- [Panduan pengguna](PANDUAN-PENGGUNA.md): cara pakai tiap menu dari sisi pengguna
- [Panduan deploy](PANDUAN-DEPLOY.md): pemasangan dan perawatan server
