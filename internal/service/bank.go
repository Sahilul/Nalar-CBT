package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
)

// ErrBankLocked dikembalikan bila bank soal dalam keadaan terkunci.
var ErrBankLocked = errors.New("bank soal terkunci")

// BankLimit adalah komposisi soal per tipe pada sebuah bank soal.
type BankLimit struct {
	QuestionType int16   `json:"question_type"`
	MaxQuestions int32   `json:"max_questions"`
	Weight       float64 `json:"weight"`
	// OptionCount adalah jumlah pilihan jawaban bawaan untuk PG dan PGX
	// (opsi awal di editor dan templat Word). Tipe lain mengabaikannya.
	OptionCount int16 `json:"option_count"`
}

// Batas komposisi bank soal. Halaman isi soal menyiapkan satu nomor untuk
// setiap soal di komposisi, jadi angka tanpa batas bisa menghabiskan memori.
const (
	MaxQuestionsPerType = 500
	MaxQuestionsPerBank = 1000
)

// Batas jumlah pilihan jawaban bawaan PG/PGX.
const (
	MinOptionCount     = 2
	MaxOptionCount     = 6
	DefaultOptionCount = 5
)

// LimitOptionCount mengembalikan jumlah pilihan bawaan untuk tipe t di
// komposisi, atau DefaultOptionCount bila tipe itu tidak ada.
func LimitOptionCount(limits []BankLimit, t int16) int {
	for _, l := range limits {
		if l.QuestionType == t && l.OptionCount >= MinOptionCount {
			return int(l.OptionCount)
		}
	}
	return DefaultOptionCount
}

// QuestionBank adalah ringkasan bank soal.
type QuestionBank struct {
	ID          uuid.UUID   `json:"id"`
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	SubjectID   uuid.UUID   `json:"subject_id"`
	SubjectName string      `json:"subject_name"`
	AuthorID    uuid.UUID   `json:"author_id"`
	AuthorName  string      `json:"author_name"`
	Sequence    int32       `json:"sequence"`
	IsLocked    bool        `json:"is_locked"`
	Description string      `json:"description"`
	LimitCount  int64       `json:"limit_count"`
	Limits      []BankLimit `json:"limits,omitempty"`
}

// BankInput adalah masukan pembuatan/perubahan bank soal.
type BankInput struct {
	Code        string
	Name        string
	SubjectID   string
	Sequence    int32
	Description string
	Limits      []BankLimit
}

// BankFilter membatasi daftar bank soal.
type BankFilter struct {
	Q         string
	SubjectID string
	AuthorID  string
}

// BankService mengelola bank soal.
type BankService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewBankService membuat BankService.
func NewBankService(pool *pgxpool.Pool) *BankService {
	return &BankService{q: gen.New(pool), pool: pool}
}

// List mengembalikan daftar bank soal sesuai filter.
func (s *BankService) List(ctx context.Context, f BankFilter) ([]QuestionBank, error) {
	subjectID, err := optionalUUID(f.SubjectID)
	if err != nil {
		return nil, err
	}
	authorID, err := optionalUUID(f.AuthorID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListQuestionBanks(ctx, gen.ListQuestionBanksParams{
		Column1: strings.TrimSpace(f.Q),
		Column2: subjectID,
		Column3: authorID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]QuestionBank, 0, len(rows))
	for _, r := range rows {
		out = append(out, QuestionBank{
			ID:          r.ID,
			Code:        r.Code,
			Name:        r.Name,
			SubjectID:   r.SubjectID,
			SubjectName: r.SubjectName,
			AuthorID:    r.AuthorID,
			AuthorName:  r.AuthorName,
			Sequence:    r.Sequence,
			IsLocked:    r.IsLocked,
			Description: r.Description,
			LimitCount:  r.LimitCount,
		})
	}
	return out, nil
}

// Get mengambil satu bank soal beserta komposisinya.
func (s *BankService) Get(ctx context.Context, id uuid.UUID) (*QuestionBank, error) {
	r, err := s.q.GetQuestionBank(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	b := &QuestionBank{
		ID:          r.ID,
		Code:        r.Code,
		Name:        r.Name,
		SubjectID:   r.SubjectID,
		SubjectName: r.SubjectName,
		AuthorID:    r.AuthorID,
		AuthorName:  r.AuthorName,
		Sequence:    r.Sequence,
		IsLocked:    r.IsLocked,
		Description: r.Description,
		LimitCount:  r.LimitCount,
	}
	limits, err := s.Limits(ctx, id)
	if err != nil {
		return nil, err
	}
	b.Limits = limits
	return b, nil
}

// Limits mengambil komposisi soal per tipe.
func (s *BankService) Limits(ctx context.Context, bankID uuid.UUID) ([]BankLimit, error) {
	rows, err := s.q.ListBankLimits(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make([]BankLimit, 0, len(rows))
	for _, r := range rows {
		out = append(out, BankLimit{
			QuestionType: r.QuestionType,
			MaxQuestions: r.MaxQuestions,
			Weight:       numericToFloat(r.Weight),
			OptionCount:  r.OptionCount,
		})
	}
	return out, nil
}

// Create membuat bank soal baru.
func (s *BankService) Create(ctx context.Context, authorID uuid.UUID, in BankInput) (uuid.UUID, error) {
	if err := validateBank(in); err != nil {
		return uuid.Nil, err
	}
	subjectID, err := uuid.Parse(in.SubjectID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: jurusan/mapel tidak valid", ErrValidation)
	}
	var id uuid.UUID
	err = s.withTx(ctx, func(q *gen.Queries) error {
		row, err := q.CreateQuestionBank(ctx, gen.CreateQuestionBankParams{
			Code:        strings.TrimSpace(in.Code),
			Name:        strings.TrimSpace(in.Name),
			SubjectID:   subjectID,
			AuthorID:    authorID,
			Sequence:    in.Sequence,
			Description: in.Description,
		})
		if err != nil {
			return err
		}
		id = row.ID
		return saveBankLimits(ctx, q, id, in.Limits)
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Update mengubah bank soal.
func (s *BankService) Update(ctx context.Context, id uuid.UUID, in BankInput) error {
	if err := validateBank(in); err != nil {
		return err
	}
	subjectID, err := uuid.Parse(in.SubjectID)
	if err != nil {
		return fmt.Errorf("%w: jurusan/mapel tidak valid", ErrValidation)
	}
	return s.withTx(ctx, func(q *gen.Queries) error {
		if err := q.UpdateQuestionBank(ctx, gen.UpdateQuestionBankParams{
			ID:          id,
			Code:        strings.TrimSpace(in.Code),
			Name:        strings.TrimSpace(in.Name),
			SubjectID:   subjectID,
			Sequence:    in.Sequence,
			Description: in.Description,
		}); err != nil {
			return err
		}
		return saveBankLimits(ctx, q, id, in.Limits)
	})
}

// SetLocked mengunci atau membuka kunci bank soal.
func (s *BankService) SetLocked(ctx context.Context, id uuid.UUID, locked bool) error {
	return s.q.SetQuestionBankLocked(ctx, gen.SetQuestionBankLockedParams{ID: id, IsLocked: locked})
}

// TransferOwner memindahkan kepemilikan bank soal ke pengguna lain.
func (s *BankService) TransferOwner(ctx context.Context, id, authorID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `UPDATE question_banks SET author_id = $2, updated_at = now() WHERE id = $1`, id, authorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrBankInUse menandai bank yang masih dipakai jadwal ujian.
var ErrBankInUse = errors.New("bank soal dipakai jadwal ujian")

// Delete menghapus bank soal. Bank yang dipakai jadwal ujian ditolak dengan
// ErrBankInUse (pesan menyebut kode bank), karena menghapusnya ikut
// menghapus part jadwal dan mengubah nilai peserta.
func (s *BankService) Delete(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	used, err := s.q.ListBanksInSchedules(ctx, ids)
	if err != nil {
		return err
	}
	if len(used) > 0 {
		return fmt.Errorf("%w: %s", ErrBankInUse, strings.Join(used, ", "))
	}
	if err := s.q.DeleteQuestionBanks(ctx, ids); err != nil {
		if IsForeignKeyViolation(err) {
			return fmt.Errorf("%w: soalnya sudah dikoreksi", ErrBankInUse)
		}
		return err
	}
	return nil
}

// BankOp adalah jenis akses ke bank soal untuk CheckAccess.
type BankOp int

// Jenis akses bank soal.
const (
	// BankRead: membuka isi bank (daftar soal, cetak, kunci, statistik).
	BankRead BankOp = iota
	// BankPreview: pratinjau satu soal; guru lain boleh bila bank tidak terkunci.
	BankPreview
	// BankWrite: mengubah isi bank (soal, referensi, import, ubah, hapus).
	// Ditolak selama bank terkunci, juga untuk admin.
	BankWrite
	// BankManage: kunci/buka kunci; pemilik atau peran selain guru.
	BankManage
)

// ErrBankNotOwner menandai guru yang membuka bank milik guru lain.
var ErrBankNotOwner = errors.New("bank soal milik guru lain")

// BankActor adalah pengguna yang mengakses bank soal.
type BankActor struct {
	UserID uuid.UUID
	// OwnOnly: hanya boleh bank miliknya sendiri (peran guru).
	OwnOnly bool
}

// CheckAccess memeriksa akses actor ke bank b untuk op. Guru (OwnOnly) hanya
// boleh bank miliknya, kecuali pratinjau bank yang tidak terkunci. Perubahan
// isi bank terkunci ditolak untuk semua peran; buka kuncinya dulu.
func CheckAccess(b *QuestionBank, actor BankActor, op BankOp) error {
	owner := b.AuthorID == actor.UserID
	if actor.OwnOnly && !owner && !(op == BankPreview && !b.IsLocked) {
		return ErrBankNotOwner
	}
	if op == BankWrite && b.IsLocked {
		return ErrBankLocked
	}
	return nil
}

// Duplicate menyalin bank soal beserta komposisinya.
func (s *BankService) Duplicate(ctx context.Context, id uuid.UUID, authorID uuid.UUID) (uuid.UUID, error) {
	src, err := s.Get(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	code := src.Code + "-copy"
	for i := 2; ; i++ {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM question_banks WHERE code = $1)`, code).Scan(&exists); err != nil {
			return uuid.Nil, err
		}
		if !exists {
			break
		}
		code = fmt.Sprintf("%s-copy%d", src.Code, i)
	}
	return s.Create(ctx, authorID, BankInput{
		Code:        code,
		Name:        src.Name + " (salinan)",
		SubjectID:   src.SubjectID.String(),
		Sequence:    src.Sequence,
		Description: src.Description,
		Limits:      src.Limits,
	})
}

func (s *BankService) withTx(ctx context.Context, fn func(q *gen.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveBankLimits(ctx context.Context, q *gen.Queries, bankID uuid.UUID, limits []BankLimit) error {
	if err := q.DeleteBankLimits(ctx, bankID); err != nil {
		return err
	}
	for _, l := range limits {
		if !question.Type(l.QuestionType).Valid() {
			continue
		}
		if l.MaxQuestions <= 0 && l.Weight <= 0 {
			continue
		}
		if err := q.InsertBankLimit(ctx, gen.InsertBankLimitParams{
			BankID:       bankID,
			QuestionType: l.QuestionType,
			MaxQuestions: l.MaxQuestions,
			Weight:       floatToNumeric(l.Weight),
			OptionCount:  clampOptionCount(l.OptionCount),
		}); err != nil {
			return err
		}
	}
	return nil
}

// optionalUUID mengubah string menjadi uuid.UUID; string kosong menghasilkan uuid.Nil.
func optionalUUID(s string) (uuid.UUID, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: id tidak valid", ErrValidation)
	}
	return id, nil
}

func validateBank(in BankInput) error {
	if strings.TrimSpace(in.Code) == "" {
		return fmt.Errorf("%w: kode wajib diisi", ErrValidation)
	}
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama wajib diisi", ErrValidation)
	}
	if strings.TrimSpace(in.SubjectID) == "" {
		return fmt.Errorf("%w: mata pelajaran wajib dipilih", ErrValidation)
	}
	total := int32(0)
	for _, l := range in.Limits {
		if !question.Type(l.QuestionType).Valid() || l.MaxQuestions <= 0 {
			continue
		}
		if l.MaxQuestions > MaxQuestionsPerType {
			return fmt.Errorf("%w: jumlah soal %s paling banyak %d", ErrValidation, question.Type(l.QuestionType).String(), MaxQuestionsPerType)
		}
		total += l.MaxQuestions
	}
	if total > MaxQuestionsPerBank {
		return fmt.Errorf("%w: total soal dalam satu bank paling banyak %d (sekarang %d)", ErrValidation, MaxQuestionsPerBank, total)
	}
	if total == 0 {
		return fmt.Errorf("%w: komposisi soal wajib diisi, minimal satu tipe dengan jumlah soal lebih dari 0", ErrValidation)
	}
	return nil
}

func clampOptionCount(n int16) int16 {
	switch {
	case n == 0:
		return DefaultOptionCount
	case n < MinOptionCount:
		return MinOptionCount
	case n > MaxOptionCount:
		return MaxOptionCount
	}
	return n
}

// IsForeignKeyViolation melaporkan galat Postgres 23503 (baris masih dirujuk).
func IsForeignKeyViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return pgErr.SQLState() == "23503"
	}
	return false
}
