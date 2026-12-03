package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/richtext"
)

// Jenis support yang didukung.
const (
	SupportKindText  = "text"
	SupportKindImage = "image"
	SupportKindAudio = "audio"
)

// Support adalah referensi/bahan bersama pada sebuah bank soal.
type Support struct {
	ID        uuid.UUID
	BankID    uuid.UUID
	Code      string
	Kind      string
	Name      string
	Content   string
	MediaID   string
	CreatedAt string
	UpdatedAt string
}

// SupportInput adalah masukan pembuatan/perubahan support.
type SupportInput struct {
	Code    string
	Kind    string
	Name    string
	Content string
	MediaID string
}

// SupportService mengelola referensi/supports bank soal.
type SupportService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewSupportService membuat SupportService.
func NewSupportService(pool *pgxpool.Pool) *SupportService {
	return &SupportService{q: gen.New(pool), pool: pool}
}

// List mengembalikan semua support pada sebuah bank.
func (s *SupportService) List(ctx context.Context, bankID uuid.UUID) ([]Support, error) {
	rows, err := s.q.ListSupports(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make([]Support, 0, len(rows))
	for _, r := range rows {
		out = append(out, supportFromRow(r))
	}
	return out, nil
}

// Get mengambil satu support.
func (s *SupportService) Get(ctx context.Context, id uuid.UUID) (*Support, error) {
	r, err := s.q.GetSupport(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	sp := supportFromRow(r)
	return &sp, nil
}

// Create menyimpan support baru. Kode kosong diisi otomatis.
func (s *SupportService) Create(ctx context.Context, bankID uuid.UUID, in SupportInput) (uuid.UUID, error) {
	in, err := normalizeSupportInput(in)
	if err != nil {
		return uuid.Nil, err
	}
	if in.Code == "" {
		next, err := s.q.NextSupportCode(ctx, bankID)
		if err != nil {
			return uuid.Nil, err
		}
		in.Code = nextSupportCode(next)
	}
	row, err := s.q.CreateSupport(ctx, gen.CreateSupportParams{
		BankID:  bankID,
		Code:    in.Code,
		Kind:    in.Kind,
		Name:    in.Name,
		Content: in.Content,
		MediaID: supportMediaArg(in.MediaID),
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, fmt.Errorf("%w: kode %q sudah dipakai", ErrValidation, in.Code)
		}
		return uuid.Nil, err
	}
	return row.ID, nil
}

// Update mengubah support id milik bank bankID.
func (s *SupportService) Update(ctx context.Context, bankID, id uuid.UUID, in SupportInput) error {
	in, err := normalizeSupportInput(in)
	if err != nil {
		return err
	}
	if in.Code == "" {
		return fmt.Errorf("%w: kode wajib diisi", ErrValidation)
	}
	_, err = s.q.UpdateSupport(ctx, gen.UpdateSupportParams{
		ID:      id,
		BankID:  bankID,
		Code:    in.Code,
		Kind:    in.Kind,
		Name:    in.Name,
		Content: in.Content,
		MediaID: supportMediaArg(in.MediaID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if IsUniqueViolation(err) {
			return fmt.Errorf("%w: kode %q sudah dipakai", ErrValidation, in.Code)
		}
		return err
	}
	return nil
}

// Delete menghapus support terpilih pada bank bankID.
func (s *SupportService) Delete(ctx context.Context, bankID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: tidak ada support dipilih", ErrValidation)
	}
	return s.q.DeleteSupports(ctx, gen.DeleteSupportsParams{BankID: bankID, Ids: ids})
}

// UsedCount menghitung berapa soal yang merujuk sebuah support.
func (s *SupportService) UsedCount(ctx context.Context, id uuid.UUID) (int, error) {
	rows, err := s.q.ListSupportQuestions(ctx, id)
	if err != nil {
		return 0, err
	}
	return len(rows), nil
}

// ForQuestion mengembalikan support yang dirujuk sebuah soal.
func (s *SupportService) ForQuestion(ctx context.Context, questionID uuid.UUID) ([]Support, error) {
	rows, err := s.q.ListQuestionSupports(ctx, questionID)
	if err != nil {
		return nil, err
	}
	out := make([]Support, 0, len(rows))
	for _, r := range rows {
		out = append(out, supportFromRow(r))
	}
	return out, nil
}

// SetQuestionSupports mengganti daftar support yang dirujuk sebuah soal.
func (s *SupportService) SetQuestionSupports(ctx context.Context, questionID uuid.UUID, supportIDs []uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.ClearQuestionSupports(ctx, questionID); err != nil {
		return err
	}
	for _, sid := range supportIDs {
		if err := q.AddQuestionSupport(ctx, gen.AddQuestionSupportParams{QuestionID: questionID, SupportID: sid}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func supportFromRow(r gen.Support) Support {
	mediaID := ""
	if r.MediaID.Valid {
		mediaID = uuid.UUID(r.MediaID.Bytes).String()
	}
	return Support{
		ID:        r.ID,
		BankID:    r.BankID,
		Code:      r.Code,
		Kind:      r.Kind,
		Name:      r.Name,
		Content:   r.Content,
		MediaID:   mediaID,
		CreatedAt: r.CreatedAt.Format("2006-01-02 15:04"),
		UpdatedAt: r.UpdatedAt.Format("2006-01-02 15:04"),
	}
}

func supportMediaArg(raw string) pgtype.UUID {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return pgtype.UUID{}
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func normalizeSupportInput(in SupportInput) (SupportInput, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Name = strings.TrimSpace(in.Name)
	in.Content = richtext.Normalize(in.Content)
	in.MediaID = strings.TrimSpace(in.MediaID)
	switch in.Kind {
	case SupportKindText, SupportKindImage, SupportKindAudio:
	default:
		return in, fmt.Errorf("%w: jenis support harus text, image, atau audio", ErrValidation)
	}
	if in.Name == "" {
		return in, fmt.Errorf("%w: nama support wajib diisi", ErrValidation)
	}
	if in.Kind == SupportKindText && in.Content == "" {
		return in, fmt.Errorf("%w: isi bacaan wajib diisi", ErrValidation)
	}
	if in.Kind != SupportKindText && in.MediaID == "" {
		return in, fmt.Errorf("%w: media wajib dipilih untuk support gambar/audio", ErrValidation)
	}
	return in, nil
}

// nextSupportCode membuat kode berurutan S01, S02, ... dari kode terakhir.
func nextSupportCode(last any) string {
	prev := 0
	switch v := last.(type) {
	case string:
		if n, err := fmt.Sscanf(v, "S%d", &prev); err != nil || n != 1 {
			prev = 0
		}
	case []byte:
		if n, err := fmt.Sscanf(string(v), "S%d", &prev); err != nil || n != 1 {
			prev = 0
		}
	}
	return fmt.Sprintf("S%02d", prev+1)
}
