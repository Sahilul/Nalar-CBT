# Menulis hasil uji sebagai anotasi GitHub Actions, dipotong per 3500 huruf.
param([string]$Teks, [string]$Judul, [string]$Jenis = 'notice', [int]$Maks = 8)
$Teks = $Teks.Replace("`r", '') -replace '(?m)^go: downloading .*\n', ''
Write-Host $Teks
for ($i = 0; $i -lt $Maks -and $i * 3500 -lt $Teks.Length; $i++) {
  $potong = $Teks.Substring($i * 3500, [Math]::Min(3500, $Teks.Length - $i * 3500))
  Write-Host "::$Jenis title=$Judul::$($potong.Replace('%', '%25').Replace("`n", '%0A'))"
}
