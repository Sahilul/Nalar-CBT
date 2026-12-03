package service

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
)

// Token ujian global (docs/spec/token-global.md): satu token untuk semua
// jadwal yang wajib token. Mode otomatis berganti tiap N menit; mode manual
// (N = 0) berganti hanya lewat tombol. Token sebelumnya diterima selama satu
// interval setelah diganti (masa tenggang).

// tokenGraceManual adalah masa tenggang pada mode manual.
const tokenGraceManual = 15 * time.Minute

// ExamToken adalah satu token ujian global.
type ExamToken struct {
	ID            uuid.UUID
	Value         string
	Kind          string // auto, manual
	CreatedByName string
	StartsAt      time.Time
	EndsAt        *time.Time
	ReplacedAt    *time.Time
	RevokedAt     *time.Time
	UsedCount     int32
}

// TokenState adalah keadaan token saat ini untuk halaman Token.
type TokenState struct {
	Active      *ExamToken
	Previous    *ExamToken // token sebelumnya yang masih dalam masa tenggang
	GraceUntil  *time.Time
	IntervalMin int
	NextAt      *time.Time // pergantian otomatis berikutnya; nil pada mode manual
}

// tokenStore adalah akses data token; diganti versi memori di uji unit.
type tokenStore interface {
	lock(ctx context.Context) error
	active(ctx context.Context) (*ExamToken, error)
	previous(ctx context.Context) (*ExamToken, error)
	find(ctx context.Context, value string) (*ExamToken, error)
	insert(ctx context.Context, t ExamToken, by uuid.UUID) (*ExamToken, error)
	markReplaced(ctx context.Context, id uuid.UUID, at time.Time) error
	revokeAll(ctx context.Context) (int64, error)
	incUse(ctx context.Context, id uuid.UUID) error
}

// TokenService mengelola token ujian global.
type TokenService struct {
	pool     *pgxpool.Pool
	interval func(ctx context.Context) int // menit; 0 = manual
	now      func() time.Time
	// tx menjalankan fn dalam satu transaksi; lock=true mengambil kunci
	// pergantian token. Uji unit menggantinya dengan penyimpanan memori.
	tx func(ctx context.Context, lock bool, fn func(tokenStore) error) error
}

// NewTokenService membuat service token. interval membaca setting
// security.token_interval_min.
func NewTokenService(pool *pgxpool.Pool, interval func(ctx context.Context) int) *TokenService {
	s := &TokenService{pool: pool, interval: interval, now: time.Now}
	s.tx = s.pgTx
	return s
}

func (s *TokenService) pgTx(ctx context.Context, lock bool, fn func(tokenStore) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	st := pgTokenStore{q: gen.New(tx)}
	if lock {
		if err := st.lock(ctx); err != nil {
			return err
		}
	}
	if err := fn(st); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *TokenService) intervalDur(ctx context.Context) time.Duration {
	n := s.interval(ctx)
	if n < 0 {
		n = 0
	}
	return time.Duration(n) * time.Minute
}

// graceFor adalah panjang masa tenggang token sebelumnya.
func graceFor(iv time.Duration) time.Duration {
	if iv > 0 {
		return iv
	}
	return tokenGraceManual
}

// effectiveEnd adalah akhir token aktif menurut interval saat ini. Mode
// manual: tidak berakhir. Token tanpa akhir (dibuat di mode manual) yang
// kemudian dipakai di mode otomatis berakhir StartsAt + interval.
func effectiveEnd(t *ExamToken, iv time.Duration) *time.Time {
	if iv <= 0 {
		return nil
	}
	if t.EndsAt != nil {
		return t.EndsAt
	}
	e := t.StartsAt.Add(iv)
	return &e
}

// rotate membuat token otomatis berikutnya bila token aktif sudah habis.
// Jadwal pergantian tetap (akhir lama + k x interval) supaya hitung mundur
// di semua layar sama, walau tidak ada yang membuka halaman beberapa saat.
func (s *TokenService) rotate(ctx context.Context, st tokenStore, iv time.Duration, now time.Time) (*ExamToken, error) {
	act, err := st.active(ctx)
	if err != nil || act == nil {
		return act, err
	}
	end := effectiveEnd(act, iv)
	if end == nil || now.Before(*end) {
		return act, nil
	}
	k := now.Sub(*end) / iv
	start := end.Add(k * iv)
	if err := st.markReplaced(ctx, act.ID, *end); err != nil {
		return nil, err
	}
	value, err := newTokenValue(act.Value)
	if err != nil {
		return nil, err
	}
	stop := start.Add(iv)
	return st.insert(ctx, ExamToken{Value: value, Kind: "auto", StartsAt: start, EndsAt: &stop}, uuid.Nil)
}

// State mengembalikan token aktif (berganti dulu bila sudah habis) dan
// token sebelumnya yang masih dalam masa tenggang. Kunci pergantian hanya
// diambil saat token memang harus diganti, supaya peserta yang memulai
// ujian bersamaan tidak saling menunggu.
func (s *TokenService) State(ctx context.Context) (TokenState, error) {
	iv := s.intervalDur(ctx)
	now := s.now()
	st := TokenState{IntervalMin: int(iv / time.Minute)}
	var act, prev *ExamToken
	read := func(store tokenStore) error {
		var err error
		if act, err = store.active(ctx); err != nil {
			return err
		}
		prev, err = store.previous(ctx)
		return err
	}
	if err := s.tx(ctx, false, read); err != nil {
		return st, err
	}
	if act != nil {
		if end := effectiveEnd(act, iv); end != nil && !now.Before(*end) {
			err := s.tx(ctx, true, func(store tokenStore) error {
				if _, err := s.rotate(ctx, store, iv, now); err != nil {
					return err
				}
				return read(store)
			})
			if err != nil {
				return st, err
			}
		}
	}
	st.Active = act
	if act != nil {
		st.NextAt = effectiveEnd(act, iv)
	}
	if prev != nil && prev.ReplacedAt != nil {
		until := prev.ReplacedAt.Add(graceFor(iv))
		if now.Before(until) {
			st.Previous, st.GraceUntil = prev, &until
		}
	}
	return st, nil
}

// Accept memeriksa token dari peserta: token aktif, atau token sebelumnya
// selama masa tenggang. Mengembalikan ID token untuk hitungan pemakaian.
func (s *TokenService) Accept(ctx context.Context, value string) (uuid.UUID, error) {
	v := strings.ToUpper(strings.TrimSpace(value))
	if v == "" {
		return uuid.Nil, ErrTokenInvalid
	}
	state, err := s.State(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if state.Active != nil && state.Active.Value == v {
		return state.Active.ID, nil
	}
	if state.Previous != nil && state.Previous.Value == v {
		return state.Previous.ID, nil
	}
	var found *ExamToken
	err = s.tx(ctx, false, func(store tokenStore) error {
		found, err = store.find(ctx, v)
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	if found != nil && found.RevokedAt == nil {
		return uuid.Nil, ErrTokenExpired
	}
	return uuid.Nil, ErrTokenInvalid
}

// Create membuat token baru sekarang (tombol). Token aktif menjadi token
// sebelumnya dan masuk masa tenggang.
func (s *TokenService) Create(ctx context.Context, by uuid.UUID) (*ExamToken, error) {
	iv := s.intervalDur(ctx)
	now := s.now()
	var out *ExamToken
	err := s.tx(ctx, true, func(store tokenStore) error {
		act, err := store.active(ctx)
		if err != nil {
			return err
		}
		avoid := ""
		if act != nil {
			avoid = act.Value
			// Token yang sudah lewat akhirnya (belum sempat diganti otomatis)
			// diganti pada akhir aslinya, bukan sekarang, supaya tidak hidup
			// lagi dengan masa tenggang baru.
			at := now
			if end := effectiveEnd(act, iv); end != nil && end.Before(now) {
				at = *end
			}
			if err := store.markReplaced(ctx, act.ID, at); err != nil {
				return err
			}
		}
		value, err := newTokenValue(avoid)
		if err != nil {
			return err
		}
		t := ExamToken{Value: value, Kind: "manual", StartsAt: now}
		if iv > 0 {
			e := now.Add(iv)
			t.EndsAt = &e
		}
		out, err = store.insert(ctx, t, by)
		return err
	})
	return out, err
}

// Revoke mencabut token aktif dan token sebelumnya. Jadwal wajib token tidak
// bisa dimulai sampai token baru dibuat; pergantian otomatis ikut berhenti.
func (s *TokenService) Revoke(ctx context.Context) error {
	return s.tx(ctx, true, func(store tokenStore) error {
		_, err := store.revokeAll(ctx)
		return err
	})
}

// CountUse menambah hitungan pemakaian token (best effort).
func (s *TokenService) CountUse(ctx context.Context, id uuid.UUID) {
	if id == uuid.Nil {
		return
	}
	_ = s.tx(ctx, false, func(store tokenStore) error { return store.incUse(ctx, id) })
}

// TokenLog adalah satu baris riwayat token.
type TokenLog struct {
	ExamToken
	Status string // aktif, tenggang, habis, dicabut
}

// History mengembalikan riwayat token terbaru beserta statusnya.
func (s *TokenService) History(ctx context.Context, limit, offset int32) ([]TokenLog, int64, error) {
	state, err := s.State(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := gen.New(s.pool)
	rows, err := q.ListExamTokens(ctx, gen.ListExamTokensParams{Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	total, err := q.CountExamTokens(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]TokenLog, 0, len(rows))
	for _, r := range rows {
		t := fromGenToken(gen.ExamToken{ID: r.ID, Token: r.Token, Kind: r.Kind, CreatedBy: r.CreatedBy,
			StartsAt: r.StartsAt, EndsAt: r.EndsAt, ReplacedAt: r.ReplacedAt, RevokedAt: r.RevokedAt, UsedCount: r.UsedCount})
		t.CreatedByName = r.CreatedByName
		l := TokenLog{ExamToken: *t, Status: "habis"}
		switch {
		case t.RevokedAt != nil:
			l.Status = "dicabut"
		case state.Active != nil && state.Active.ID == t.ID:
			l.Status = "aktif"
		case state.Previous != nil && state.Previous.ID == t.ID:
			l.Status = "tenggang"
		}
		out = append(out, l)
	}
	return out, total, nil
}

// newTokenValue membuat token 6 karakter tanpa huruf/angka yang mirip,
// berbeda dari avoid.
func newTokenValue(avoid string) (string, error) {
	const alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	for {
		out := make([]byte, 6)
		for i := range out {
			idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if err != nil {
				return "", err
			}
			out[i] = alphabet[idx.Int64()]
		}
		if string(out) != avoid {
			return string(out), nil
		}
	}
}

// Penyimpanan PostgreSQL.

type pgTokenStore struct{ q *gen.Queries }

func fromGenToken(r gen.ExamToken) *ExamToken {
	t := &ExamToken{ID: r.ID, Value: r.Token, Kind: r.Kind, StartsAt: r.StartsAt, UsedCount: r.UsedCount}
	t.EndsAt = timePtr(r.EndsAt)
	t.ReplacedAt = timePtr(r.ReplacedAt)
	t.RevokedAt = timePtr(r.RevokedAt)
	return t
}

func tsOf(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func oneToken(r gen.ExamToken, err error) (*ExamToken, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return fromGenToken(r), nil
}

func (p pgTokenStore) lock(ctx context.Context) error { return p.q.LockExamTokens(ctx) }
func (p pgTokenStore) active(ctx context.Context) (*ExamToken, error) {
	return oneToken(p.q.GetActiveExamToken(ctx))
}
func (p pgTokenStore) previous(ctx context.Context) (*ExamToken, error) {
	return oneToken(p.q.GetPreviousExamToken(ctx))
}
func (p pgTokenStore) find(ctx context.Context, value string) (*ExamToken, error) {
	return oneToken(p.q.FindExamToken(ctx, value))
}
func (p pgTokenStore) insert(ctx context.Context, t ExamToken, by uuid.UUID) (*ExamToken, error) {
	return oneToken(p.q.InsertExamToken(ctx, gen.InsertExamTokenParams{
		Token: t.Value, Kind: t.Kind, CreatedBy: pgtype.UUID{Bytes: by, Valid: by != uuid.Nil},
		StartsAt: t.StartsAt, EndsAt: tsOf(t.EndsAt),
	}))
}
func (p pgTokenStore) markReplaced(ctx context.Context, id uuid.UUID, at time.Time) error {
	return p.q.MarkExamTokenReplaced(ctx, gen.MarkExamTokenReplacedParams{ID: id, ReplacedAt: tsOf(&at)})
}
func (p pgTokenStore) revokeAll(ctx context.Context) (int64, error) { return p.q.RevokeExamTokens(ctx) }
func (p pgTokenStore) incUse(ctx context.Context, id uuid.UUID) error {
	return p.q.IncrementExamTokenUse(ctx, id)
}
