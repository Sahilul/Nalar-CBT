# Panduan Pengguna Nalar CBT

Dokumen ini menjelaskan alur kerja harian operator dan guru di Nalar CBT, dari
menyiapkan data sampai menerbitkan hasil ujian.

## 1. Peran pengguna

| Peran | Kode | Kewenangan utama |
|---|---|---|
| Super admin | `EVIL` | Semua menu, semua bank soal, pengaturan sistem |
| Operator | `OPRA` | Data peserta, jadwal, token, monitor, hasil |
| Guru | `EVAL` | Bank soal miliknya, koreksi, summary |

Izin per peran diatur di menu **Hak akses**. Bila sebuah menu tidak muncul,
periksa izin peran tersebut.

## 2. Mulai dari nol

Dashboard menampilkan panduan enam langkah. Langkah yang sudah selesai diberi
tanda centang.

1. **Atur identitas sekolah** — menu **Instansi**. Isi nama sekolah, kota,
   alamat, logo, dan teks kop. Nilai ini dipakai pada kop naskah cetak dan
   halaman login peserta.
2. **Tambah data master** — menu **Agama**, **Jurusan**, **Matpel**. Mata
   pelajaran wajib ada sebelum membuat bank soal.
3. **Impor peserta** — menu **Peserta**. Peserta bisa ditambah satu per satu
   atau diimpor dari berkas Excel. Format kolom ada di
   `docs/spec/import-format.md`.
4. **Buat bank soal** — menu **Banksoal**. Buat bank, isi soal, lalu susun
   blueprint bila soal akan diacak per paket.
5. **Susun event dan jadwal** — menu **Event** lalu **Jadwal**. Tentukan ruang,
   sesi, durasi, dan token.
6. **Pantau dan koreksi** — menu **Monitor peserta**, **Koreksi**, lalu
   **Hasil ujian**.

## 3. Menyusun bank soal

1. Buka **Banksoal**, klik **Tambah bank**.
2. Isi kode, nama, mata pelajaran, dan deskripsi. Kode bank harus unik.
3. Isi **Komposisi soal per tipe** (wajib, minimal satu tipe): jumlah soal,
   bobot, dan untuk pilihan ganda serta pilihan ganda kompleks **jumlah
   pilihan** jawaban bawaan. Nomor soal disusun dari komposisi ini.
4. Buka bank, lalu isi soal per nomor. Opsi pilihan ganda boleh berupa gambar.
5. Soal Listening yang belum punya audio dan soal label gambar yang titiknya
   belum diatur ditandai titik kuning (belum lengkap). Cek kesiapan jadwal
   menolaknya sampai dilengkapi.
6. Klik **Cetak naskah** lalu pilih tanpa atau dengan kunci jawaban.

### Mengisi soal lewat Word

1. Di halaman Soal, klik **Import**, lalu **Unduh templat > Word, sesuai
   komposisi bank**. Templat berisi satu tabel per nomor; nomor yang sudah
   berisi soal ikut tertulis.
2. Isi teks soal, opsi, dan baris **Kunci** di Word. Cara menulis kunci tiap
   tipe ada di halaman pertama templat. Gambar disisipkan sejajar dengan teks;
   rumus memakai **Sisipkan > Persamaan**.
3. Unggah berkasnya di modal **Import**, lalu klik **Periksa soal**.
4. Halaman **Validasi soal** menampilkan setiap nomor seperti di CBT. Nomor
   merah bermasalah dan ditunjukkan letaknya di Word (tabel dan baris);
   nomor kuning berisi pengingat. Perbaiki di Word lalu **Unggah ulang**, atau
   klik **Simpan** untuk menyimpan nomor yang valid. Nomor yang sudah berisi
   soal akan ditimpa; nomor yang bermasalah dilewati.
5. Audio Listening diunggah di editor soal setelah impor.

Berkas Word dari templat aplikasi CBT lain (baris TS, KJ, ABS, KD) juga bisa
diimpor tanpa diedit.

## 4. Menyiapkan jadwal ujian

1. Buat **Event** sebagai wadah satu periode ujian.
2. Di dalam event, buat **Ruang** dan **Sesi**.
3. Buat **Jadwal**: pilih bank soal, sesi, durasi, dan apakah memakai token.
4. Tambahkan peserta ke jadwal. Peserta bisa dipilih per group atau per
   jurusan.
5. Bila memakai token, buka menu **Token** untuk melihat atau membuat ulang
   token jadwal.

## 5. Saat ujian berlangsung

- **Monitor peserta** menampilkan status tiap peserta: belum mulai, sedang
  mengerjakan, selesai. Data diperbarui otomatis.
- **Ujian peserta** menampilkan daftar peserta yang sedang aktif.
- **Login peserta** dipakai untuk mereset sesi peserta yang terkunci.
- Bila peserta terputus, jawaban yang sudah tersimpan tetap ada. Peserta bisa
  masuk kembali dengan nomor ujian dan password yang sama.

## 6. Setelah ujian

1. **Koreksi** — periksa jawaban esai. Nilai esai disimpan per butir.
2. **Hasil ujian** — lihat nilai akhir, unduh rekap Excel, atau cetak kartu
   hasil.
3. **Summary banksoal** — analisis butir soal: tingkat kesukaran (p), daya
   beda, dan sebaran distraktor. Klik **Generate** untuk menghitung ulang.
4. **Ledger peserta** — riwayat lengkap jawaban peserta per butir.

## 7. Perawatan data

- **Backup bank soal** — menu **Banksoal**, tombol **Backup**. Menghasilkan
  berkas zip berisi manifest dan media. Pulihkan lewat **Restore**.
- **Backup sistem** — menu **Instansi**, bagian **Backup sistem**. Menyimpan
  seluruh tabel dan media ke satu berkas zip.
- **Hapus data transaksi** — menu **Instansi**, bagian **Hapus data**. Data
  ujian (attempt, jawaban, koreksi, statistik) dihapus, sedangkan data master
  dan bank soal tetap. Wajib mengetik `HAPUS DATA` untuk melanjutkan.

## 8. Impor data dari versi lama

Jalankan dari host:

```
make sh
tool import-legacy -file /path/ke/exo-dump.sql
```

Perintah ini membaca baris `INSERT INTO` dari dump lama dan memetakan agama,
jurusan, mata pelajaran, peserta, bank soal, dan soal. Baris yang tidak dikenali
dilewati dan dilaporkan pada ringkasan akhir.

## 9. Pemecahan masalah

| Gejala | Penyebab umum | Tindakan |
|---|---|---|
| Menu tidak muncul | Izin peran kurang | Periksa **Hak akses** |
| Peserta tidak bisa login | Sesi lama masih aktif | Reset lewat **Login peserta** |
| Token ditolak | Token sudah diganti | Buka **Token**, lihat token aktif |
| Nilai esai kosong | Belum dikoreksi | Buka **Koreksi** |
| Cetak tanpa kop | Identitas sekolah kosong | Isi di menu **Instansi** |
