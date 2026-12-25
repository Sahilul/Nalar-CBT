# Menguji installer di Windows sungguhan (runner GitHub): pasang, ujian dengan
# proses dimatikan paksa, cadangan, update, update yang gagal, lepas, pasang
# ulang. Folder $Setup berisi baru/, lebih-baru/, dan rusak/.
param([string]$Setup, [string]$Alat, [string]$Gambar)
$ErrorActionPreference = 'Stop'
$program = "$env:ProgramFiles\Nalar CBT"
$data = "$env:ProgramData\Nalar CBT"
$nalar = "$program\nalar-pc.exe"
$ringkas = [System.Collections.Generic.List[string]]::new()

function Pasang([string]$varian, [int[]]$boleh = @(0), [string[]]$tambahan = @()) {
  $jam = [Diagnostics.Stopwatch]::StartNew()
  $p = Start-Process "$Setup\$varian\Nalar-CBT-Setup.exe" -ArgumentList (@('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/LOG=$PWD\setup-$varian.log") + $tambahan) -Wait -PassThru
  if ($p.ExitCode -notin $boleh) { throw "setup $varian keluar dengan kode $($p.ExitCode)" }
  "kode $($p.ExitCode), $([int]$jam.Elapsed.TotalSeconds) detik"
}
function Nalar {
  $keluar = & $nalar @args 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) { throw "nalar-pc $args kode $LASTEXITCODE`: $keluar" }
  $keluar.Trim()
}
function Status { Nalar status | ConvertFrom-Json }
function Simulasi {
  $keluar = & "$Alat\ujiujian.exe" @args 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) { throw $keluar }
  $keluar.Trim()
}
function UkuranRedis { [long](Get-ChildItem "$data\redis\appendonlydir" -File | Measure-Object Length -Sum).Sum }
function Pastikan($syarat, $pesan) { if (-not $syarat) { throw $pesan } }
function Simpan($teks) {
  if (-not $Gambar) { return }
  New-Item -ItemType Directory -Force $Gambar | Out-Null
  Set-Content "$Gambar\hasil.txt" $teks
}
function Potret($nama) {
  if (-not $Gambar) { return }
  try {
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    New-Item -ItemType Directory -Force $Gambar | Out-Null
    $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds
    $g = [Drawing.Bitmap]::new($b.Width, $b.Height)
    [Drawing.Graphics]::FromImage($g).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size)
    $g.Save("$Gambar\$nama.png")
  } catch { Write-Host "potret $nama gagal: $_" }
}
Add-Type @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class Jendela {
  delegate bool Tiap(IntPtr h, IntPtr l);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr FindWindow(string kelas, string judul);
  [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr induk, Tiap f, IntPtr l);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] static extern IntPtr GetParent(IntPtr h);
  [DllImport("user32.dll")] static extern bool PostMessage(IntPtr h, uint pesan, IntPtr w, IntPtr l);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr SendMessage(IntPtr h, uint pesan, IntPtr w, StringBuilder l);
  public static IntPtr Cari(string kelas) { return FindWindow(kelas, null); }
  // WM_GETTEXT dipakai karena GetWindowText tidak membaca kotak isian program lain.
  public static Dictionary<IntPtr, string> Terlihat(IntPtr induk) {
    var hasil = new Dictionary<IntPtr, string>();
    EnumChildWindows(induk, (h, l) => {
      var teks = new StringBuilder(8192);
      if (IsWindowVisible(h)) { SendMessage(h, 0x000D, (IntPtr)teks.Capacity, teks); hasil[h] = teks.ToString(); }
      return true;
    }, IntPtr.Zero);
    return hasil;
  }
  // WM_COMMAND ke induknya: BM_CLICK bisa diabaikan bila jendelanya tidak aktif.
  public static void Klik(IntPtr h) { PostMessage(GetParent(h), 0x0111, IntPtr.Zero, h); }
}
'@
function Langkah($nama, [scriptblock]$isi) {
  Write-Host "== $nama"
  try { $hasil = (& $isi | Out-String).Trim() } catch {
    $pesan = "$nama`: $_"
    foreach ($l in "$data\log\nalar.log", "$data\log\redis.log", "$data\log\galat-terakhir.txt", "$PWD\setup-baru.log", "$PWD\setup-lebih-baru.log", "$PWD\setup-rusak.log") {
      if (Test-Path $l) { $pesan += "`n--- $l`n" + ((Get-Content $l | Where-Object { $_ -notmatch 'Icon entry|Dest filename|the icon|Installing the file|installed the file|Time stamp|Detected previous' } | Select-Object -Last 25) -join "`n") }
    }
    Get-ChildItem "$data\db\log" -ErrorAction SilentlyContinue | ForEach-Object { $pesan += "`n--- $($_.Name)`n" + ((Get-Content $_.FullName -Tail 15) -join "`n") }
    $sebelum = $ringkas -join "`n"
    Write-Host "$sebelum`n$pesan"
    Potret 'gagal'
    Simpan "GAGAL`n$sebelum`n$pesan"
    Write-Host "::error title=Uji installer::$("$sebelum`n$pesan".Replace('%', '%25').Replace("`r", '').Replace("`n", '%0A'))"
    exit 1
  }
  Write-Host $hasil
  $ringkas.Add("$nama`: $hasil")
}

Langkah 'Pemberitahuan sebelum memasang' {
  Start-Process "$Setup\baru\Nalar-CBT-Setup.exe"
  $isi = ''
  for ($i = 0; $i -lt 60 -and -not $isi; $i++) {
    Start-Sleep 1
    $w = [Jendela]::Cari('TWizardForm')
    if ($w -eq [IntPtr]::Zero) { continue }
    $teks = [Jendela]::Terlihat($w)
    if ($teks.Values -contains '&Pasang') { $isi = $teks.Values | Where-Object { $_ -match '^Yang ditambahkan' } }
    else { $teks.GetEnumerator() | Where-Object Value -eq '&Maju' | ForEach-Object { [Jendela]::Klik($_.Key) } }
  }
  Potret 'siap-memasang'
  Get-Process 'Nalar-CBT-Setup*' | Stop-Process -Force
  Pastikan $isi "daftar perubahan tidak tampil: $($teks.Values -join ' | ')"
  foreach ($k in '"Nalar CBT"', '"Nalar CBT - Database"', 'firewall', $program, $data, 'Settings > Apps') {
    Pastikan $isi.Contains($k) "$k tidak disebut: $isi"
  }
  Pastikan (-not (Get-Service NalarCBT, NalarDB -ErrorAction SilentlyContinue) -and -not (Test-Path $program)) 'PC berubah sebelum tombol Pasang diklik'
  $isi
}
Langkah 'Pasang baru' { Pasang 'baru' }
Langkah 'Status setelah dipasang' {
  $s = Status
  Pastikan ($s.sehat -and $s.keadaan -eq 'menyala') "status: $($s | ConvertTo-Json -Compress)"
  Pastikan ($s.alamat -match '^http://\d+\.\d+\.\d+\.\d+' -and $s.alamat -notmatch '127\.0') "alamat siswa: $($s.alamat)"
  "versi $($s.versi), alamat $($s.alamat), jaringan $($s.jaringan.Count)"
}
Langkah 'Nama produk dan versi' {
  foreach ($b in $nalar, "$program\Pengelola Nalar CBT.exe", "$Setup\baru\Nalar-CBT-Setup.exe") {
    $v = (Get-Item $b).VersionInfo
    Pastikan ("$($v.ProductName)".Trim() -eq 'Nalar CBT' -and "$($v.ProductVersion)".Trim()) "$b`: nama '$($v.ProductName)', versi '$($v.ProductVersion)'"
    "$([IO.Path]::GetFileName($b)): $("$($v.ProductVersion)".Trim())"
  }
  Pastikan ((Get-Item $nalar).VersionInfo.ProductVersion -eq (Status).versi) 'versi nalar-pc.exe berbeda dengan yang dilaporkannya'
}
Langkah 'Akun dan izin' {
  foreach ($n in 'NalarDB', 'NalarCBT') {
    $l = Get-CimInstance Win32_Service -Filter "Name='$n'"
    Pastikan ($l.StartName -eq "NT SERVICE\$n") "$n berjalan sebagai $($l.StartName)"
    Pastikan ($l.StartMode -eq 'Auto') "$n tidak menyala sendiri"
  }
  $izin = (& icacls "$data\pengaturan.json") -join ' '
  Pastikan ($izin -notmatch 'Users|Everyone|Authenticated') "pengaturan terbaca pengguna biasa: $izin"
  $izin = (& icacls "$data\db") -join ' '
  Pastikan ($izin -notmatch 'NalarCBT|Users|Everyone') "folder database: $izin"
  $dengar = Get-NetTCPConnection -State Listen | Where-Object { (Get-Process -Id $_.OwningProcess).Name -in 'postgres', 'redis-server' }
  Pastikan (-not ($dengar | Where-Object { $_.LocalAddress -notin '127.0.0.1', '::1' })) 'database atau Redis terbuka ke jaringan'
  Pastikan (Get-NetFirewallRule -DisplayName 'Nalar CBT') 'aturan firewall tidak ada'
  $aof = (& icacls "$data\redis\appendonlydir") -join ' '
  Pastikan ($aof -match '\(I\)') "data Redis tidak mewarisi izin foldernya: $aof"
  'layanan memakai akun sendiri, database dan Redis hanya di PC ini'
}
Langkah 'Setup awal lewat browser' { Simulasi setup }
Langkah 'Panel' {
  Start-Process "$program\Pengelola Nalar CBT.exe"
  Start-Sleep 9
  Potret 'panel'
  $p = Get-Process | Where-Object { $_.ProcessName -like 'Pengelola*' }
  Pastikan $p 'panel tertutup sendiri'
  Pastikan $p.Responding 'panel tidak menanggapi'
  $p | Stop-Process
  'terbuka dan menanggapi'
}
Langkah 'Ujian dengan proses dimatikan paksa' { Simulasi -siswa 40 ujian }
Langkah 'Cadangkan' {
  $script:cadangan = Nalar cadangkan
  Pastikan (Test-Path $cadangan) 'berkas cadangan tidak ada'
  "$([IO.Path]::GetFileName($cadangan)), $([int]((Get-Item $cadangan).Length / 1KB)) KB"
}
Langkah 'Password admin baru' {
  $p = Nalar password | ConvertFrom-Json
  Pastikan ($p.pengguna -eq 'admin' -and $p.password.Length -ge 8) 'jawaban tidak lengkap'
  'dibuat'
}
Langkah 'Update' {
  $k = Pasang 'lebih-baru'
  $s = Status
  Pastikan ($s.sehat -and $s.versi -eq 'uji-2') "versi $($s.versi), sehat $($s.sehat)"
  Pastikan (Get-ChildItem "$data\cadangan\*-sebelum-update.tar") 'tidak ada cadangan sebelum update'
  "$k. $(Simulasi -siswa 40 periksa)"
}
Langkah 'Update yang gagal kembali ke versi lama' {
  $redis = UkuranRedis
  $k = Pasang 'rusak' @(10)
  $s = Status
  Pastikan ((UkuranRedis) -ge $redis) "data Redis tidak kembali: $(UkuranRedis) dari $redis byte"
  Pastikan ($s.sehat -and $s.versi -eq 'uji-2') "versi $($s.versi), sehat $($s.sehat), $($s.masalah)"
  "$k. $(Simulasi -siswa 40 periksa)"
}
Langkah 'Pulihkan cadangan' {
  $redis = UkuranRedis
  $aman = Nalar pulihkan $cadangan
  Pastikan (Status).sehat 'tidak menyala setelah dipulihkan'
  Pastikan ((UkuranRedis) -lt $redis / 2) "data Redis lama masih ada: $(UkuranRedis) dari $redis byte"
  Pastikan (-not (Test-Path "$data\redis\dibuang-*")) 'sisa data Redis tidak dibersihkan'
  "$(Simulasi -siswa 40 periksa). Cadangan pengaman $([IO.Path]::GetFileName($aman))"
}
Langkah 'Berkas bukan cadangan ditolak' {
  Set-Content palsu.tar 'bukan cadangan'
  & $nalar pulihkan palsu.tar 2>&1 | Out-Null
  Pastikan ($LASTEXITCODE -ne 0) 'berkas palsu diterima'
  Pastikan (Status).sehat 'Nalar mati setelah menolak berkas palsu'
  'ditolak, Nalar tetap menyala'
}
Langkah 'Ganti port' {
  Nalar port 8123
  $s = Status
  Pastikan ($s.sehat -and $s.alamat -match ':8123$') "alamat $($s.alamat)"
  $s.alamat
}
Langkah 'Matikan dan nyalakan' {
  Nalar berhenti
  Pastikan ((Status).keadaan -eq 'mati') 'masih menyala'
  Pastikan (-not (Get-Process redis-server -ErrorAction SilentlyContinue)) 'Redis masih berjalan'
  Nalar mulai
  Pastikan (Status).sehat 'tidak menyala lagi'
  'berhasil'
}
Langkah 'Lepas, data disimpan' {
  $u = Get-Item "$program\unins*.exe"
  Start-Process $u -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART' -Wait
  # Uninstaller menyalin dirinya ke folder sementara lalu bekerja dari sana.
  for ($i = 0; $i -lt 90 -and (Test-Path $nalar); $i++) { Start-Sleep 1 }
  Pastikan (-not (Test-Path $nalar)) 'program masih ada'
  Pastikan (-not (Get-Service NalarCBT, NalarDB -ErrorAction SilentlyContinue)) 'layanan masih ada'
  Pastikan (Test-Path "$data\db\PG_VERSION") 'data ikut terhapus'
  Pastikan (-not (Get-NetFirewallRule -DisplayName 'Nalar CBT' -ErrorAction SilentlyContinue)) 'aturan firewall masih ada'
  'program dan layanan hilang, data masih ada'
}
Langkah 'Pasang ulang memakai data lama' {
  $k = Pasang 'baru'
  Pastikan (Status).sehat 'tidak menyala'
  "$k. $(Simulasi -siswa 40 periksa)"
}
Langkah 'Lepas beserta data' {
  $u = Get-Item "$program\unins*.exe"
  Start-Process $u -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/HAPUSDATA' -Wait
  for ($i = 0; $i -lt 90 -and (Test-Path $nalar); $i++) { Start-Sleep 1 }
  Pastikan (-not (Test-Path $data)) 'data masih ada'
  'bersih'
}
$teks = $ringkas -join "`n"
Simpan "LULUS`n$teks"
Write-Host "::notice title=Uji installer::$($teks.Replace('%', '%25').Replace("`r", '').Replace("`n", '%0A'))"
