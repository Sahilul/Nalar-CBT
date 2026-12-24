#!/bin/bash
# Pemasang Nalar CBT untuk VPS Linux. Dijalankan sebagai root:
#   curl -fsSL <alamat>/pasang.sh | sudo bash
# Aman dijalankan ulang: data dan setelan yang sudah ada tidak diubah.
set -euo pipefail

DIR=/opt/nalar
IMAGE_BAWAAN=ghcr.io/sahilul/nalar-cbt:latest
DISK_MIN=3000
SWAP=/swapfile
SWAP_MB=2048

info() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
peringatan() { printf '\033[1;33mPeringatan:\033[0m %s\n' "$*" >&2; }
gagal() { printf '\n\033[1;31mGagal:\033[0m %s\n' "$*" >&2; exit 1; }

memori() { awk '/MemTotal/{print int($2/1024)}' /proc/meminfo; }

cek_server() {
  [ "$(uname -s)" = Linux ] || gagal "Nalar hanya bisa dipasang di Linux."
  [ "$(id -u)" = 0 ] || gagal "Jalankan sebagai root, misalnya dengan menambahkan sudo di depan bash."
  case "$(uname -m)" in
    x86_64 | amd64 | aarch64 | arm64) ;;
    *) gagal "Prosesor $(uname -m) belum didukung." ;;
  esac
  command -v curl >/dev/null || gagal "Perintah curl belum ada. Pasang dulu, misalnya: apt install curl"
  local mem sisa
  mem=$(memori)
  [ "$mem" -ge 900 ] || gagal "Memori server ${mem} MB. Nalar butuh minimal 1 GB."
  sisa=$(df -Pm /var/lib 2>/dev/null | awk 'NR==2{print $4}')
  [ "${sisa:-9999}" -ge "$DISK_MIN" ] || gagal "Sisa disk ${sisa} MB. Nalar butuh minimal 3 GB."
}

# Port 80 dan 443 dipakai situs. Pemasangan ulang melewati cek ini karena
# port itu sedang dipakai Nalar sendiri.
cek_port() {
  command -v ss >/dev/null || return 0
  local p port=${NALAR_PORT:-80}
  for p in "$port" 443; do
    if [ -n "$(ss -Hltn "sport = :$p")" ]; then
      if [ "$p" = 443 ]; then
        gagal "Port 443 sudah dipakai program lain. Nalar perlu VPS yang belum berisi situs lain."
      fi
      gagal "Port $p sudah dipakai program lain. Matikan dulu program itu, atau pakai port lain dengan menulis NALAR_PORT=8080 di depan bash."
    fi
  done
}

# Tanpa swap, server 1 GB bisa kehabisan memori saat ujian ramai.
siapkan_swap() {
  local sisa pesan baru=$SWAP.baru
  # Batasnya 1800 karena server 2 GB melaporkan sekitar 1900 MB.
  [ "$(memori)" -lt 1800 ] || return 0
  [ -z "$(swapon --show 2>/dev/null)" ] || return 0
  if [ -e "$SWAP" ]; then
    peringatan "$SWAP sudah ada tetapi tidak aktif, jadi tidak diubah. Aktifkan dengan: swapon $SWAP"
    return 0
  fi
  # Sisa pemasangan yang terputus saat berkas swap sedang ditulis.
  rm -f "$baru"
  sisa=$(df -Pm / 2>/dev/null | awk 'NR==2{print $4}')
  if [ "${sisa:-0}" -lt $((DISK_MIN + SWAP_MB)) ]; then
    peringatan "Swap 2 GB tidak dibuat karena sisa disk ${sisa:-0} MB, sedangkan butuh $((DISK_MIN + SWAP_MB)) MB. Server bisa kehabisan memori saat ujian ramai."
    return 0
  fi
  info "Membuat swap 2 GB"
  if ! pesan=$( (umask 077; dd if=/dev/zero of="$baru" bs=1M count="$SWAP_MB" status=none &&
    mkswap "$baru" >/dev/null && mv "$baru" "$SWAP" && swapon "$SWAP") 2>&1); then
    rm -f "$baru" "$SWAP"
    peringatan "Swap tidak bisa dibuat di server ini ($pesan). Pemasangan dilanjutkan, tetapi server bisa kehabisan memori saat ujian ramai."
    return 0
  fi
  grep -qs "^[[:space:]]*$SWAP[[:space:]]" /etc/fstab && return 0
  # Baris terakhir fstab belum tentu diakhiri baris baru.
  { [ -z "$(tail -c1 /etc/fstab 2>/dev/null)" ] || echo; echo "$SWAP none swap sw 0 0"; } >>/etc/fstab ||
    peringatan "Swap aktif, tetapi /etc/fstab tidak bisa diubah. Setelah server dinyalakan ulang, aktifkan lagi dengan: swapon $SWAP"
}

pasang_docker() {
  if ! command -v docker >/dev/null; then
    info "Memasang Docker"
    curl -fsSL https://get.docker.com -o /tmp/pasang-docker.sh || gagal "Tidak bisa mengunduh Docker. Periksa koneksi internet server."
    sh /tmp/pasang-docker.sh >/tmp/pasang-docker.log 2>&1 || gagal "Docker gagal dipasang. Rinciannya di /tmp/pasang-docker.log"
  fi
  if [ -d /run/systemd/system ]; then
    systemctl enable --now docker >/dev/null 2>&1 || true
  elif ! docker info >/dev/null 2>&1; then
    service docker start >/dev/null 2>&1 || true
  fi
  for _ in $(seq 1 30); do
    docker info >/dev/null 2>&1 && break
    sleep 1
  done
  docker info >/dev/null 2>&1 || gagal "Docker sudah terpasang tetapi tidak menyala."
  docker compose version >/dev/null 2>&1 || gagal "Docker di server ini belum punya Docker Compose. Pasang paket docker-compose-plugin dulu."
}

# Berkas pengelola ikut di dalam image, jadi versinya selalu cocok.
ambil_berkas() {
  local cid
  install -d -m 700 "$DIR" "$DIR/cadangan" "$DIR/unduhan"
  install -d -m 755 "$DIR/caddy"
  cid=$(docker create "$1")
  docker cp -q "$cid:/app/installer/." "$DIR/unduhan"
  docker rm "$cid" >/dev/null
  install -m 644 "$DIR/unduhan/compose.yml" "$DIR/compose.yml"
  install -m 755 "$DIR/unduhan/nalar" /usr/local/bin/nalar
}

utama() {
  cek_server
  local image lama=""
  [ -s "$DIR/.env" ] && lama=ya
  [ -n "$lama" ] || cek_port
  siapkan_swap
  pasang_docker

  image=${NALAR_IMAGE:-}
  [ -n "$image" ] || image=$(sed -n 's/^NALAR_IMAGE=//p' "$DIR/.env" 2>/dev/null || true)
  image=${image:-$IMAGE_BAWAAN}
  # Server yang sudah berisi Nalar diperbarui lewat `nalar update`, yang
  # mencadangkan data lebih dulu.
  if [ -z "$lama" ] || ! docker image inspect "$image" >/dev/null 2>&1; then
    info "Mengunduh Nalar"
    docker pull -q "$image" >/dev/null || gagal "Nalar tidak bisa diunduh dari $image. Periksa koneksi internet server, lalu coba lagi."
  fi
  ambil_berkas "$image"

  if [ -z "$lama" ]; then
    (
      umask 077
      printf 'NALAR_IMAGE=%s\nNALAR_PORT=%s\nNALAR_DOMAIN=\nCOOKIE_SECURE=false\nTZ=%s\n' \
        "$image" "${NALAR_PORT:-80}" "${TZ:-Asia/Jakarta}" >"$DIR/.env"
    )
  fi
  info "Menyalakan Nalar"
  exec /usr/local/bin/nalar pertama
}

# Dipanggil di baris terakhir supaya unduhan yang terputus tidak dijalankan.
utama "$@"
