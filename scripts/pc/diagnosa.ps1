# Sementara: menjalankan Redis dengan akun layanan dalam beberapa susunan.
$ErrorActionPreference = 'Continue'
$prog = "$env:ProgramFiles\Uji Redis\redis"
$data = "$env:ProgramData\Uji Redis"
New-Item -ItemType Directory -Force "$data\hasil", "$PWD\diagnosa", (Split-Path $prog) | Out-Null
Copy-Item -Recurse dist/pc/redis $prog
New-Service -Name NalarUji -BinaryPathName "cmd.exe /c `"$data\uji.cmd`"" | Out-Null
sc.exe config NalarUji obj= 'NT SERVICE\NalarUji'
$akun = 'NT SERVICE\NalarUji'
$pokok = "bind 127.0.0.1`nprotected-mode yes`nrequirepass abc`ndir ./`ndaemonize no`nsave `"`"`nmaxmemory-policy noeviction`nmaxclients 512`naof-load-corrupt-tail-max-size 1048576`nauto-aof-rewrite-percentage 0`n"
icacls.exe $data /inheritance:r /grant:r '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-18:(OI)(CI)F' "${akun}:(OI)(CI)RX" /Q
icacls.exe "$data\hasil" /grant "${akun}:(OI)(CI)F" /Q
$induk = @('@echo off', "whoami /all > `"$data\hasil\siapa.txt`" 2>&1", 'set')
$n = 0
foreach ($v in @(
    @{ n = 'a-seperti-nalar'; hak = 'M'; isi = "appendonly yes`nappendfsync always`n" },
    @{ n = 'b-tanpa-aof'; hak = 'M'; isi = "appendonly no`n" },
    @{ n = 'c-hak-penuh'; hak = 'F'; isi = "appendonly yes`nappendfsync always`n" },
    @{ n = 'd-logfile'; hak = 'M'; isi = "appendonly yes`nappendfsync always`nlogfile redis.log`nloglevel debug`n" }
  )) {
  $d = "$data\$($v.n)"; $n++
  New-Item -ItemType Directory $d | Out-Null
  icacls.exe $d /inheritance:r /grant:r '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-18:(OI)(CI)F' "${akun}:(OI)(CI)$($v.hak)" /Q
  Set-Content "$data\$($v.n).conf" "$($pokok)port $(16500 + $n)`n$($v.isi)" -NoNewline
  Set-Content "$data\$($v.n).cmd" @('@echo off', "cd /d `"$d`"", "copy ..\$($v.n).conf redis.conf >nul", "`"$prog\redis-server.exe`" redis.conf > ..\hasil\$($v.n).txt 2>&1", "echo keluar %errorlevel% >> ..\hasil\$($v.n).txt")
  $induk += "start `"`" /b cmd /c `"$data\$($v.n).cmd`""
}
$induk += 'ping -n 9 127.0.0.1 >nul'
Set-Content "$data\uji.cmd" $induk
$j = Start-Job { sc.exe start NalarUji }
Start-Sleep 12
Get-Process redis-server -ErrorAction SilentlyContinue | Select-Object Id, StartTime | Out-String | Set-Content "$PWD\diagnosa\masih-hidup.txt"
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object LocalPort -In (16501..16504) | Out-String | Add-Content "$PWD\diagnosa\masih-hidup.txt"
Get-Process redis-server -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 2
Get-ChildItem $data -Recurse | ForEach-Object { icacls.exe $_.FullName } | Out-File "$PWD\diagnosa\izin.txt"
Copy-Item "$data\hasil\*" "$PWD\diagnosa"
Copy-Item "$data\d-logfile\redis.log" "$PWD\diagnosa\d-redis.log" -ErrorAction SilentlyContinue
Get-WinEvent -LogName Application, System -MaxEvents 30 -ErrorAction SilentlyContinue | Where-Object Message -Match 'redis|cygwin|NalarUji' | Format-List TimeCreated, Message | Out-File "$PWD\diagnosa\kejadian.txt"
exit 0
