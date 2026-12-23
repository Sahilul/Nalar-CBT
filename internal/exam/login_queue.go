package exam

import (
	"context"
	"math"
	"time"

	"github.com/redis/go-redis/v9"
)

// LoginQueue mengatur giliran login peserta saat ramai. Tiap peserta mendapat
// nomor urut, dan nomor yang dilayani maju dengan laju tetap. Peserta yang
// pergi tidak menahan antrean, dan yang kembali memakai nomor lamanya.
type LoginQueue struct {
	rdb   *redis.Client
	rate  float64 // login per detik
	burst int64   // login yang langsung diterima saat sepi
	busy  func() bool
}

// LoginTurn adalah posisi satu peserta. Ahead 0 berarti gilirannya sudah tiba.
type LoginTurn struct {
	Ahead int64
	Wait  time.Duration
}

const (
	loginQueueKey  = "exam:login:antre"
	loginTicketKey = "exam:login:nomor:"
	loginTicketTTL = 30 * time.Minute
	loginQueueTTL  = time.Hour // lebih lama dari nomor peserta
)

// NewLoginQueue membuat antrean dengan laju `rate` login per detik. Selama
// busy() bernilai true, antrean ditahan.
func NewLoginQueue(rdb *redis.Client, rate float64, burst int64, busy func() bool) *LoginQueue {
	return &LoginQueue{rdb: rdb, rate: rate, burst: burst, busy: busy}
}

// queueScript memajukan nomor yang dilayani (s) menurut waktu yang lewat, lalu
// mengembalikan jarak nomor peserta ke s. s boleh mendahului nomor terakhir
// (n) sebanyak burst, sehingga login saat sepi tidak menunggu.
var queueScript = redis.NewScript(`
local clock = redis.call('TIME')
local now = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local rate, burst = tonumber(ARGV[1]), tonumber(ARGV[2])
local q = redis.call('HMGET', KEYS[1], 'n', 's', 't')
local n = tonumber(q[1]) or 0
local s = tonumber(q[2]) or burst
local last = tonumber(q[3]) or now
if ARGV[3] ~= '1' then
  s = math.min(n + burst, s + math.max(0, now - last) * rate / 1000)
end
local mine = tonumber(redis.call('GET', KEYS[2]) or '')
if mine and mine > n then mine = nil end
if not mine and ARGV[4] == '1' then
  n = n + 1
  mine = n
end
redis.call('HSET', KEYS[1], 'n', n, 's', tostring(s), 't', now)
redis.call('PEXPIRE', KEYS[1], ARGV[6])
if not mine then return 0 end
redis.call('SET', KEYS[2], mine, 'PX', ARGV[5])
return math.max(0, math.ceil(mine - s))
`)

func (q *LoginQueue) turn(ctx context.Context, examNo, take string) LoginTurn {
	hold := "0"
	if q.busy != nil && q.busy() {
		hold = "1"
	}
	ahead, err := queueScript.Run(ctx, q.rdb, []string{loginQueueKey, loginTicketKey + examNo},
		q.rate, q.burst, hold, take, loginTicketTTL.Milliseconds(), loginQueueTTL.Milliseconds()).Int64()
	if err != nil || ahead <= 0 {
		// Redis bermasalah: login tetap dilayani.
		return LoginTurn{}
	}
	return LoginTurn{Ahead: ahead, Wait: time.Duration(math.Ceil(float64(ahead)/q.rate*1000)) * time.Millisecond}
}

// Enter mengambil nomor antrean, atau melanjutkan nomor yang sudah ada.
func (q *LoginQueue) Enter(ctx context.Context, examNo string) LoginTurn {
	return q.turn(ctx, examNo, "1")
}

// Position melihat posisi tanpa mengambil nomor baru.
func (q *LoginQueue) Position(ctx context.Context, examNo string) LoginTurn {
	return q.turn(ctx, examNo, "0")
}

// Leave menghapus nomor peserta setelah login berhasil.
func (q *LoginQueue) Leave(ctx context.Context, examNo string) error {
	return q.rdb.Del(ctx, loginTicketKey+examNo).Err()
}
