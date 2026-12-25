using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using System.Windows.Forms;

namespace Nalar.Pengelola
{
    internal sealed class Utama : Form
    {
        private static readonly CultureInfo Id = new CultureInfo("id-ID");

        private readonly Label keadaan = Buat.Teks("Memeriksa…", 14f, FontStyle.Bold);
        private readonly Label rincian = Buat.Teks("", 10f, FontStyle.Regular, Warna.Abu);
        private readonly Panel lampu = new Panel { Width = 12, Margin = new Padding(0, 0, 12, 0), Dock = DockStyle.Fill, BackColor = Warna.Kotak };
        private readonly TextBox alamat = new TextBox
        {
            ReadOnly = true, BorderStyle = BorderStyle.None, BackColor = Color.White, ForeColor = Warna.Tinta,
            Font = new Font("Consolas", 20f, FontStyle.Bold), Dock = DockStyle.Fill, Margin = new Padding(0, 4, 0, 8),
            AccessibleName = "Alamat untuk siswa",
        };
        private readonly PictureBox qr = new PictureBox { SizeMode = PictureBoxSizeMode.Zoom, Size = new Size(170, 170), Margin = new Padding(16, 0, 0, 0), AccessibleName = "QR alamat untuk siswa" };
        private readonly ComboBox jaringan = new ComboBox { DropDownStyle = ComboBoxStyle.DropDownList, Width = 330, Margin = new Padding(0, 0, 0, 8), AccessibleName = "Jaringan yang dipakai siswa" };
        private readonly Label judulJaringan = Buat.Teks("PC ini tersambung ke beberapa jaringan. Pilih yang dipakai siswa:", 10f, FontStyle.Regular, Warna.Abu);
        private readonly Label cadangan = Buat.Teks("");
        private readonly Label salinan = Buat.Teks("", 10f, FontStyle.Regular, Warna.Abu);
        private readonly CheckBox tidur = new CheckBox { Text = "Cegah PC tidur sendiri selama Nalar menyala", AutoSize = true, Margin = new Padding(0, 0, 0, 8) };
        private readonly Label versi = Buat.Teks("", 10f, FontStyle.Regular, Warna.Abu);
        private readonly Button daya, ulang, admin, salinAlamat;
        private readonly Label sibuk = Buat.Teks("", 10f);
        private readonly Panel latarSibuk = new Panel { Dock = DockStyle.Bottom, Height = 40, BackColor = Warna.KuningTipis, Visible = false };
        private readonly Timer jam = new Timer { Interval = 5000 };
        private readonly TableLayoutPanel isi;

        private Status st;
        private bool memuat, bekerja, mengisi;

        public Utama()
        {
            Text = "Pengelola Nalar CBT";
            BackColor = Color.White;
            ForeColor = Warna.Pensil;
            Font = new Font("Segoe UI", 10f);
            AutoScaleDimensions = new SizeF(96f, 96f);
            AutoScaleMode = AutoScaleMode.Dpi;
            StartPosition = FormStartPosition.CenterScreen;
            MinimumSize = new Size(620, 520);
            ClientSize = new Size(740, 690);
            using (var s = typeof(Utama).Assembly.GetManifestResourceStream("nalar.ico"))
                if (s != null) Icon = new Icon(s);

            admin = Buat.Tombol("Buka halaman admin", (s, e) => Buka(st?.alamat_admin), true);
            daya = Buat.Tombol("Matikan", async (s, e) => await GantiDaya());
            ulang = Buat.Tombol("Nyalakan ulang", async (s, e) => await Ulangi());
            salinAlamat = Buat.Tombol("Salin alamat", (s, e) => SalinTeks(alamat.Text, salinAlamat));

            var kepala = new TableLayoutPanel { AutoSize = true, ColumnCount = 2, Dock = DockStyle.Fill, Margin = new Padding(0, 0, 0, 14) };
            kepala.ColumnStyles.Add(new ColumnStyle(SizeType.AutoSize));
            kepala.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            kepala.Controls.Add(lampu, 0, 0);
            kepala.Controls.Add(Buat.Kolom(keadaan, rincian, Buat.Baris(admin, daya, ulang)), 1, 0);

            var untukSiswa = new TableLayoutPanel { AutoSize = true, ColumnCount = 2, Dock = DockStyle.Fill, Margin = Padding.Empty };
            untukSiswa.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            untukSiswa.ColumnStyles.Add(new ColumnStyle(SizeType.AutoSize));
            untukSiswa.Controls.Add(Buat.Kolom(
                alamat,
                Buat.Teks("Siswa mengetik alamat ini di browser atau memindai QR. HP dan laptop siswa harus tersambung ke WiFi atau kabel jaringan yang sama dengan PC ini."),
                judulJaringan, jaringan,
                Buat.Baris(salinAlamat, Buat.Tombol("Ganti port", async (s, e) => await GantiPort()))), 0, 0);
            untukSiswa.Controls.Add(qr, 1, 0);

            isi = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, AutoScroll = true, Padding = new Padding(24, 20, 24, 12) };
            isi.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            isi.Controls.Add(kepala);
            isi.Controls.Add(Buat.Bagian("Alamat untuk siswa", untukSiswa));
            isi.Controls.Add(Buat.Bagian("Cadangan data", cadangan, salinan, Buat.Baris(
                Buat.Tombol("Cadangkan sekarang", async (s, e) => await Cadangkan()),
                Buat.Tombol("Pulihkan data", async (s, e) => await Pulihkan()),
                Buat.Tombol("Buka folder", (s, e) => Buka(st?.folder_cadangan)),
                Buat.Tombol("Atur salinan kedua", async (s, e) => await AturSalinan()))));
            isi.Controls.Add(Buat.Bagian("Lainnya", tidur, Buat.Baris(
                Buat.Tombol("Buat password admin baru", async (s, e) => await PasswordBaru()),
                Buat.Tombol("Cek versi baru", async (s, e) => await CekVersi()),
                Buat.Tombol("Buka catatan galat", (s, e) => Buka(st?.folder_log))), versi));

            sibuk.Dock = DockStyle.Fill;
            sibuk.AutoSize = false;
            sibuk.TextAlign = ContentAlignment.MiddleLeft;
            sibuk.Padding = new Padding(24, 0, 24, 0);
            latarSibuk.Controls.Add(sibuk);
            Controls.Add(isi);
            Controls.Add(latarSibuk);
            AturLebarTeks();
            Resize += (s, e) => AturLebarTeks();

            tidur.CheckedChanged += async (s, e) => { if (!mengisi) await Atur("boleh-tidur", tidur.Checked ? "false" : "true"); };
            jaringan.SelectedIndexChanged += async (s, e) =>
            {
                if (!mengisi && jaringan.SelectedItem is Jaringan j) await Atur("alamat", j.ip);
            };
            jam.Tick += async (s, e) => { if (WindowState != FormWindowState.Minimized) await Muat(); };
            Shown += async (s, e) => { await Muat(); jam.Start(); };
            FormClosing += (s, e) =>
            {
                if (bekerja && e.CloseReason == CloseReason.UserClosing)
                {
                    e.Cancel = true;
                    Pesan("Tunggu sampai pekerjaan ini selesai.", MessageBoxIcon.Information);
                }
            };
        }

        // Label AutoSize baru melipat teks bila punya lebar maksimum.
        private void AturLebarTeks()
        {
            int lebar = Math.Max(240, isi.ClientSize.Width - isi.Padding.Horizontal - SystemInformation.VerticalScrollBarWidth);
            void Lipat(Control induk, int maks)
            {
                foreach (Control c in induk.Controls)
                {
                    if (c is Label l && l != sibuk) l.MaximumSize = new Size(maks, 0);
                    else if (c.Controls.Count > 0) Lipat(c, c.Controls.Contains(alamat) ? maks - qr.Width - qr.Margin.Horizontal : maks);
                }
            }
            Lipat(isi, lebar);
        }

        private async Task Muat()
        {
            if (memuat || bekerja) return;
            memuat = true;
            try
            {
                var h = await Perintah.Jalankan(null, "status");
                if (bekerja || IsDisposed) return;
                if (!h.Berhasil) { Tampilkan(null, h.Pesan); return; }
                Tampilkan(Perintah.Baca<Status>(h.Keluaran), null);
            }
            catch (Exception e) { Tampilkan(null, e.Message); }
            finally { memuat = false; }
        }

        private void Tampilkan(Status baru, string galat)
        {
            st = baru ?? st;
            string masalah = galat ?? baru?.masalah;
            bool jalan = baru != null && baru.keadaan == "menyala";
            if (galat != null) Keadaan("Keadaan tidak terbaca", galat, Warna.Merah);
            else if (baru.sehat) Keadaan("Nalar menyala", baru.siswa > 0 ? baru.siswa.ToString("N0", Id) + " siswa sedang mengerjakan ujian." : "Tidak ada siswa yang sedang mengerjakan ujian.", Warna.Tinta);
            else if (jalan || baru.keadaan == "beralih") Keadaan("Nalar sedang disiapkan", string.IsNullOrEmpty(masalah) ? "Tunggu sebentar." : masalah, Warna.Kuning);
            else if (baru.keadaan == "belum-terpasang") Keadaan("Nalar belum terpasang", "Jalankan lagi installer Nalar CBT.", Warna.Merah);
            else Keadaan("Nalar mati", string.IsNullOrEmpty(masalah) ? "Siswa dan guru tidak bisa membuka Nalar." : masalah, Warna.Merah);

            daya.Text = jalan ? "Matikan" : "Nyalakan";
            daya.Enabled = baru != null && baru.keadaan != "beralih";
            ulang.Enabled = jalan;
            admin.Enabled = baru != null && baru.sehat;
            if (baru == null) return;

            mengisi = true;
            alamat.Text = string.IsNullOrEmpty(baru.alamat) ? "Belum tersambung ke jaringan" : baru.alamat;
            salinAlamat.Enabled = !string.IsNullOrEmpty(baru.alamat);
            var lama = qr.Image;
            qr.Image = string.IsNullOrEmpty(baru.qr) ? null : Image.FromStream(new MemoryStream(Convert.FromBase64String(baru.qr)));
            lama?.Dispose();

            var daftar = (baru.jaringan ?? new List<Jaringan>()).ToArray();
            var pilihan = daftar.FirstOrDefault(j => baru.alamat != null && new Uri(baru.alamat).Host == j.ip);
            bool banyak = daftar.Count(j => !j.@virtual) > 1 || (pilihan != null && pilihan.@virtual);
            judulJaringan.Visible = jaringan.Visible = banyak;
            if (!jaringan.DroppedDown && !jaringan.Items.Cast<Jaringan>().Select(j => j.ToString()).SequenceEqual(daftar.Select(j => j.ToString())))
            {
                jaringan.Items.Clear();
                jaringan.Items.AddRange(daftar.Cast<object>().ToArray());
            }
            if (!jaringan.DroppedDown) jaringan.SelectedItem = jaringan.Items.Cast<Jaringan>().FirstOrDefault(j => pilihan != null && j.ip == pilihan.ip);

            cadangan.Text = DateTime.TryParse(baru.cadangan_terakhir, CultureInfo.InvariantCulture, DateTimeStyles.None, out var kapan)
                ? "Terakhir " + kapan.ToString("d MMMM yyyy, HH.mm", Id) + ". Nalar mencadangkan sendiri setiap hari saat tidak ada ujian."
                : "Belum ada cadangan. Nalar mencadangkan sendiri setiap hari saat tidak ada ujian.";
            salinan.Text = string.IsNullOrEmpty(baru.salinan_cadangan)
                ? "Semua cadangan masih di PC ini. Atur salinan kedua ke flashdisk supaya data selamat bila PC rusak."
                : "Salinan kedua: " + baru.salinan_cadangan;
            tidur.Checked = !baru.boleh_tidur;
            versi.Text = "Versi " + baru.versi + ". Sisa disk " + (baru.sisa_disk_mb / 1024.0).ToString("N0", Id) + " GB.";
            mengisi = false;
        }

        private void Keadaan(string judul, string isiTeks, Color warna)
        {
            keadaan.Text = judul;
            rincian.Text = isiTeks;
            lampu.BackColor = warna;
        }

        /// <summary>Menjalankan perintah sambil menampilkan keterangan di bawah jendela.</summary>
        private async Task<Hasil> Kerjakan(string keterangan, params string[] args)
        {
            bekerja = true;
            isi.Enabled = false;
            sibuk.Text = keterangan;
            latarSibuk.Visible = true;
            UseWaitCursor = true;
            try
            {
                return await Perintah.Jalankan(b => BeginInvoke(new Action(() =>
                {
                    if (b.StartsWith("Mengunduh", StringComparison.Ordinal)) sibuk.Text = b;
                })), args);
            }
            finally
            {
                bekerja = false;
                isi.Enabled = true;
                latarSibuk.Visible = false;
                UseWaitCursor = false;
            }
        }

        /// <summary>Seperti Kerjakan, tetapi bertanya dulu bila ada siswa yang sedang ujian.</summary>
        private async Task<Hasil> KerjakanAman(string keterangan, params string[] args)
        {
            var h = await Kerjakan(keterangan, args);
            if (!h.AdaSiswa) return h;
            if (!Tanya(h.Pesan + ".\n\nBila dilanjutkan, layar ujian siswa terputus sebentar. Jawaban yang sudah tersimpan tetap aman. Tetap lanjutkan?")) return null;
            return await Kerjakan(keterangan, args.Concat(new[] { "--paksa" }).ToArray());
        }

        private async Task Selesai(Hasil h, string berhasil = null)
        {
            if (h != null && !h.Berhasil) Pesan(h.Pesan, MessageBoxIcon.Error);
            else if (h != null && berhasil != null) Pesan(berhasil, MessageBoxIcon.Information);
            await Muat();
        }

        private async Task GantiDaya()
        {
            if (st != null && st.keadaan == "menyala")
            {
                if (!Tanya("Matikan Nalar? Siswa dan guru tidak bisa membukanya sampai dinyalakan lagi. Nalar juga menyala sendiri saat PC dihidupkan ulang.")) return;
                await Selesai(await KerjakanAman("Mematikan Nalar…", "berhenti"));
            }
            else await Selesai(await Kerjakan("Menyalakan Nalar…", "mulai"));
        }

        private async Task Ulangi() { await Selesai(await KerjakanAman("Menyalakan ulang Nalar…", "restart")); }

        private async Task Atur(string nama, string nilai)
        {
            var h = await Kerjakan("Menyimpan…", "atur", nama, nilai);
            if (h.Berhasil && st != null && st.keadaan == "menyala")
                Pesan("Tersimpan. Berlaku setelah Nalar dinyalakan ulang.", MessageBoxIcon.Information);
            await Selesai(h);
        }

        private async Task GantiPort()
        {
            string s = Isian.Tanya(this, "Ganti port", "Port situs, 80 bila ingin siswa cukup mengetik alamat IP:", st?.port.ToString());
            if (s == null) return;
            await Selesai(await KerjakanAman("Memindahkan Nalar ke port " + s + "…", "port", s.Trim()), "Port sudah diganti. Beri tahu siswa alamat yang baru.");
        }

        private async Task Cadangkan()
        {
            var h = await Kerjakan("Membuat cadangan…", "cadangkan");
            await Selesai(h, "Cadangan tersimpan di:\n" + h.Keluaran.Trim() + "\n\nBerkas ini berisi data siswa dan password, jadi simpan di tempat aman.");
        }

        private async Task Pulihkan()
        {
            string berkas;
            using (var d = new OpenFileDialog { Title = "Pilih cadangan Nalar", Filter = "Cadangan Nalar (*.tar)|*.tar", InitialDirectory = st?.folder_cadangan })
            {
                if (d.ShowDialog(this) != DialogResult.OK) return;
                berkas = d.FileName;
            }
            if (!Tanya("Semua data sekarang diganti dengan isi " + Path.GetFileName(berkas) + ". Data sekarang dicadangkan lebih dulu. Lanjutkan?")) return;
            await Selesai(await KerjakanAman("Memulihkan data, jangan matikan PC…", "pulihkan", berkas), "Data sudah dipulihkan. Semua orang perlu login lagi.");
        }

        private async Task AturSalinan()
        {
            string folder;
            using (var d = new FolderBrowserDialog { Description = "Pilih folder untuk salinan cadangan harian, sebaiknya di flashdisk atau disk lain.", SelectedPath = st?.salinan_cadangan ?? "" })
            {
                if (d.ShowDialog(this) != DialogResult.OK) return;
                folder = d.SelectedPath;
            }
            await Selesai(await Kerjakan("Menyimpan…", "atur", "salinan-cadangan", folder), "Cadangan harian berikutnya ikut disalin ke " + folder + ".");
        }

        private async Task PasswordBaru()
        {
            if (!Tanya("Buat password baru untuk akun admin? Password lamanya tidak berlaku lagi.")) return;
            var h = await Kerjakan("Membuat password baru…", "password");
            if (!h.Berhasil) { await Selesai(h); return; }
            var isiBaru = Perintah.Baca<Dictionary<string, string>>(h.Keluaran);
            Isian.Tampilkan(this, "Password admin baru", "Username " + isiBaru["pengguna"] + ", password:", isiBaru["password"], "Ganti lagi setelah login, lewat menu Profil.");
        }

        private async Task CekVersi()
        {
            var h = await Kerjakan("Mencari versi baru…", "cek-update");
            if (!h.Berhasil) { await Selesai(h); return; }
            var baru = Perintah.Baca<VersiBaru>(h.Keluaran);
            if (!baru.ada) { Pesan("Nalar di PC ini sudah versi terbaru.", MessageBoxIcon.Information); return; }
            if (!Tanya("Versi " + baru.versi + " tersedia. Data dicadangkan dulu, lalu Nalar terputus beberapa menit. Pasang sekarang?")) return;
            h = await Kerjakan("Mengunduh…", "unduh-update");
            if (!h.Berhasil) { await Selesai(h); return; }
            string setup = h.Keluaran.Split(new[] { '\r', '\n' }, StringSplitOptions.RemoveEmptyEntries).Last();
            try { Process.Start(new ProcessStartInfo(setup, "/SILENT /NORESTART /BUKAPANEL") { UseShellExecute = true }); }
            catch (Exception e) { Pesan("Installer tidak bisa dibuka. " + e.Message, MessageBoxIcon.Error); return; }
            Close();
        }

        private void Buka(string tujuan)
        {
            if (string.IsNullOrEmpty(tujuan)) return;
            // Lewat explorer.exe supaya browser tidak ikut berjalan sebagai admin.
            try { Process.Start("explorer.exe", "\"" + tujuan + "\""); }
            catch (Exception e) { Pesan(e.Message, MessageBoxIcon.Error); }
        }

        internal static async void SalinTeks(string teks, Button tombol)
        {
            string semula = tombol.Text;
            try { Clipboard.SetText(teks); tombol.Text = "Tersalin"; }
            catch (Exception) { tombol.Text = "Tidak bisa disalin"; }
            await Task.Delay(1800);
            if (!tombol.IsDisposed) tombol.Text = semula;
        }

        private void Pesan(string teks, MessageBoxIcon ikon) { MessageBox.Show(this, teks, "Nalar CBT", MessageBoxButtons.OK, ikon); }

        private bool Tanya(string teks)
        {
            return MessageBox.Show(this, teks, "Nalar CBT", MessageBoxButtons.YesNo, MessageBoxIcon.Warning, MessageBoxDefaultButton.Button2) == DialogResult.Yes;
        }
    }

    /// <summary>Dialog kecil dengan satu kotak teks.</summary>
    internal static class Isian
    {
        public static string Tanya(IWin32Window induk, string judul, string label, string awal)
        {
            using (var f = Buatkan(judul, label, awal, false, null, out var kotak))
                return f.ShowDialog(induk) == DialogResult.OK ? kotak.Text : null;
        }

        public static void Tampilkan(IWin32Window induk, string judul, string label, string isi, string catatan)
        {
            using (var f = Buatkan(judul, label, isi, true, catatan, out _)) f.ShowDialog(induk);
        }

        private static Form Buatkan(string judul, string label, string isi, bool baca, string catatan, out TextBox kotak)
        {
            var f = new Form
            {
                Text = judul, BackColor = Color.White, Font = new Font("Segoe UI", 10f), FormBorderStyle = FormBorderStyle.FixedDialog,
                AutoScaleDimensions = new SizeF(96f, 96f), AutoScaleMode = AutoScaleMode.Dpi, StartPosition = FormStartPosition.CenterParent,
                MinimizeBox = false, MaximizeBox = false, ShowInTaskbar = false, AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink, Padding = new Padding(20),
            };
            var teks = Buat.Teks(label);
            teks.MaximumSize = new Size(380, 0);
            var k = kotak = new TextBox { Text = isi, ReadOnly = baca, Width = 380, Font = new Font("Consolas", 13f), Margin = new Padding(0, 4, 0, 14), AccessibleName = label };
            var ok = Buat.Tombol(baca ? "Tutup" : "Simpan", (s, e) => { f.DialogResult = DialogResult.OK; }, true);
            var dua = baca ? null : Buat.Tombol("Batal", (s, e) => { f.DialogResult = DialogResult.Cancel; });
            if (baca) { Button b = null; b = Buat.Tombol("Salin", (s, e) => Utama.SalinTeks(k.Text, b)); dua = b; }
            var kolom = Buat.Kolom(teks, k);
            if (catatan != null)
            {
                var c = Buat.Teks(catatan, 10f, FontStyle.Regular, Warna.Abu);
                c.MaximumSize = new Size(380, 0);
                c.Margin = new Padding(0, 0, 0, 12);
                kolom.Controls.Add(c);
            }
            kolom.Controls.Add(Buat.Baris(ok, dua));
            f.Controls.Add(kolom);
            f.AcceptButton = ok;
            if (!baca) f.CancelButton = dua; else f.CancelButton = ok;
            return f;
        }
    }
}
