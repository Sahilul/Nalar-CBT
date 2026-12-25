using System;
using System.Drawing;
using System.Windows.Forms;

namespace Nalar.Pengelola
{
    /// <summary>Warna dari palet Acuan UI (internal/web/theme.go).</summary>
    internal static class Warna
    {
        public static readonly Color Tinta = ColorTranslator.FromHtml("#2140b5");
        public static readonly Color TintaTua = ColorTranslator.FromHtml("#16309a");
        public static readonly Color Tipis = ColorTranslator.FromHtml("#eaeffd");
        public static readonly Color Garis = ColorTranslator.FromHtml("#b7c4f2");
        public static readonly Color Kotak = ColorTranslator.FromHtml("#8493d2");
        public static readonly Color Pensil = ColorTranslator.FromHtml("#1c1d22");
        public static readonly Color Abu = ColorTranslator.FromHtml("#565b6b");
        public static readonly Color Kuning = ColorTranslator.FromHtml("#ffdf3d");
        public static readonly Color KuningTipis = ColorTranslator.FromHtml("#fff6c9");
        public static readonly Color Merah = ColorTranslator.FromHtml("#c4221a");
        public static readonly Color MerahTipis = ColorTranslator.FromHtml("#fdecea");
    }

    internal static class Buat
    {
        public static Label Teks(string isi, float ukuran = 10f, FontStyle gaya = FontStyle.Regular, Color? warna = null)
        {
            return new Label
            {
                Text = isi,
                AutoSize = true,
                UseMnemonic = false,
                Font = new Font("Segoe UI", ukuran, gaya),
                ForeColor = warna ?? Warna.Pensil,
                Margin = new Padding(0, 0, 0, 4),
            };
        }

        public static Button Tombol(string isi, EventHandler klik, bool utama = false)
        {
            var b = new Button
            {
                Text = isi,
                AutoSize = true,
                AutoSizeMode = AutoSizeMode.GrowAndShrink,
                FlatStyle = FlatStyle.Flat,
                Padding = new Padding(10, 5, 10, 5),
                Margin = new Padding(0, 0, 8, 8),
                Font = new Font("Segoe UI", 10f, FontStyle.Bold),
                Cursor = Cursors.Hand,
                BackColor = utama ? Warna.Tinta : Color.White,
                ForeColor = utama ? Color.White : Warna.Tinta,
            };
            b.FlatAppearance.BorderColor = utama ? Warna.Tinta : Warna.Kotak;
            b.FlatAppearance.MouseOverBackColor = utama ? Warna.TintaTua : Warna.Tipis;
            b.Click += klik;
            return b;
        }

        /// <summary>Jarak kiri bawaan teks Label, dipakai supaya kontrol lain rata dengannya.</summary>
        public const int TepiTeks = 3;

        // Tidak melipat: tinggi baris yang melipat dihitung sebelum lebarnya
        // diketahui dan menyisakan ruang kosong. Lebar minimum jendela cukup.
        public static FlowLayoutPanel Baris(params Control[] isi)
        {
            var p = new FlowLayoutPanel { AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink, WrapContents = false, Margin = new Padding(TepiTeks, 0, 0, 0) };
            p.Controls.AddRange(isi);
            return p;
        }

        public static TableLayoutPanel Kolom(params Control[] isi)
        {
            var p = new TableLayoutPanel { AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink, ColumnCount = 1, Margin = Padding.Empty, Dock = DockStyle.Fill };
            p.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            foreach (var c in isi)
            {
                p.RowStyles.Add(new RowStyle(SizeType.AutoSize));
                p.Controls.Add(c);
            }
            return p;
        }

        /// <summary>Judul bagian dengan garis di atasnya, seperti sec-title di web.</summary>
        public static TableLayoutPanel Bagian(string judul, params Control[] isi)
        {
            var p = Kolom();
            p.Padding = new Padding(0, 12, 0, 6);
            p.Paint += (s, e) => { using (var pena = new Pen(Warna.Garis)) e.Graphics.DrawLine(pena, TepiTeks, 0, p.Width, 0); };
            p.Controls.Add(Teks(judul, 12f, FontStyle.Bold));
            foreach (var c in isi) p.Controls.Add(c);
            return p;
        }
    }
}
