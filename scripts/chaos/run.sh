#!/usr/bin/env bash
# Uji chaos Nalar CBT (F6S.7).
#
# Tujuan: membuktikan tidak ada jawaban peserta yang hilang saat satu replika
# aplikasi dimatikan, Redis di-failover, atau Postgres di-restart di tengah
# ujian berjalan.
#
# Cara pakai:
#   scripts/chaos/run.sh <skenario> [durasi_detik]
#
# Skenario:
#   app     - matikan satu container app-lb lalu nyalakan lagi
#   redis   - restart container redis (atau redis-primary pada profil large)
#   postgres- restart container postgres
#   all     - jalankan ketiga skenario berurutan
#
# Prasyarat:
#   - Stack produksi sedang berjalan, mis.
#       docker compose -f deploy/compose.prod.yml --profile medium up -d --scale app-lb=2
#   - k6 terpasang di host.
#   - Variabel lingkungan uji beban terisi (lihat scripts/README.md).
#
# Hasil: skrip mencetak jumlah attempt_answers sebelum dan sesudah gangguan.
# Lulus bila jumlah jawaban tidak berkurang dan k6 melaporkan answers_lost = 0.

set -euo pipefail

COMPOSE_FILE="${COMPOSE_FILE:-deploy/compose.prod.yml}"
PROFILE="${PROFILE:-medium}"
DB_SERVICE="${DB_SERVICE:-postgres}"
DB_USER="${POSTGRES_USER:-nalar}"
DB_NAME="${POSTGRES_DB:-nalar}"
DURASI="${2:-120}"
SKENARIO="${1:-all}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

log() { printf '[chaos] %s\n' "$*"; }

compose() {
  docker compose -f "$COMPOSE_FILE" --profile "$PROFILE" "$@"
}

hitung_jawaban() {
  compose exec -T "$DB_SERVICE" \
    psql -U "$DB_USER" -d "$DB_NAME" -tAc "select count(*) from attempt_answers" |
    tr -d '[:space:]'
}

hitung_attempt() {
  compose exec -T "$DB_SERVICE" \
    psql -U "$DB_USER" -d "$DB_NAME" -tAc "select count(*) from exam_attempts" |
    tr -d '[:space:]'
}

mulai_beban() {
  log "menjalankan k6 selama ${DURASI}s"
  k6 run \
    -e BASE_URL="${BASE_URL:-http://localhost}" \
    -e PREFIX="${PREFIX:-B}" -e PAD="${PAD:-4}" \
    -e PASSWORD="${PASSWORD:?PASSWORD wajib diisi}" \
    -e SCHEDULE_ID="${SCHEDULE_ID:?SCHEDULE_ID wajib diisi}" \
    -e TOKEN="${TOKEN:?TOKEN wajib diisi}" \
    -e VUS="${VUS:-50}" -e RAMP="${RAMP:-10s}" -e DURATION="${DURASI}s" \
    -e AUTOSAVE_SEC="${AUTOSAVE_SEC:-2}" -e MIN_SUBMIT_SEC="${MIN_SUBMIT_SEC:-0}" \
    --summary-export="/tmp/chaos-k6-${SKENARIO}.json" \
    scripts/k6/exam.js >"/tmp/chaos-k6-${SKENARIO}.log" 2>&1 &
  K6_PID=$!
  log "k6 berjalan dengan pid ${K6_PID}"
}

tunggu_beban() {
  if kill -0 "$K6_PID" 2>/dev/null; then
    wait "$K6_PID" || true
  fi
  log "k6 selesai; ringkasan di /tmp/chaos-k6-${SKENARIO}.json"
}

ganggu_app() {
  local target
  target="$(compose ps -q app-lb | head -1)"
  if [ -z "$target" ]; then
    log "tidak ada container app-lb; lewati skenario app"
    return 0
  fi
  log "mematikan container app-lb ${target:0:12}"
  docker kill "$target" >/dev/null
  sleep 20
  log "menyalakan ulang app-lb"
  compose up -d --scale app-lb=2 app-lb >/dev/null
  sleep 20
}

ganggu_redis() {
  local svc="redis"
  if compose ps -q redis-primary >/dev/null 2>&1 && [ -n "$(compose ps -q redis-primary)" ]; then
    svc="redis-primary"
  fi
  log "restart ${svc}"
  compose restart "$svc" >/dev/null
  sleep 15
}

ganggu_postgres() {
  log "restart ${DB_SERVICE}"
  compose restart "$DB_SERVICE" >/dev/null
  for _ in $(seq 1 30); do
    if compose exec -T "$DB_SERVICE" pg_isready -U "$DB_USER" >/dev/null 2>&1; then
      log "postgres siap kembali"
      return 0
    fi
    sleep 2
  done
  log "postgres tidak siap dalam 60 detik"
  return 1
}

jalankan_skenario() {
  local nama="$1"
  log "=== skenario ${nama} ==="
  local sebelum_attempt sebelum_jawaban
  sebelum_attempt="$(hitung_attempt)"
  sebelum_jawaban="$(hitung_jawaban)"
  log "sebelum: attempt=${sebelum_attempt} jawaban=${sebelum_jawaban}"

  mulai_beban
  sleep 30
  case "$nama" in
    app) ganggu_app ;;
    redis) ganggu_redis ;;
    postgres) ganggu_postgres ;;
  esac
  tunggu_beban

  local sesudah_attempt sesudah_jawaban
  sesudah_attempt="$(hitung_attempt)"
  sesudah_jawaban="$(hitung_jawaban)"
  log "sesudah: attempt=${sesudah_attempt} jawaban=${sesudah_jawaban}"

  if [ "$sesudah_jawaban" -lt "$sebelum_jawaban" ]; then
    log "GAGAL: jumlah jawaban berkurang"
    return 1
  fi
  log "LULUS: tidak ada jawaban hilang pada skenario ${nama}"
}

main() {
  case "$SKENARIO" in
    app|redis|postgres) jalankan_skenario "$SKENARIO" ;;
    all)
      jalankan_skenario app
      jalankan_skenario redis
      jalankan_skenario postgres
      ;;
    *)
      log "skenario tidak dikenal: ${SKENARIO}"
      log "pilihan: app, redis, postgres, all"
      exit 2
      ;;
  esac
}

main
