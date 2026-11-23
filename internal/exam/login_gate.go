package exam

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"
)

// LoginGate membatasi laju login peserta agar lonjakan serentak tidak
// menghabiskan CPU argon2id (F6S.4). Token diambil dari Redis dengan
// operasi atomik, lalu pemanggil menunggu jitter sebelum verifikasi.
type LoginGate struct {
	rdb    *redis.Client
	limit  int64
	window time.Duration
}

// NewLoginGate membuat LoginGate dengan batas `limit` login per `window`.
func NewLoginGate(rdb *redis.Client, limit int64, window time.Duration) *LoginGate {
	return &LoginGate{rdb: rdb, limit: limit, window: window}
}

const loginGateKey = "exam:login:gate"

// Wait mengambil satu slot login. Bila kuota habis, fungsi menunggu sampai
// slot berikutnya tersedia atau ctx selesai. Jitter acak ditambahkan agar
// klien tidak menyerbu pada milidetik yang sama.
func (g *LoginGate) Wait(ctx context.Context) error {
	if g == nil || g.rdb == nil {
		return nil
	}
	for {
		n, err := g.rdb.Incr(ctx, loginGateKey).Result()
		if err != nil {
			return nil
		}
		if n == 1 {
			_ = g.rdb.Expire(ctx, loginGateKey, g.window).Err()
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
		case <-time.After(50 * time.Millisecond):
		}
	}
}
