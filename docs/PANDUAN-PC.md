# Panduan PC Windows (beta)

Panduan ini untuk sekolah yang ujiannya lewat WiFi atau kabel jaringan di
sekolah. Nalar dipasang di satu PC Windows, lalu siswa membuka alamat PC itu
dari browser HP atau laptop. Internet tidak dibutuhkan saat ujian.

> **Masih beta.** Installer ini diuji otomatis di Windows Server 2022 dan 2025:
> pasang, ujian simulasi, update, pemulihan cadangan, sampai dilepas. Installer
> ini belum dicoba di PC sekolah. Ikuti
> [bagian 4](#4-coba-dulu-sebelum-ujian-sungguhan) sebelum dipakai ujian
> sungguhan, dan laporkan masalah di
> [GitHub](https://github.com/Sahilul/Nalar-CBT/issues).

## 1. Yang disiapkan

- PC dengan Windows 10 versi 1809 atau lebih baru, 64-bit. Windows 7, Windows 8,
  dan Windows 32-bit tidak bisa.
- Akun Windows yang boleh memasang program.
- Sisa disk 5 GB atau lebih.
- WiFi atau kabel jaringan yang sama untuk PC dan siswa. Sambungkan PC ke router
  dengan kabel kalau bisa, karena semua siswa bergantung pada sambungan itu.

Berapa siswa yang sanggup dilayani satu PC belum diukur. Yang biasanya lebih
dulu penuh adalah WiFi, jadi cek batas jumlah perangkat di tiap access point.

## 2. Memasang

1. Unduh [Nalar-CBT-Setup.exe](https://github.com/Sahilul/Nalar-CBT/releases/latest/download/Nalar-CBT-Setup.exe).
2. Jalankan. Windows bisa menampilkan peringatan "Windows protected your PC"
   karena installer ini belum punya tanda tangan digital. Klik **More info**,
   lalu **Run anyway**. Pastikan berkasnya diunduh dari alamat di atas.
3. Ikuti langkahnya sampai selesai. Sebelum memasang, installer menampilkan apa
   saja yang ditambahkan di PC: dua layanan Windows, satu aturan firewall,
   program, folder data, dan ikon Pengelola. Database disiapkan otomatis.
4. **Pengelola Nalar CBT** terbuka. Klik **Buka halaman admin**, lalu isi data
   sekolah dan akun admin.

Nalar menyala sendiri setiap kali PC dihidupkan, walaupun belum ada yang login
ke Windows. Jendela Pengelola boleh ditutup.

## 3. Alamat untuk siswa

Pengelola menampilkan alamat dan QR untuk siswa, misalnya
`http://192.168.1.10`. QR dan alamat yang sama tercetak di kartu ujian.

- **Minta alamat tetap.** Alamat PC bisa berubah setelah router dimatikan.
  Minta pengurus jaringan memesan alamat untuk PC ini di router (DHCP
  reservation) sebelum mencetak kartu ujian.
- **Pilih jaringan yang benar.** PC yang tersambung ke kabel dan WiFi sekaligus
  punya dua alamat. Pilih jaringan yang dipakai siswa di Pengelola, lalu
  nyalakan ulang Nalar.
- **Port 80 sudah dipakai program lain?** Nalar memakai port 8080 dan alamatnya
  menjadi `http://192.168.1.10:8080`. Port bisa diganti lewat **Ganti port**.

## 4. Coba dulu sebelum ujian sungguhan

Lakukan beberapa hari sebelum ujian, dengan PC dan jaringan yang akan dipakai:

1. Buka alamat siswa dari satu HP. Kalau tidak terbuka, lihat
   [bagian 8](#8-kalau-ada-masalah).
2. Buat satu jadwal percobaan dan minta satu kelas mengerjakannya bersamaan.
3. Di tengah percobaan, matikan WiFi satu HP sebentar lalu nyalakan lagi.
   Jawabannya harus tetap ada.
4. Hidupkan ulang PC, lalu pastikan alamat siswa masih sama dan terbuka.
5. Buat cadangan dan salin ke flashdisk.

## 5. Hari ujian

- Colokkan charger bila memakai laptop, dan jangan tutup layarnya.
- Jalankan Windows Update sehari sebelumnya supaya PC tidak meminta dihidupkan
  ulang saat ujian. Nalar mencegah PC tidur sendiri, tetapi tidak bisa menahan
  Windows Update.
- Jangan update, memulihkan, atau mematikan Nalar saat ada siswa yang
  mengerjakan. Pengelola memperingatkan dulu bila itu dilakukan.
- Kalau PC mati mendadak, hidupkan lagi. Jawaban yang sudah tersimpan tetap ada
  dan siswa bisa melanjutkan.

## 6. Cadangan

Nalar mencadangkan data setiap hari saat tidak ada ujian dan menyimpan 14
cadangan terakhir. Semuanya masih di PC yang sama, jadi klik **Atur salinan
kedua** dan pilih folder di flashdisk atau disk lain.

Berkas cadangan berisi data siswa dan password. Simpan di tempat aman.

Untuk pindah ke PC lain, pasang Nalar di PC baru, lalu klik **Pulihkan data**
dan pilih berkas cadangannya. Format cadangannya sama dengan
[perintah `nalar` di VPS](PANDUAN-DEPLOY.md#15-pasang-di-satu-vps-dengan-perintah-nalar).

## 7. Update dan melepas

**Update.** Klik **Cek versi baru** di Pengelola. PC tanpa internet bisa memakai
installer versi baru yang disalin lewat flashdisk, lalu dijalankan seperti
memasang pertama kali. Data dicadangkan dulu. Kalau versi baru tidak bisa
menyala, versi lama dipasang kembali.

**Melepas.** Lewat **Settings > Apps** di Windows. Data disimpan dan terpakai
lagi saat Nalar dipasang ulang, kecuali memilih untuk menghapusnya.

## 8. Kalau ada masalah

| Masalah | Yang diperiksa |
|---|---|
| Halaman terbuka di PC, tetapi tidak di HP | HP memakai WiFi yang sama dan bukan data seluler. WiFi tamu biasanya melarang perangkat saling terhubung (AP isolation), jadi pakai WiFi lain atau minta pengurus jaringan mematikannya. Antivirus selain bawaan Windows bisa punya firewall sendiri, jadi izinkan Nalar CBT di sana |
| Alamat berubah | Minta alamat tetap di router, lihat bagian 3 |
| Pengelola menulis "Nalar mati" | Klik **Nyalakan**. Kalau gagal, alasannya tertulis di bawah status |
| Lupa password admin | Klik **Buat password admin baru** |
| Nalar tidak bisa dipasang | Catatannya ada di `C:\ProgramData\Nalar CBT\log`. Sertakan isinya saat [melapor](https://github.com/Sahilul/Nalar-CBT/issues) |

## 9. Yang berbeda dengan server VPS

- Alamatnya `http`, bukan `https`, jadi password lewat di jaringan sekolah tanpa
  enkripsi. Beri WiFi ujian password sendiri dan jangan buka Nalar di PC ini ke
  internet.
- Koreksi AI dan cek versi baru butuh internet. Bagian lain tidak.
- Database dan Redis hanya bisa dibuka dari PC itu sendiri.
