# Mengunduh PostgreSQL dan Redis untuk varian PC, memeriksa SHA-256-nya, lalu
# menaruh berkas yang dipakai saja di dist/pc.
param(
  [string[]]$Nama = @('postgres', 'redis'),
  [string]$Unduhan = "$PSScriptRoot/../dist/unduhan",
  [string]$Tujuan = "$PSScriptRoot/../dist/pc"
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force $Unduhan, $Tujuan | Out-Null
$daftar = Get-Content "$PSScriptRoot/komponen.json" -Raw | ConvertFrom-Json

foreach ($n in $Nama) {
  $k = $daftar.$n
  $zip = Join-Path $Unduhan ([IO.Path]::GetFileName($k.url))
  if (-not (Test-Path $zip)) {
    Write-Host "Mengunduh $($k.url)"
    & curl.exe -fsSL --retry 5 --retry-all-errors -o $zip $k.url
    if ($LASTEXITCODE -ne 0) { throw "unduh $n gagal" }
  }
  $sidik = (Get-FileHash $zip -Algorithm SHA256).Hash
  if ($sidik -ne $k.sha256) {
    Remove-Item $zip
    throw "SHA-256 $n tidak cocok: $sidik"
  }
  $isi = Join-Path $Unduhan "isi-$n"
  if (Test-Path $isi) { Remove-Item -Recurse -Force $isi }
  Expand-Archive $zip $isi

  if ($n -eq 'postgres') {
    $hasil = Join-Path $Tujuan 'pgsql'
    if (Test-Path $hasil) { Remove-Item -Recurse -Force $hasil }
    New-Item -ItemType Directory -Force "$hasil/bin" | Out-Null
    $program = 'postgres', 'initdb', 'pg_ctl', 'pg_dump', 'pg_restore', 'psql', 'pg_isready'
    foreach ($p in $program) { Copy-Item "$isi/pgsql/bin/$p.exe" "$hasil/bin/" }
    Copy-Item "$isi/pgsql/bin/*.dll" "$hasil/bin/"
    # wxWidgets hanya dipakai StackBuilder.
    Remove-Item "$hasil/bin/wx*.dll" -ErrorAction SilentlyContinue
    Copy-Item -Recurse "$isi/pgsql/lib" "$hasil/lib"
    Get-ChildItem "$hasil/lib" -Recurse -Include *.lib, *.a, pkgconfig, pgxs | Remove-Item -Recurse -Force
    Copy-Item -Recurse "$isi/pgsql/share" "$hasil/share"
    # Bahasa Perl, Python, dan Tcl butuh program yang tidak ikut dipasang.
    Get-ChildItem "$hasil/lib", "$hasil/share/extension" -Recurse -Include *plperl*, *plpython*, *pltcl*, system_stats* | Remove-Item -Recurse -Force
    Remove-Item -Recurse -Force "$hasil/share/locale", "$hasil/share/doc", "$hasil/share/man" -ErrorAction SilentlyContinue
    Get-ChildItem "$isi/pgsql" -Filter '*license*' -File | Copy-Item -Destination $hasil
  } else {
    $hasil = Join-Path $Tujuan $n
    if (Test-Path $hasil) { Remove-Item -Recurse -Force $hasil }
    New-Item -ItemType Directory -Force "$hasil/bin", "$hasil/etc" | Out-Null
    $asal = Get-ChildItem $isi -Recurse -Filter redis-server.exe | Select-Object -First 1
    foreach ($p in 'redis-server.exe', 'redis-check-aof.exe', '*.dll') { Copy-Item (Join-Path $asal.DirectoryName $p) "$hasil/bin" }
    # Cygwin tidak mengatur izin berkas: data Redis mewarisi izin foldernya.
    [IO.File]::WriteAllText("$((Resolve-Path $hasil).Path)/etc/fstab", "none /cygdrive cygdrive binary,noacl,posix=0,user 0 0`n")
  }
  Remove-Item -Recurse -Force $isi
  $ukuran = (Get-ChildItem $hasil -Recurse -File | Measure-Object Length -Sum).Sum / 1MB
  Write-Host ("{0} {1}: {2:N0} MB di {3}" -f $n, $k.versi, $ukuran, $hasil)
}
