package exam

import (
	"context"
	"math"
	"time"

	"github.com/redis/go-redis/v9"
)

// TurnQueue mengatur giliran peserta saat ramai (login, mengumpulkan). Tiap
// peserta mendapat nomor urut, dan nomor yang dilayani maju dengan laju tetap.
// Peserta yang pergi tidak menahan antrean, dan yang kembali memakai nomor
// lamanya.
type TurnQueue struct {
	rdb   *redis.Client
	name  string
	rate  float64 // peserta per detik
	burst int64   // peserta yang langsung diterima saat sepi
	busy  func() bool
}

// Turn adalah posisi satu peserta. Ahead 0 berarti gilirannya sudah tiba.
type Turn struct {
	Ahead int64
	Wait  time.Duration
}

const (
	turnTicketTTL = 30 * time.Minute
	turnQueueTTL  = time.Hour // lebih lama dari nomor peserta
)

// NewTurnQueue membuat antrean `name` dengan laju `rate` peserta per detik.
// Selama busy() bernilai true, antrean ditahan.
func NewTurnQueue(rdb *redis.Client, name string, rate float64, burst int64, busy func() bool) *TurnQueue {
	return &TurnQueue{rdb: rdb, name: name, rate: rate, burst: burst, busy: busy}
}

func (q *TurnQueue) queueKey() string           { return "exam:" + q.name + ":antre" }
func (q *TurnQueue) ticketKey(id string) string { return "exam:" + q.name + ":nomor:" + id }

// queueScript memajukan nomor yang dilayani (s) menurut waktu yang lewat, lalu
// mengembalikan jarak nomor peserta ke s. s boleh mendahului nomor terakhir
// (n) sebanyak burst, sehingga peserta saat sepi tidak menunggu.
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

func (q *TurnQueue) turn(ctx context.Context, id, take string) Turn {
	hold := "0"
	if q.busy != nil && q.busy() {
		hold = "1"
	}
	ahead, err := queueScript.Run(ctx, q.rdb, []string{q.queueKey(), q.ticketKey(id)},
		q.rate, q.burst, hold, take, turnTicketTTL.Milliseconds(), turnQueueTTL.Milliseconds()).Int64()
	if err != nil || ahead <= 0 {
		// Redis bermasalah: peserta tetap dilayani.
		return Turn{}
	}
	return Turn{Ahead: ahead, Wait: time.Duration(math.Ceil(float64(ahead)/q.rate*1000)) * time.Millisecond}
}

// Enter mengambil nomor antrean, atau melanjutkan nomor yang sudah ada.
func (q *TurnQueue) Enter(ctx context.Context, id string) Turn {
	return q.turn(ctx, id, "1")
}

// Position melihat posisi tanpa mengambil nomor baru.
func (q *TurnQueue) Position(ctx context.Context, id string) Turn {
	return q.turn(ctx, id, "0")
}

// Leave menghapus nomor peserta setelah selesai dilayani.
func (q *TurnQueue) Leave(ctx context.Context, id string) error {
	return q.rdb.Del(ctx, q.ticketKey(id)).Err()
}
