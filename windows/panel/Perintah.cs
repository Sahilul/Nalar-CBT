using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

namespace Nalar.Pengelola
{
    internal sealed class Hasil
    {
        public int Kode;
        public string Keluaran = "";
        public string Galat = "";
        public bool Berhasil { get { return Kode == 0; } }
        public bool AdaSiswa { get { return Kode == 3; } }

        public string Pesan
        {
            get
            {
                string s = Galat.Trim();
                if (s.StartsWith("Gagal: ", StringComparison.Ordinal)) s = s.Substring(7);
                if (s.Length == 0) return "Perintah tidak berhasil (kode " + Kode + ").";
                return char.ToUpper(s[0]) + s.Substring(1);
            }
        }
    }

    internal sealed class Jaringan
    {
        public string ip { get; set; }
        public string nama { get; set; }
        public bool @virtual { get; set; }
        public override string ToString() { return ip + "  (" + nama + ")"; }
    }

    internal sealed class Status
    {
        public string versi { get; set; }
        public string keadaan { get; set; }
        public bool sehat { get; set; }
        public string masalah { get; set; }
        public int port { get; set; }
        public string alamat { get; set; }
        public string alamat_admin { get; set; }
        public string pilihan_alamat { get; set; }
        public List<Jaringan> jaringan { get; set; }
        public string qr { get; set; }
        public int siswa { get; set; }
        public string cadangan_terakhir { get; set; }
        public string folder_cadangan { get; set; }
        public string salinan_cadangan { get; set; }
        public string folder_log { get; set; }
        public bool boleh_tidur { get; set; }
        public long sisa_disk_mb { get; set; }
    }

    internal sealed class VersiBaru
    {
        public bool ada { get; set; }
        public string versi { get; set; }
        public string catatan { get; set; }
    }

    internal static class Perintah
    {
        public static readonly string Folder = AppDomain.CurrentDomain.BaseDirectory;

        public static T Baca<T>(string json) { return new JavaScriptSerializer { MaxJsonLength = 16 << 20 }.Deserialize<T>(json); }

        /// <summary>Menjalankan nalar-pc.exe tanpa jendela.</summary>
        public static Task<Hasil> Jalankan(Action<string> baris, params string[] args)
        {
            return Task.Run(() =>
            {
                var hasil = new Hasil();
                var info = new ProcessStartInfo
                {
                    FileName = Path.Combine(Folder, "nalar-pc.exe"),
                    Arguments = string.Join(" ", Array.ConvertAll(args, Kutip)),
                    UseShellExecute = false,
                    CreateNoWindow = true,
                    RedirectStandardOutput = true,
                    RedirectStandardError = true,
                    StandardOutputEncoding = Encoding.UTF8,
                    StandardErrorEncoding = Encoding.UTF8,
                    WorkingDirectory = Folder,
                };
                var keluar = new StringBuilder();
                var galat = new StringBuilder();
                try
                {
                    using (var p = new Process { StartInfo = info })
                    {
                        p.OutputDataReceived += (s, e) =>
                        {
                            if (e.Data == null) return;
                            keluar.AppendLine(e.Data);
                            baris?.Invoke(e.Data);
                        };
                        p.ErrorDataReceived += (s, e) => { if (e.Data != null) galat.AppendLine(e.Data); };
                        p.Start();
                        p.BeginOutputReadLine();
                        p.BeginErrorReadLine();
                        p.WaitForExit();
                        hasil.Kode = p.ExitCode;
                    }
                }
                catch (Exception e)
                {
                    hasil.Kode = -1;
                    galat.Append("nalar-pc.exe tidak bisa dijalankan. " + e.Message);
                }
                hasil.Keluaran = keluar.ToString();
                hasil.Galat = galat.ToString();
                return hasil;
            });
        }

        // Aturan kutip baris perintah Windows: garis miring terbalik sebelum tanda
        // kutip harus digandakan.
        private static string Kutip(string s)
        {
            if (s.Length > 0 && s.IndexOfAny(new[] { ' ', '\t', '"' }) < 0) return s;
            var b = new StringBuilder("\"");
            int miring = 0;
            foreach (char c in s)
            {
                if (c == '\\') { miring++; continue; }
                if (c == '"') b.Append('\\', miring * 2 + 1); else b.Append('\\', miring);
                miring = 0;
                b.Append(c);
            }
            return b.Append('\\', miring * 2).Append('"').ToString();
        }
    }
}
