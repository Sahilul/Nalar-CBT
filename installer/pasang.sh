#!/bin/bash
# Pemasang Nalar CBT untuk VPS Linux. Dijalankan sebagai root:
#   curl -fsSL <alamat>/pasang.sh | sudo bash
# Aman dijalankan ulang: data dan setelan yang sudah ada tidak diubah.
set -euo pipefail

DIR=/opt/nalar
IMAGE_BAWAAN=ghcr.io/sahilul/nalar-cbt:latest

info() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
gagal() { printf '\n\033[1;31mGagal:\033[0m %s\n' "$*" >&2; exit 1; }

cek_server() {
  [ "$(uname -s)" = Linux ] || gagal "Nalar hanya bisa dipasang di Linux."
  [ "$(id -u)" = 0 ] || gagal "Jalankan sebagai root, misalnya dengan menambahkan sudo di depan bash."
  case "$(uname -m)" in
    x86_64 | amd64 | aarch64 | arm64) ;;
    *) gagal "Prosesor $(uname -m) belum didukung." ;;
  esac
  command -v curl >/dev/null || gagal "Perintah curl belum ada. Pasang dulu, misalnya: apt install curl"
  local mem sisa
  mem=$(awk '/MemTotal/{print int($2/1024)}' /proc/meminfo)
  [ "$mem" -ge 900 ] || gagal "Memori server ${mem} MB. Nalar butuh minimal 1 GB."
  sisa=$(df -Pm /var/lib 2>/dev/null | awk 'NR==2{print $4}')
  [ "${sisa:-9999}" -ge 3000 ] || gagal "Sisa disk ${sisa} MB. Nalar butuh minimal 3 GB."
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
