package exam

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"
)

// LoginGate membatasi laju login peserta agar lonjakan serentak tidak
// menghabiskan CPU argon2id (F6S.4). Token diambil dari Redis dengan
// operasi atomik, lalu pemanggil menunggu jitter sebelum verifikasi.
type LoginGate struct {
	rdb     *redis.Client
	limit   int64
	window  time.Duration
	maxWait time.Duration
}

// NewLoginGate membuat LoginGate dengan batas `limit` login per `window`.
func NewLoginGate(rdb *redis.Client, limit int64, window time.Duration) *LoginGate {
	return &LoginGate{rdb: rdb, limit: limit, window: window, maxWait: loginGateMaxWait}
}

const loginGateKey = "exam:login:gate"

// loginGateMaxWait membatasi lama menunggu slot; lewat dari itu login ditolak
// "server sibuk" supaya permintaan tidak menggantung.
const loginGateMaxWait = 10 * time.Second

// ErrGateBusy dikembalikan bila slot login tidak didapat dalam batas waktu.
var ErrGateBusy = errors.New("exam: slot login penuh")

// gateScript menaikkan hitungan dan memasang masa berlaku dalam satu
// langkah. Kunci tanpa masa berlaku (sisa versi lama) ikut diperbaiki.
var gateScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 or redis.call('PTTL', KEYS[1]) < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return n
`)

// Wait mengambil satu slot login. Bila kuota habis, fungsi menunggu sampai
// slot berikutnya tersedia, ctx selesai, atau batas tunggu lewat. Jitter
// acak ditambahkan agar klien tidak menyerbu pada milidetik yang sama.
func (g *LoginGate) Wait(ctx context.Context) error {
	if g == nil || g.rdb == nil {
		return nil
	}
	timeout := time.NewTimer(g.maxWait)
	defer timeout.Stop()
	for {
		n, err := gateScript.Run(ctx, g.rdb, []string{loginGateKey}, g.window.Milliseconds()).Int64()
		if err != nil {
			return nil
		}
		if n <= g.limit {
			// Jitter hanya untuk menyebar beban, bukan untuk keamanan.
			jitter := time.Duration(rand.Int64N(int64(20 * time.Millisecond))) //nolint:gosec // jitter non-kriptografis
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(jitter):
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return ErrGateBusy
		case <-time.After(50 * time.Millisecond):
		}
	}
}
