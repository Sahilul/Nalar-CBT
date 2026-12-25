package exam

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrAnswersLocked dikembalikan bila attempt sudah diserahkan sehingga
// jawaban tidak boleh berubah lagi.
var ErrAnswersLocked = errors.New("exam: jawaban attempt sudah dikunci")

// ErrStaleAnswer dikembalikan bila klien mengirim jawaban yang lebih lama
// daripada yang sudah tersimpan (urutan jaringan tertukar).
var ErrStaleAnswer = errors.New("exam: jawaban lebih lama dari yang tersimpan")

// AnswerTTL adalah masa simpan cache jawaban attempt di Redis. Cache ini
// menjadi sumber kebenaran selama ujian berlangsung; Postgres menyusul lewat
// worker autosave.
const AnswerTTL = 24 * time.Hour

func answersKey(attemptID string) string  { return "exam:ans:" + attemptID }
func versionsKey(attemptID string) string { return "exam:ansver:" + attemptID }
func lockKey(attemptID string) string     { return "exam:anslock:" + attemptID }

// saveAnswerScript menyimpan jawaban secara atomik:
//  1. tolak bila versi klien tidak lebih baru dari versi klien tersimpan,
//     kecuali entrinya sama persis: go-redis mengirim ulang skrip bila
//     koneksinya putus setelah skrip dijalankan;
//  2. tetapkan versi server per soal = max(versi sebelumnya + 1, waktu server ms)
//     sehingga tetap monoton dan sebanding dengan data lama (Date.now klien);
//  3. simpan entri terbaru di hash attempt;
//  4. dorong entri ke stream autosave untuk ditulis ke Postgres.
//
// KEYS: answers, versions, stream, lock.
// ARGV: qid, clientVersion, data, ttlSec, maxlen, nowMs.
var saveAnswerScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[4]) == 1 then
  return -2
end
local cv = tonumber(ARGV[2])
local prev = tonumber(redis.call('HGET', KEYS[2], 'c:' .. ARGV[1]) or '-1')
local sv = tonumber(redis.call('HGET', KEYS[2], 'v:' .. ARGV[1]) or '0')
if cv == prev and redis.call('HGET', KEYS[1], ARGV[1]) == ARGV[3] then
  return sv
end
if cv <= prev then
  return -1
end
local v = tonumber(ARGV[6])
if v <= sv then
  v = sv + 1
end
redis.call('HSET', KEYS[2], 'c:' .. ARGV[1], ARGV[2])
redis.call('HSET', KEYS[2], 'v:' .. ARGV[1], v)
redis.call('HSET', KEYS[1], ARGV[1], ARGV[3])
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('EXPIRE', KEYS[2], ARGV[4])
redis.call('XADD', KEYS[3], 'MAXLEN', '~', ARGV[5], '*', 'data', ARGV[3], 'v', v)
return v
`)

// SaveAnswer menyimpan jawaban ke cache Redis dan stream autosave. Versi
// yang dikembalikan ditetapkan server (monoton per soal); e.Version adalah
// nomor urut klien yang hanya dipakai menolak kiriman yang tertukar urutan.
func (s *Store) SaveAnswer(ctx context.Context, e AutosaveEntry) (int64, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
	v, err := saveAnswerScript.Run(ctx, s.rdb,
		[]string{answersKey(e.AttemptID), versionsKey(e.AttemptID), StreamKey, lockKey(e.AttemptID)},
		e.QuestionID, e.Version, string(raw), int(AnswerTTL.Seconds()), 100000, time.Now().UnixMilli(),
	).Int64()
	if err != nil {
		return 0, err
	}
	switch {
	case v == -2:
		return 0, ErrAnswersLocked
	case v < 0:
		return 0, ErrStaleAnswer
	}
	return v, nil
}

// ListCachedAnswers mengambil jawaban terbaru attempt dari cache Redis,
// dengan Version berisi versi server.
func (s *Store) ListCachedAnswers(ctx context.Context, attemptID string) (map[string]AutosaveEntry, error) {
	pipe := s.rdb.Pipeline()
	ansCmd := pipe.HGetAll(ctx, answersKey(attemptID))
	verCmd := pipe.HGetAll(ctx, versionsKey(attemptID))
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	vers := verCmd.Val()
	out := make(map[string]AutosaveEntry, len(ansCmd.Val()))
	for qid, raw := range ansCmd.Val() {
		var e AutosaveEntry
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			continue
		}
		if v, err := strconv.ParseInt(vers["v:"+qid], 10, 64); err == nil {
			e.Version = v
		}
		out[qid] = e
	}
	return out, nil
}

// LockAnswers mengunci jawaban attempt (dipanggil saat attempt diserahkan).
func (s *Store) LockAnswers(ctx context.Context, attemptID string) error {
	return s.rdb.Set(ctx, lockKey(attemptID), "1", AnswerTTL).Err()
}

// UnlockAnswers membuka kunci jawaban (dipakai bila penyerahan batal disimpan).
func (s *Store) UnlockAnswers(ctx context.Context, attemptID string) error {
	return s.rdb.Del(ctx, lockKey(attemptID)).Err()
}

// resetSeqScript menghapus semua nomor urut klien (`c:<qid>`) satu attempt,
// sedangkan versi server (`v:<qid>`) tetap.
var resetSeqScript = redis.NewScript(`
local n = 0
for _, f in ipairs(redis.call('HKEYS', KEYS[1])) do
  if string.sub(f, 1, 2) == 'c:' then
    redis.call('HDEL', KEYS[1], f)
    n = n + 1
  end
end
return n
`)

// ResetClientSeq menghapus nomor urut klien per soal. Dipanggil saat attempt
// dilanjutkan di perangkat lain: nomor urut berasal dari jam perangkat, jadi
// perangkat baru yang jamnya lebih lambat tidak boleh dianggap basi.
func (s *Store) ResetClientSeq(ctx context.Context, attemptID string) error {
	return resetSeqScript.Run(ctx, s.rdb, []string{versionsKey(attemptID)}).Err()
}

// ClearAnswers menghapus cache dan kunci jawaban attempt (dipakai saat reset).
func (s *Store) ClearAnswers(ctx context.Context, attemptID string) error {
	return s.rdb.Del(ctx, answersKey(attemptID), versionsKey(attemptID), lockKey(attemptID)).Err()
}
