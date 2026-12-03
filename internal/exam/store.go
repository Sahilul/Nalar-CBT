// Package exam menyimpan state ujian di Redis: paket soal, sesi peserta,
// dan antrian autosave.
package exam

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrNotFound dikembalikan bila data tidak ada di Redis.
var ErrNotFound = errors.New("exam: data tidak ditemukan")

// Paket adalah paket soal satu jadwal yang sudah siap dikirim ke klien.
type Paket struct {
	ScheduleID string      `json:"schedule_id"`
	Parts      []PaketPart `json:"parts"`
	BuiltAt    time.Time   `json:"built_at"`
}

// PaketPart adalah satu part (bank soal) dalam paket.
type PaketPart struct {
	Index     int             `json:"index"`
	BankID    string          `json:"bank_id"`
	BankName  string          `json:"bank_name"`
	Weight    float64         `json:"weight"`
	Questions []PaketQuestion `json:"questions"`
}

// PaketQuestion adalah satu soal dalam paket.
type PaketQuestion struct {
	ID      string          `json:"id"`
	Type    int16           `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Store membungkus akses Redis untuk mesin ujian.
type Store struct {
	rdb *redis.Client
}

// NewStore membuat Store.
func NewStore(rdb *redis.Client) *Store {
	return &Store{rdb: rdb}
}

func paketKey(scheduleID string) string { return "exam:paket:" + scheduleID }

// NewToken membuat token sesi peserta acak.
func (s *Store) NewToken() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// SavePaket menyimpan paket soal terkompresi gzip.
func (s *Store) SavePaket(ctx context.Context, p Paket, ttl time.Duration) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return s.rdb.Set(ctx, paketKey(p.ScheduleID), buf.Bytes(), ttl).Err()
}

// GetPaket mengambil paket soal dan mendekompresinya.
func (s *Store) GetPaket(ctx context.Context, scheduleID string) (Paket, error) {
	raw, err := s.rdb.Get(ctx, paketKey(scheduleID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Paket{}, ErrNotFound
	}
	if err != nil {
		return Paket{}, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return Paket{}, err
	}
	defer zr.Close()
	data, err := io.ReadAll(zr)
	if err != nil {
		return Paket{}, err
	}
	var p Paket
	if err := json.Unmarshal(data, &p); err != nil {
		return Paket{}, err
	}
	return p, nil
}

// InvalidatePaket menghapus paket soal satu jadwal.
func (s *Store) InvalidatePaket(ctx context.Context, scheduleIDs ...string) error {
	if len(scheduleIDs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(scheduleIDs))
	for _, id := range scheduleIDs {
		keys = append(keys, paketKey(id))
	}
	return s.rdb.Del(ctx, keys...).Err()
}

// Session adalah sesi peserta yang login.
type Session struct {
	AttemptID  string    `json:"attempt_id"`
	ScheduleID string    `json:"schedule_id"`
	StudentID  string    `json:"student_id"`
	ExamNo     string    `json:"exam_no"`
	Name       string    `json:"name"`
	Token      string    `json:"token"`
	IssuedAt   time.Time `json:"issued_at"`
}

func sessionKey(token string) string { return "exam:sess:" + token }

// studentSessionsKey adalah set token sesi milik satu siswa.
func studentSessionsKey(studentID string) string { return "exam:sess:student:" + studentID }

// SaveSession menyimpan sesi peserta.
func (s *Store) SaveSession(ctx context.Context, token string, sess Session, ttl time.Duration) error {
	raw, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, sessionKey(token), raw, ttl)
	if sess.StudentID != "" {
		key := studentSessionsKey(sess.StudentID)
		pipe.SAdd(ctx, key, token)
		pipe.Expire(ctx, key, ttl)
	}
	_, err = pipe.Exec(ctx)
	return err
}

// GetSession mengambil sesi peserta.
func (s *Store) GetSession(ctx context.Context, token string) (Session, error) {
	raw, err := s.rdb.Get(ctx, sessionKey(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	var sess Session
	if err := json.Unmarshal(raw, &sess); err != nil {
		return Session{}, err
	}
	return sess, nil
}

// DeleteSession menghapus sesi peserta (logout).
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, sessionKey(token)).Err()
}

// DeleteStudentSessions menghapus semua sesi milik satu siswa.
// Mengembalikan jumlah sesi yang dihapus.
func (s *Store) DeleteStudentSessions(ctx context.Context, studentID string) (int, error) {
	key := studentSessionsKey(studentID)
	tokens, err := s.rdb.SMembers(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if len(tokens) == 0 {
		return 0, nil
	}
	pipe := s.rdb.TxPipeline()
	for _, t := range tokens {
		pipe.Del(ctx, sessionKey(t))
	}
	pipe.Del(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return len(tokens), nil
}

// HasActiveSession melaporkan apakah peserta masih punya sesi login yang hidup.
// Token basi di set dibersihkan sekalian.
func (s *Store) HasActiveSession(ctx context.Context, studentID string) (bool, error) {
	key := studentSessionsKey(studentID)
	tokens, err := s.rdb.SMembers(ctx, key).Result()
	if err != nil {
		return false, err
	}
	active := false
	for _, t := range tokens {
		n, err := s.rdb.Exists(ctx, sessionKey(t)).Result()
		if err != nil {
			return false, err
		}
		if n > 0 {
			active = true
		} else {
			s.rdb.SRem(ctx, key, t)
		}
	}
	return active, nil
}

// DeleteAllStudentSessions menghapus sesi login seluruh peserta.
func (s *Store) DeleteAllStudentSessions(ctx context.Context) (int, error) {
	total := 0
	iter := s.rdb.Scan(ctx, 0, studentSessionsKey("*"), 200).Iterator()
	for iter.Next(ctx) {
		id := strings.TrimPrefix(iter.Val(), studentSessionsKey(""))
		n, err := s.DeleteStudentSessions(ctx, id)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, iter.Err()
}

// AutosaveEntry adalah satu entri autosave jawaban.
type AutosaveEntry struct {
	AttemptID  string          `json:"attempt_id"`
	QuestionID string          `json:"question_id"`
	PartIndex  int             `json:"part_index"`
	Answer     json.RawMessage `json:"answer"`
	Doubtful   bool            `json:"doubtful"`
	Version    int64           `json:"version"`
	At         time.Time       `json:"at"`
}

// StreamKey adalah nama Redis Stream untuk autosave.
const StreamKey = "exam:autosave"

// StreamGroup adalah nama consumer group autosave.
const StreamGroup = "autosave-workers"

// PushAutosave menambahkan entri autosave ke Redis Stream.
func (s *Store) PushAutosave(ctx context.Context, e AutosaveEntry) error {
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamKey,
		MaxLen: 100000,
		Approx: true,
		Values: map[string]any{"data": string(raw)},
	}).Err()
}

// EnsureGroup membuat consumer group bila belum ada.
func (s *Store) EnsureGroup(ctx context.Context) error {
	err := s.rdb.XGroupCreateMkStream(ctx, StreamKey, StreamGroup, "0").Err()
	if err != nil && !isBusyGroup(err) {
		return err
	}
	return nil
}

func isBusyGroup(err error) bool {
	return err != nil && bytes.Contains([]byte(err.Error()), []byte("BUSYGROUP"))
}

// ReadAutosave membaca batch entri autosave untuk consumer.
func (s *Store) ReadAutosave(ctx context.Context, consumer string, count int64, block time.Duration) ([]redis.XMessage, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    StreamGroup,
		Consumer: consumer,
		Streams:  []string{StreamKey, ">"},
		Count:    count,
		Block:    block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, nil
	}
	return res[0].Messages, nil
}

// ClaimStaleAutosave mengambil alih entri yang sudah terbaca tapi belum di-ack
// selama minIdle (consumer lama mati atau simpan ke Postgres gagal). next
// adalah posisi lanjutan; "0-0" berarti seluruh antrean tertunda sudah dilalui.
func (s *Store) ClaimStaleAutosave(ctx context.Context, consumer string, minIdle time.Duration, start string, count int64) ([]redis.XMessage, string, error) {
	msgs, next, err := s.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   StreamKey,
		Group:    StreamGroup,
		Consumer: consumer,
		MinIdle:  minIdle,
		Start:    start,
		Count:    count,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, "0-0", nil
	}
	return msgs, next, err
}

// DeadStreamKey menampung entri autosave yang terus gagal disimpan, supaya
// tidak diulang selamanya tapi datanya tetap ada untuk diperiksa.
const DeadStreamKey = "exam:autosave:dead"

// DeadLetterAutosave memindahkan entri yang sudah dikirim ulang paling
// sedikit maxDeliveries kali ke DeadStreamKey lalu meng-ack-nya. Mengembalikan
// jumlah entri yang dipindahkan.
func (s *Store) DeadLetterAutosave(ctx context.Context, msgs []redis.XMessage, maxDeliveries int64) (int, error) {
	moved := 0
	for _, m := range msgs {
		pend, err := s.rdb.XPendingExt(ctx, &redis.XPendingExtArgs{
			Stream: StreamKey, Group: StreamGroup, Start: m.ID, End: m.ID, Count: 1,
		}).Result()
		if err != nil {
			return moved, err
		}
		if len(pend) == 0 || pend[0].RetryCount < maxDeliveries {
			continue
		}
		values := make(map[string]any, len(m.Values)+1)
		for k, v := range m.Values {
			values[k] = v
		}
		values["src"] = m.ID
		pipe := s.rdb.TxPipeline()
		pipe.XAdd(ctx, &redis.XAddArgs{Stream: DeadStreamKey, MaxLen: 100000, Approx: true, Values: values})
		pipe.XAck(ctx, StreamKey, StreamGroup, m.ID)
		if _, err := pipe.Exec(ctx); err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}

// AckAutosave mengakui entri sudah diproses.
func (s *Store) AckAutosave(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.rdb.XAck(ctx, StreamKey, StreamGroup, ids...).Err()
}

// ParseAutosave mengubah payload stream menjadi AutosaveEntry.
func ParseAutosave(msg redis.XMessage) (AutosaveEntry, error) {
	raw, ok := msg.Values["data"].(string)
	if !ok {
		return AutosaveEntry{}, fmt.Errorf("exam: payload autosave tidak valid")
	}
	var e AutosaveEntry
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		return AutosaveEntry{}, err
	}
	// Versi server (dari SaveAnswer) menggantikan nomor urut klien.
	if v, ok := msg.Values["v"].(string); ok {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			e.Version = n
		}
	}
	return e, nil
}
