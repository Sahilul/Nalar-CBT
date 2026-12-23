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

Saat aplikasi pertama kali dibuka, halaman **Setup awal** meminta nama sekolah,
kota, alamat, serta nama, username, dan password admin. Setelah disimpan,
halaman berikutnya menunjukkan dua alamat login: siswa di `/` (nomor ujian dan
password peserta), admin, guru, dan operator di `/dapur`.

Beranda menampilkan panduan **Mulai dari nol**. Langkah yang sudah selesai diberi
tanda centang.

1. **Atur identitas sekolah** di menu **Instansi**. Isi nama sekolah, kota,
   alamat, logo, dan teks kop. Nilai ini dipakai pada kop naskah cetak dan
   halaman login peserta. Isi juga nama, NIP, dan jabatan kepala sekolah:
   ketiganya dicetak sebagai penanda tangan kartu ujian (kosong = garis
   titik-titik untuk ditulis tangan).
2. **Tambah data master** di menu **Agama**, **Jurusan**, **Sesi**, dan
   **Matpel**. Mata pelajaran wajib ada sebelum membuat bank soal; sesi wajib
   ada sebelum menambah peserta.
3. **Impor peserta** di menu **Peserta**. Peserta bisa ditambah satu per satu
   atau diimpor dari berkas Excel. Unduh templatnya lewat **Impor Excel >
   Unduh templat**. Kolom: No Ujian (wajib), Nama (wajib), Kode Jurusan, Kode Agama,
   **Kode Sesi** (wajib, sesuai kode di Master > Sesi), dan Password. Password
   dipakai persis seperti yang diisi; kosong berarti `nalar123`. Baris dengan
   kode sesi kosong atau tidak dikenal ditolak. Bila password diawali angka 0,
   ubah format kolomnya menjadi Teks supaya angka 0 tidak dibuang Excel.
   Password satu peserta diganti lewat **Ubah**. No Ujian disimpan dengan
   huruf besar; saat login siswa boleh mengetiknya dengan huruf kecil.
   Peserta yang sudah punya hasil ujian tidak bisa dihapus, karena hasilnya
   akan ikut hilang. Pakai **Nonaktifkan** supaya ia tidak bisa login lagi.
4. **Buat bank soal** di menu **Banksoal**. Buat bank, isi soal, lalu susun
   blueprint bila soal akan diacak per paket.
5. **Susun event dan jadwal** di menu **Event** lalu **Jadwal**. Tentukan ruang,
   tanggal ujian, durasi, dan token.
6. **Pantau dan koreksi** di menu **Monitor peserta**, **Koreksi**, lalu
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
6. Klik **Cetak naskah** lalu pilih tanpa atau dengan kunci jawaban. Pilihan
   menjodohkan, item mengurutkan, dan item mengelompokkan dicetak teracak.
   Urutannya sama di kedua naskah, jadi lembar kunci cocok dengan naskah
   siswa.

### Mengisi soal lewat Word

1. Di halaman Soal, klik **Impor Word**, lalu **Unduh templat Word**. Templat
   mengikuti komposisi bank dan berisi satu tabel per nomor; nomor yang sudah
   berisi soal ikut tertulis.
2. Isi teks soal, opsi, dan baris **Kunci** di Word. Cara menulis kunci tiap
   tipe ada di halaman pertama templat. Gambar disisipkan sejajar dengan teks;
   rumus memakai **Sisipkan > Persamaan**.
3. Unggah berkasnya di modal **Impor Word**, lalu klik **Periksa soal**.
4. Halaman **Validasi soal** menampilkan setiap nomor seperti di CBT. Nomor
   merah bermasalah dan ditunjukkan letaknya di Word (tabel dan baris);
   nomor kuning berisi pengingat. Perbaiki di Word lalu **Unggah ulang**, atau
   klik **Simpan** untuk menyimpan nomor yang valid. Nomor yang sudah berisi
   soal akan ditimpa; nomor yang bermasalah dilewati.
5. Audio Listening diunggah di editor soal setelah impor.

Berkas Word dari templat aplikasi CBT lain (baris TS, KJ, ABS, KD) juga bisa
diimpor tanpa diedit.

## 4. Menyiapkan jadwal ujian

1. Siapkan sesi di **Master > Sesi** (kode dan nama, mis. kode `1` Sesi 1,
   kode `2` Sesi 2). Sesi adalah sif peserta dan berlaku untuk semua event.
   Sesi tiap peserta diisi di form Peserta atau kolom **Kode Sesi** saat impor
   Excel.
2. Buat **Event** sebagai wadah satu periode ujian, lalu buat **Ruang** di
   detail event. Untuk mengisi ruang, klik **Isi peserta** atau
   **Atur peserta**, tempel nomor ujian (boleh satu kolom dari Excel), klik
   **Cek peserta**, lalu **Tambahkan**. Bisa juga mengunggah daftar. Satu peserta
   hanya menempati satu ruang per event: menambahkannya ke ruang lain berarti
   memindahkannya. Untuk melepas peserta, klik **Atur peserta** di kartu ruang,
   centang namanya, lalu **Keluarkan**.
3. Buat **Jadwal**: pilih event, satu bank soal, tanggal ujian, jam mulai,
   durasi, dan apakah memakai token. Satu jadwal memakai satu bank soal dan
   melayani semua sif; jadwal baru berstatus **Tertutup**.
4. Peserta jadwal diambil dari **Target group**, boleh lebih dari satu group.
   Peserta susulan dimasukkan ke salah satu group itu di menu **Group**.
   Group yang masih dipakai jadwal hari ini atau mendatang tidak bisa dihapus,
   begitu juga group yang sub-groupnya tidak ikut dipilih.
5. Pada hari ujian, buka sesi di kolom **Sesi** daftar jadwal (**Buka Sesi 1**),
   atau centang beberapa jadwal lalu pakai **Buka sesi jadwal terpilih**, atau
   dari Monitor (**Buka sesi hari ini**). Peserta hanya
   bisa mulai bila sesinya sedang dibuka. Sesi tidak bisa dibuka sebelum cek
   kesiapan lolos (bank soal berisi soal yang lengkap, peserta ada, tanggal ujian
   di dalam rentang event). Setelah sif pertama mulai, buka **Sesi 2**; peserta
   sif pertama yang masih mengerjakan tetap bisa melanjutkan.
6. Token ujian berlaku untuk **semua jadwal** yang wajib token. Buka menu
   **Token**, klik **Buat token baru sekarang** sekali, lalu umumkan tokennya di
   ruang ujian. Token berganti otomatis sesuai **Interval ganti token** di
   Setting > Keamanan (0 = hanya lewat tombol); halaman Token menampilkan hitung
   mundurnya. Token sebelumnya masih diterima selama satu interval. Peserta
   yang sudah mulai tidak perlu token lagi saat melanjutkan ujian.
7. Cetak kartu peserta di **Pelaksanaan > Kartu ujian**. Pilih event; saring
   per ruang, sesi, jurusan, atau group bila perlu. Tombol **Cetak kartu**
   berisi dua pilihan:
   - **Semua hasil saringan**: 8 kartu per halaman A4.
   - **Peserta terpilih**: centang baris dulu, misalnya untuk mencetak ulang
     kartu yang hilang.
   Kartu memuat nomor ujian dan password peserta. Mencetak ulang tidak
   mengubah password, jadi kartu lama tetap berlaku.
   Peserta tanpa ruang di event tidak punya kartu; halaman memberi tahu
   jumlahnya. Peserta tanpa foto dicetak dengan kotak tempel foto.
8. **Ulang otomatis** (opsional): di form jadwal, centang **Ulang otomatis bila
   di bawah KKM**, lalu isi **KKM** dan **Maksimal mengulang** (0 = tanpa
   batas).
   - Peserta yang nilainya di bawah KKM langsung **Kerjakan ulang** dari
     layar selesai, tanpa token. Soal dan pilihan jawaban diacak ulang.
   - Selama masih ada kesempatan, peserta tidak bisa kembali ke daftar jadwal
     atau hasil ujian: layar selesai hanya punya tombol Kerjakan ulang, dan
     daftar jadwal hanya menampilkan ujian yang harus diulang. Jalan kembali
     terbuka setelah nilainya mencapai KKM atau kesempatan habis.
   - Nilai akhir adalah nilai tertinggi dari semua percobaan. Jumlah keluar
     layar terbawa ke percobaan berikutnya.
   - Selama peserta masih harus mengulang, jadwal lain di hari itu terkunci
     untuknya.
   - Di Monitor, peserta yang mengulang diberi tanda **Percobaan N**. Tombol
     **⋯ > Hentikan ulang** menghentikannya; nilainya tetap dan peserta bisa
     mengerjakan ujian lain.
   - Jadwal berisi soal Uraian atau Setuju/Tidak hanya bisa memakai ulang
     otomatis bila jadwal memakai **Koreksi AI** dan semua soal itu punya
     jawaban rujukan atau pedoman penilaian (lihat bagian 6).

## 5. Saat ujian berlangsung

- **Monitor peserta** dibuka di **Semua jadwal berlangsung**: semua kelas
  yang sedang ujian tampil sekaligus. Di atas tabel ada kartu per jadwal
  (berapa yang mengerjakan, belum mulai, selesai, dan perlu perhatian). Klik
  kartu untuk melihat peserta jadwal itu saja; tombol di kartu dipakai untuk
  **Jeda** dan **Buka sesi** atau **Ganti sesi** (di dalamnya juga ada tutup
  sesi). Saringan **Sesi** bawaan menampilkan peserta sesi yang sedang dibuka
  (ditambah yang sudah mengerjakan); pilih **Semua** untuk melihat semua sesi.
  Pilih satu jadwal di kotak Jadwal untuk melihat jadwal lain yang tidak sedang
  berlangsung.
- Tabel diperbarui otomatis. Tab di atas tabel berisi jumlah sekaligus saringan: Semua,
  **Perlu perhatian** (terblokir, terlalu sering keluar layar, atau sisa
  waktu kurang dari 5 menit), Mengerjakan, Belum mulai, Selesai.
- Cari peserta lewat nama atau nomor ujian, atau saring per jadwal, ruang,
  sesi, jurusan, dan group di atas tabel.
- Peserta terblokir punya tombol **Buka blokir**. Aksi lain ada di tombol
  **⋯** tiap baris: Tambah waktu, Selesaikan, Reset ujian, Reset login.
- Untuk banyak peserta sekaligus, centang barisnya lalu pakai bilah aksi di
  atas tabel. Peserta yang statusnya tidak cocok dilewati dan dilaporkan.
- **Jeda** di kartu jadwal menghentikan waktu semua peserta yang sedang mengerjakan.
- **Kirim pesan** mengirim pesan ke peserta dan menampilkan riwayat pesan.
  Menu **Lainnya** berisi **Reset login semua peserta**.
- **Pelaksanaan > Administrasi** berisi berita acara dan daftar hadir. Satu
  baris adalah satu jadwal di satu ruang dan satu sesi; tanggal ujian hari ini
  terpilih otomatis. Tombol **Cetak** di tiap baris berisi:
  - **Berita acara**: jumlah hadir, nomor peserta tidak hadir, serta jam mulai
    dan selesai diisi dari data ujian. Jam selesai baru terisi setelah semua
    peserta yang hadir mengumpulkan.
  - **Berita acara kosong**: angka dan jam berupa titik-titik, untuk dibawa
    pengawas ke ruang sebelum ujian mulai.
  - **Daftar hadir**: daftar peserta ruang itu dengan kolom tanda tangan.
  Centang beberapa baris lalu pakai **Cetak terpilih** untuk mencetak semuanya
  dalam satu dokumen, satu lembar per baris. Hadir dihitung dari peserta yang
  sudah mulai mengerjakan, termasuk yang kemudian diblokir.
- Bila peserta terputus, jawaban yang sudah tersimpan tetap ada. Peserta bisa
  masuk kembali dengan nomor ujian dan password yang sama.

## 6. Setelah ujian

1. Di menu **Koreksi**, nilai jawaban uraian dan isian manual. Angka merah di menu
   menunjukkan jawaban yang belum dikoreksi.
   - Pilih jadwal (jadwal dengan sisa koreksi ada di atas), lalu pilih cara:
     **Per soal** (satu nomor untuk semua peserta, disarankan supaya
     penilaian konsisten) atau **Per peserta**.
   - Soal, jawaban rujukan, dan pedoman penilaian tampil sekali di atas. Isi nilai 0 sampai 100,
     tekan **Enter**; kursor pindah ke jawaban berikutnya. Tombol 0 / 50 / 100
     langsung menyimpan. Catatan boleh dikosongkan.
   - Tab **Belum dikoreksi / Sudah** dan bilah progres menunjukkan sisa
     pekerjaan. Nilai yang sudah disimpan bisa diubah kapan saja; nilai akhir
     peserta dihitung ulang otomatis.
   - Bila peserta di-reset atau mengulang setelah halaman Koreksi dibuka,
     nilai dari halaman itu ditolak. Muat ulang halaman untuk menilai jawaban
     terbarunya.
   - Guru hanya melihat jadwal yang memakai bank soal miliknya atau mapel
     yang ia koreksi.
   - Bila jadwal memakai Koreksi AI, jawaban yang sudah dinilai AI berlabel
     **AI 75** beserta alasannya. Simpan nilai lain untuk menggantinya; nilai
     guru selalu dipakai dan alasan AI tetap tampil sebagai rujukan. Tab
     **Dinilai AI**, **Perlu dicek** (AI ragu, atau jawaban berisi perintah
     ke penilai, tidak terbaca, atau di luar topik), dan **Gagal AI** muncul
     bila ada isinya. Begitu guru menyimpan nilai, jawaban keluar dari tab
     Perlu dicek; tanda AI tetap tertulis sebagai rujukan.
2. **Koreksi AI** (opsional) menilai jawaban Uraian dan Setuju/Tidak dengan
   model AI, sehingga guru tidak perlu mengoreksi satu per satu.
   - Admin mengatur penyedia di **Setting > Koreksi AI**: format API
     (Anthropic atau Kompatibel OpenAI untuk model lokal seperti Ollama),
     alamat API, model, dan kunci API. **Uji koreksi** mencoba isian tanpa
     menyimpan; **Simpan** dengan Koreksi AI aktif menjalankan uji singkat
     dan menolak menyimpan bila uji gagal. Kunci API disimpan terenkripsi
     (butuh `APP_KEY` di server) dan tidak pernah ditampilkan lagi.
   - Di form jadwal, centang **Koreksi uraian dengan AI**. Keterangan di
     bawahnya menyebut berapa soal yang belum bisa dinilai AI.
   - Soal hanya dinilai AI bila punya **Jawaban rujukan** atau **Pedoman
     penilaian** (diisi di editor soal). Soal tanpa keduanya, dan soal atau
     jawaban bergambar bila **Model bisa membaca gambar** mati, tetap
     dikoreksi guru.
   - Jawaban masuk antrean saat peserta selesai. Untuk jadwal yang sudah
     lewat, buka Koreksi lalu **Koreksi AI > Koreksi dengan AI**. Jawaban
     yang gagal diulang lewat **Koreksi AI > Ulangi yang gagal**.
   - Yang dikirim ke penyedia hanya teks soal, jawaban rujukan, pedoman, dan
     jawaban siswa (serta gambarnya bila diizinkan); nama dan nomor ujian
     tidak ikut. Siswa tidak melihat alasan AI.
   - Bila penyedia menolak kunci API atau model tidak ditemukan, antrean
     berhenti dan banner muncul di Setting dan Koreksi. Perbaiki
     pengaturannya, lalu tekan **Lanjutkan**.
3. Menu **Hasil ujian** berisi ringkasan jadwal (peserta, rata-rata, tertinggi,
   terendah) dan daftar semua peserta terdaftar. Tab **Menunggu koreksi**
   berisi peserta yang sudah mengumpulkan tapi uraiannya belum dinilai
   (berlabel **Menunggu AI** selama masih dinilai Koreksi AI);
   tombol **Koreksi** membuka koreksi peserta itu. **Detail** menampilkan
   jawaban per soal (saring **Salah saja** atau **Ragu**) dan tombol
   **Cetak ▾** tanpa/dengan kunci. Rekap diunduh lewat **Unduh Excel**.
4. Menu **Analisis soal** menampilkan, per bank soal, tingkat kesukaran (p),
   daya beda, dan sebaran pengecoh. Halaman menyebut kapan terakhir dihitung dan berapa
   hasil baru sejak itu; klik **Hitung ulang** untuk memperbarui. Tab
   **Perlu revisi** berisi soal yang terlalu sukar/mudah atau daya bedanya
   rendah; **Buka soal** langsung ke editornya.
5. Menu **Ledger nilai** berisi rekap nilai semua jadwal satu kegiatan, dengan total,
   rata-rata, peringkat, dan rata-rata kelas. "-" berarti belum ikut,
   "Menunggu" berarti belum dikoreksi. **Unduh ▾** berisi Excel dan Cetak.

## 7. Perawatan data

- Backup bank soal: menu **Banksoal**, tombol **Backup**. Hasilnya berkas zip
  berisi manifest dan media. Pulihkan lewat **Restore**.
- Backup sistem: menu **Instansi**, bagian **Backup sistem**. Data master,
  soal, hasil ujian (termasuk riwayat percobaan ulang dan antrean Koreksi AI),
  media soal, dan foto peserta disimpan ke satu berkas zip. Log audit dan token
  ujian tidak ikut.
- Hapus data transaksi: menu **Instansi**, bagian **Hapus data**. Data ujian
  (attempt, jawaban, koreksi, statistik) dihapus, sedangkan data master dan
  bank soal tetap. Ketik `HAPUS DATA` untuk melanjutkan.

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
| Peserta tidak bisa login | Sesi lama masih aktif | **Monitor peserta**, tombol ⋯ di baris peserta, **Reset login** |
| Peserta terblokir padahal merasa tidak pindah aplikasi | Panel notifikasi ditarik, jendela chat mengambang muncul, atau layar terbagi; di Android dan laptop semuanya dihitung keluar layar | Minta peserta menyalakan mode Jangan Ganggu sebelum mulai, lalu **Buka blokir** di **Monitor peserta** |
| Peserta terblokir saat mengetik jawaban di HP | Keyboard yang muncul tidak dihitung keluar layar: browser yang keluar layar penuh atau fokus yang berkedip dalam 2 detik setelah kotak isian disentuh diabaikan. Di iPhone dan iPad, hilang fokus tidak dihitung sama sekali karena di sana hanya mengikuti keyboard. Bila tetap terjadi, log server mencatat jenis (`tersembunyi`, `layar_penuh`, `fokus`) dan browser peserta pada baris "keluar halaman dicatat" | **Buka blokir** di **Monitor peserta**, lalu kirim jenis HP dan browsernya ke pengembang |
| Token ditolak | Token sudah berganti dan lewat masa tenggang, atau dicabut | Buka **Token**, umumkan token yang tampil |
| Nilai esai kosong | Belum dikoreksi | Buka **Koreksi** |
| Cetak tanpa kop | Identitas sekolah kosong | Isi di menu **Instansi** |
