<div align="center">

<img src="docs/gambar/logo.svg" width="88" alt="Logo Nalar CBT">

# Nalar CBT

Aplikasi ujian berbasis komputer untuk sekolah, dipasang di server sendiri.<br>
Siswa mengerjakan lewat browser HP atau laptop, pengawas memantau langsung.

[![CI](https://github.com/Sahilul/Nalar-CBT/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Sahilul/Nalar-CBT/actions/workflows/ci.yml)
[![Rilis](https://github.com/Sahilul/Nalar-CBT/actions/workflows/rilis.yml/badge.svg)](https://github.com/Sahilul/Nalar-CBT/actions/workflows/rilis.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Sahilul/Nalar-CBT?label=Go)](go.mod)
[![Lisensi](https://img.shields.io/github/license/Sahilul/Nalar-CBT?label=Lisensi)](LICENSE)

[Pasang](#pasang) · [Fitur](#fitur) · [Panduan pengguna](docs/PANDUAN-PENGGUNA.md) · [Panduan server](docs/PANDUAN-DEPLOY.md) · [Laporkan bug](https://github.com/Sahilul/Nalar-CBT/issues)

<img src="docs/gambar/sampul.png" alt="Halaman Monitor peserta di laptop dan layar ujian siswa di HP">

</div>

## Fitur

**Soal dan jadwal**

- 15 tipe soal, dari pilihan ganda, uraian, dan menjodohkan sampai listening, matriks, dan label gambar.
- Guru mengisi soal di aplikasi atau di Word memakai templat yang bisa diunduh. Soal yang salah format ditunjukkan letaknya sebelum disimpan.
- Peserta diimpor dari Excel dan dibagi ke ruang dan sesi. Kartu ujian, daftar hadir, dan berita acara dicetak dari aplikasi.

**Saat ujian**

- Jawaban tersimpan otomatis. Saat internet putus siswa tetap bisa mengerjakan, dan jawabannya dikirim setelah tersambung lagi.
- Pengawas melihat status setiap siswa, lalu bisa menambah waktu, menjeda, membuka blokir, atau mengirim pesan.
- Keluar dari layar ujian dicatat dan bisa memblokir siswa. Token masuk, wajib layar penuh, dan pembatasan perangkat diatur sesuai kebutuhan sekolah.

**Setelah ujian**

- Uraian dikoreksi guru, atau dinilai AI dari penyedia pilihan sekolah. Nilai dari guru selalu yang dipakai.
- Siswa di bawah KKM bisa langsung mengulang dengan urutan soal yang diacak lagi.
- Hasil, ledger nilai, dan analisis butir soal tersedia di aplikasi. Hasil dan ledger bisa diunduh ke Excel.

## Tampilan

| Siswa di HP | Bank soal |
|---|---|
| <img src="docs/gambar/siswa.png" alt="Daftar jadwal dan layar mengerjakan soal di HP"> | <img src="docs/gambar/soal.png" alt="Editor soal pilihan ganda dengan daftar nomor"> |
| **Koreksi uraian** | **Hasil ujian** |
| <img src="docs/gambar/koreksi.png" alt="Halaman koreksi jawaban uraian per soal"> | <img src="docs/gambar/hasil.png" alt="Ringkasan nilai dan daftar hasil peserta"> |

Nama sekolah dan siswa pada gambar adalah data contoh.

## Pasang

Siapkan VPS Linux yang belum berisi situs lain, disarankan Ubuntu 24.04, lalu tempel di terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/Sahilul/Nalar-CBT/main/installer/pasang.sh | sudo bash
```

Setelah selesai, buka alamat yang ditampilkan dan isi **Setup awal**. Siswa masuk di `/`, sedangkan admin, guru, dan operator masuk di `/dapur`.

Pasang domain dengan `nalar domain` sebelum dipakai ujian sungguhan, supaya password terkirim lewat HTTPS.

### PC Windows (beta)

Untuk ujian lewat WiFi atau kabel jaringan sekolah tanpa internet, Nalar bisa dipasang di satu PC Windows 10 atau lebih baru. Unduh [Nalar-CBT-Setup.exe](https://github.com/Sahilul/Nalar-CBT/releases/latest/download/Nalar-CBT-Setup.exe) dan ikuti [panduan PC Windows](docs/PANDUAN-PC.md). Installer ini belum dicoba di PC sekolah, jadi coba dulu sebelum dipakai ujian sungguhan.

### Ukuran server

Pemasang butuh minimal memori 1 GB dan sisa disk 3 GB, di prosesor x86-64 atau ARM64. Angka di bawah berasal dari uji di server AWS dengan siswa simulasi. Tiap siswa mendapat 50 soal dan menjawab satu soal per 10 detik, lalu semuanya mengumpulkan dalam satu menit. Pada uji 10.000 siswa, yang mengerjakan bersamaan paling banyak sekitar 8.000.

| Jumlah siswa | Server AWS | Hasil uji |
|---|---|---|
| 2.000 | t3.micro: 1 vCPU, 1 GB, swap 2 GB | Semua jawaban tersimpan. CPU sempat penuh saat login |
| 5.000 | t3.small: 2 vCPU, 2 GB | Semua jawaban tersimpan. CPU penuh saat login dan mengumpulkan |
| 10.000 | c5.2xlarge: 8 vCPU, 16 GB | Semua jawaban tersimpan. CPU tertinggi 56% |

Server dengan memori 1 GB perlu swap: pada uji 2.000 siswa, sekitar 500 MB swap terpakai. Di server dengan memori di bawah 2 GB, pemasang membuat swap 2 GB bila belum ada swap yang aktif, jadi siapkan sisa disk sekitar 5 GB. Bila disknya kurang atau penyedia VPS tidak mengizinkan swap, pemasang menampilkan peringatan dan Nalar tetap dipasang tanpa swap.

Di server 1 atau 2 vCPU, Nalar memproses sekitar 5 login per detik dan siswa lainnya menunggu giliran. Pada uji 2.000 siswa, semuanya membuka halaman dalam satu menit dan siswa terakhir menunggu sekitar 5,5 menit. Untuk 5.000 siswa, sediakan sekitar 17 menit sampai semuanya masuk.

### Mengelola server

Ketik `nalar` untuk membuka menu, atau jalankan perintahnya langsung:

| Perintah | Kegunaan |
|---|---|
| `nalar status` | alamat, versi, dan beban server |
| `nalar update` | membuat cadangan, lalu memasang versi terbaru |
| `nalar cadangkan` | menyimpan database, media, dan kunci server dalam satu berkas |
| `nalar password` | membuat password admin baru |

Daftar lengkapnya ada di [panduan server](docs/PANDUAN-DEPLOY.md#15-pasang-di-satu-vps-dengan-perintah-nalar). Nalar juga bisa dipasang lewat [Dokploy](docs/PANDUAN-DEPLOY.md#16-deploy-ke-dokploy) atau [Kubernetes](docs/PANDUAN-DEPLOY.md#14-deployment-kubernetes-helm).

## Dokumentasi

| Dokumen | Untuk siapa |
|---|---|
| [Panduan pengguna](docs/PANDUAN-PENGGUNA.md) | admin, operator, dan guru |
| [Panduan server](docs/PANDUAN-DEPLOY.md) | yang memasang dan merawat server |
| [Panduan PC Windows](docs/PANDUAN-PC.md) | yang memasang Nalar di PC sekolah |
| [Menu, izin, dan API](docs/DOKUMENTASI-FRONTEND.md) | pengembang |
| [Ikut mengembangkan](CONTRIBUTING.md) | pengembang |

## Teknologi

Go dan Fiber, PostgreSQL, Redis, templ, dan Tailwind CSS. Layar siswa memakai JavaScript tanpa framework. Berkas media disimpan di folder server atau di penyimpanan S3.

## Lisensi

Hak cipta © 2026 Sahilul. Nalar CBT dirilis dengan [GNU Affero General Public License v3.0](LICENSE).

Sekolah dan siapa pun boleh memasang, memakai, dan mengubahnya. Bila versi yang sudah diubah dibagikan atau dijalankan sebagai situs untuk orang lain, kode sumber perubahannya wajib dibuka kepada penggunanya dengan lisensi yang sama.

Pustaka dan huruf di `internal/web/static/vendor` memakai lisensinya masing-masing, yang disertakan di folder itu.
