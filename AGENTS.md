<!-- antislop:start -->
<EXTREMELY_IMPORTANT>
You use antislop (Anti Slop: Rules for AI Coding Agents). It is a filter, not a style guide: it stops generic AI slop in generated UI, copy, and code, without prescribing aesthetics.

For UI, copy, people, mobile layout, code comments, or a pixel clone from a reference, load the matching antislop skill before starting. Each skill is a folder in `.agents/skills/` (read its `SKILL.md`):
- Core filter, always on: `.agents/skills/antislop/SKILL.md`
- UI / visual: `.agents/skills/antislop-ui/SKILL.md`
- Copy & text: `.agents/skills/antislop-copywriting/SKILL.md`
- People: `.agents/skills/antislop-human/SKILL.md`
- Mobile / responsive: `.agents/skills/antislop-layoutmobile/SKILL.md`
- Code comments: `.agents/skills/antislop-code/SKILL.md`
- Pixel clone or measured design spec: `.agents/skills/antislop-pixel/SKILL.md`

Before starting, follow the core's "Two Usage Modes" section: explicit session instruction first, then global preference, then ask. For a resolved mode, announce `antislop active: <mode> (session override).` or `antislop active: <mode> (global preference).` once, using the actual mode and source. Ask only when no mode is resolved.
</EXTREMELY_IMPORTANT>
<!-- antislop:end -->

## Pedoman tampilan admin

Sumber pedoman tampilan halaman admin adalah halaman **Acuan UI** (`/dapur/acuan-ui`, tidak ada di menu, template `internal/web/styleguide*.templ`): palet warna, teks, tombol, tautan, ikon, form, badge & alert, tabel, paginasi, modal, dan daftar pola lama yang diganti. Ikuti kelas yang tertulis di sana. Kalau komponen yang dibutuhkan belum ada, tambahkan dulu ke Acuan UI, baru pakai di halaman lain.

Folder `Desain UI/` berisi mockup lama. Bila berbeda dengan Acuan UI, yang dipakai adalah Acuan UI.

Utamakan modal (popup) daripada halaman terpisah. Kalau isi sebuah halaman bisa muat di modal (form tambah/ubah yang pendek, import, konfirmasi, pilih peserta, detail ringkas), buka sebagai modal di halaman asalnya memakai komponen modal di Acuan UI (CreateDialog, ImportDialog, pola `imp`). Halaman terpisah hanya untuk isi yang memang besar: editor soal, form panjang dengan banyak bagian, atau tampilan yang perlu alamat sendiri (cetak, laporan).

Satu aksi dengan beberapa varian (misalnya Cetak naskah tanpa/dengan kunci) cukup satu tombol yang memunculkan menu pilihan (`details.menu`), bukan tombol berderet.
