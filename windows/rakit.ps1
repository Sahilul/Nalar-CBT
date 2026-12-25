# Merakit Nalar-CBT-Setup.exe. Dijalankan di Windows yang punya Go, .NET SDK,
# Visual Studio dengan Windows SDK, dan Inno Setup 6.
param(
  [string]$Versi,
  [string]$Hasil = "$PSScriptRoot/../dist/setup",
  # Dipakai uji update: versi yang sengaja tidak bisa menyala.
  [string]$Tag = '',
  [string]$Kompresi = 'lzma2/max',
  [switch]$TanpaKomponen
)
$ErrorActionPreference = 'Stop'
$akar = (Resolve-Path "$PSScriptRoot/..").Path
$isi = "$akar/dist/pc"
function Cek($apa) { if ($LASTEXITCODE -ne 0) { throw "$apa gagal (kode $LASTEXITCODE)" } }

Push-Location $akar
try {
  $waktu = [long](git log -1 --format=%ct)
  $wib = [DateTimeOffset]::FromUnixTimeSeconds($waktu).ToOffset([TimeSpan]::FromHours(7))
  if (-not $Versi) { $Versi = $wib.ToString('yyyy.MM.dd') + '-' + (git rev-parse --short=7 HEAD) }
  $angka = $wib.ToString('yyyy.M.d') + '.0'
  Write-Host "Versi $Versi"

  $vs = & "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe" -latest -products * -property installationPath
  if (-not $TanpaKomponen) {
    & "$PSScriptRoot/ambil.ps1"
    # Paket PostgreSQL tidak membawa Visual C++ runtime.
    $crt = Get-ChildItem "$vs/VC/Redist/MSVC/*/x64/Microsoft.VC*.CRT" -Directory | Sort-Object FullName | Select-Object -Last 1
    if (-not $crt) { throw 'Visual C++ runtime tidak ditemukan' }
    Copy-Item "$crt/vcruntime140.dll", "$crt/vcruntime140_1.dll", "$crt/msvcp140.dll" "$isi/pgsql/bin/"
    Copy-Item "$PSScriptRoot/LISENSI.txt" $isi
    Copy-Item "$akar/LICENSE" "$isi/LICENSE.txt"
    dotnet build "$PSScriptRoot/panel/Panel.csproj" -c Release -o "$akar/dist/panel" --nologo -v q "-p:Version=$angka" "-p:InformationalVersion=$Versi"
    Cek 'panel'
    Copy-Item "$akar/dist/panel/Pengelola Nalar CBT.exe" $isi
  }

  # Nama produk dan versi di Properties > Details. go build ikut memuat berkas
  # .syso yang ada di folder paketnya.
  $rc = Get-ChildItem "${env:ProgramFiles(x86)}/Windows Kits/10/bin/10.*/x64/rc.exe" | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
  $cvtres = Get-ChildItem "$vs/VC/Tools/MSVC/*/bin/Hostx64/x64/cvtres.exe" | Sort-Object FullName | Select-Object -Last 1
  if (-not $rc -or -not $cvtres) { throw 'rc.exe atau cvtres.exe tidak ditemukan' }
  $koma = $angka.Replace('.', ',')
  Set-Content "$akar/dist/versi.rc" @"
1 VERSIONINFO
FILEVERSION $koma
PRODUCTVERSION $koma
FILEOS 0x40004
FILETYPE 0x1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "000004B0"
    BEGIN
      VALUE "ProductName", "Nalar CBT"
      VALUE "ProductVersion", "$Versi"
      VALUE "FileDescription", "Nalar CBT"
      VALUE "FileVersion", "$angka"
      VALUE "InternalName", "nalar-pc"
      VALUE "OriginalFilename", "nalar-pc.exe"
      VALUE "LegalCopyright", "Sahilul, lisensi AGPL v3"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0, 1200
  END
END
"@
  & $rc /nologo /fo "$akar/dist/versi.res" "$akar/dist/versi.rc"
  Cek 'rc'
  & $cvtres /nologo /machine:x64 "/out:$akar/cmd/pc/versi_windows_amd64.syso" "$akar/dist/versi.res"
  Cek 'cvtres'

  $env:CGO_ENABLED = '0'
  go build -trimpath -tags "$Tag" -ldflags "-s -w -X main.version=$Versi -X main.waktu=$waktu" -o "$isi/nalar-pc.exe" ./cmd/pc
  Cek 'nalar-pc'
  go run ./scripts/pc/cekdll $isi
  Cek 'pemeriksaan DLL'

  # Inno Setup membaca path relatif dari folder skripnya.
  $Hasil = (New-Item -ItemType Directory -Force $Hasil).FullName
  & "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe" /Qp "/DVersi=$Versi" "/DVersiAngka=$angka" "/DIsi=$isi" "/DHasil=$Hasil" "/DKompresi=$Kompresi" "$PSScriptRoot/installer/nalar.iss"
  Cek 'Inno Setup'
  $setup = Get-Item "$Hasil/Nalar-CBT-Setup.exe"
  Write-Host ("{0}: {1:N0} MB, SHA-256 {2}" -f $setup.Name, ($setup.Length / 1MB), (Get-FileHash $setup).Hash.ToLower())
} finally { Pop-Location }
