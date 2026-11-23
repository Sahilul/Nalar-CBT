package service

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
)

// Blueprint adalah kompetensi (kisi-kisi) beserta ringkasan item.
type Blueprint struct {
	ID          uuid.UUID
	Code        string
	Name        string
	SubjectID   string
	SubjectName string
	Description string
	IsActive    bool
	ItemCount   int64
}

// BlueprintItem adalah satu baris kisi-kisi.
type BlueprintItem struct {
	ID            uuid.UUID
	Code          string
	Name          string
	QuestionType  int16
	QuestionCount int32
	Point         float64
	WrongPoint    float64
	Part          int16
	Sequence      int32
}

// BlueprintInput adalah data form kompetensi.
type BlueprintInput struct {
	Code        string
	Name        string
	SubjectID   string
	Description string
	IsActive    bool
}

// BlueprintItemInput adalah data form item kisi-kisi.
type BlueprintItemInput struct {
	Code          string
	Name          string
	QuestionType  int16
	QuestionCount int32
	Point         float64
	WrongPoint    float64
	Part          int16
	Sequence      int32
}

// BlueprintService mengelola kompetensi dan itemnya.
type BlueprintService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewBlueprintService membuat service kompetensi.
func NewBlueprintService(pool *pgxpool.Pool) *BlueprintService {
	return &BlueprintService{q: gen.New(pool), pool: pool}
}

// List mengembalikan kompetensi sesuai filter pencarian.
func (s *BlueprintService) List(ctx context.Context, q string) ([]Blueprint, error) {
	rows, err := s.q.ListBlueprints(ctx, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]Blueprint, 0, len(rows))
	for _, r := range rows {
		b := Blueprint{
			ID:          r.ID,
			Code:        r.Code,
			Name:        r.Name,
			Description: r.Description,
			IsActive:    r.IsActive,
			ItemCount:   r.ItemCount,
		}
		if r.SubjectID.Valid {
			b.SubjectID = uuid.UUID(r.SubjectID.Bytes).String()
		}
		if r.SubjectName.Valid {
			b.SubjectName = r.SubjectName.String
		}
		out = append(out, b)
	}
	return out, nil
}

// Get mengambil satu kompetensi.
func (s *BlueprintService) Get(ctx context.Context, id uuid.UUID) (*Blueprint, error) {
	row, err := s.q.GetBlueprint(ctx, id)
	if err != nil {
		return nil, err
	}
	b := &Blueprint{
		ID:          row.ID,
		Code:        row.Code,
		Name:        row.Name,
		Description: row.Description,
		IsActive:    row.IsActive,
	}
	if row.SubjectID.Valid {
		b.SubjectID = uuid.UUID(row.SubjectID.Bytes).String()
	}
	return b, nil
}

// Create menambah kompetensi.
func (s *BlueprintService) Create(ctx context.Context, in BlueprintInput) (uuid.UUID, error) {
	if err := validateBlueprint(in); err != nil {
		return uuid.Nil, err
	}
	sid, err := nullableUUID(in.SubjectID)
	if err != nil {
		return uuid.Nil, err
	}
	b, err := s.q.CreateBlueprint(ctx, gen.CreateBlueprintParams{
		Code:        strings.TrimSpace(in.Code),
		Name:        strings.TrimSpace(in.Name),
		SubjectID:   sid,
		Description: strings.TrimSpace(in.Description),
		IsActive:    in.IsActive,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, fmt.Errorf("%w: kode kompetensi sudah dipakai", ErrValidation)
		}
		return uuid.Nil, err
	}
	return b.ID, nil
}

// Update mengubah kompetensi.
func (s *BlueprintService) Update(ctx context.Context, id uuid.UUID, in BlueprintInput) error {
	if err := validateBlueprint(in); err != nil {
		return err
	}
	sid, err := nullableUUID(in.SubjectID)
	if err != nil {
		return err
	}
	err = s.q.UpdateBlueprint(ctx, gen.UpdateBlueprintParams{
		ID:          id,
		Code:        strings.TrimSpace(in.Code),
		Name:        strings.TrimSpace(in.Name),
		SubjectID:   sid,
		Description: strings.TrimSpace(in.Description),
		IsActive:    in.IsActive,
	})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode kompetensi sudah dipakai", ErrValidation)
	}
	return err
}

// Delete menghapus kompetensi terpilih.
func (s *BlueprintService) Delete(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteBlueprints(ctx, ids)
}

// Items mengembalikan item kisi-kisi sebuah kompetensi.
func (s *BlueprintService) Items(ctx context.Context, blueprintID uuid.UUID) ([]BlueprintItem, error) {
	rows, err := s.q.ListBlueprintItems(ctx, blueprintID)
	if err != nil {
		return nil, err
	}
	out := make([]BlueprintItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, BlueprintItem{
			ID:            r.ID,
			Code:          r.Code,
			Name:          r.Name,
			QuestionType:  r.QuestionType,
			QuestionCount: r.QuestionCount,
			Point:         numericToFloat(r.Point),
			WrongPoint:    numericToFloat(r.WrongPoint),
			Part:          r.Part,
			Sequence:      r.Sequence,
		})
	}
	return out, nil
}

// CreateItem menambah item kisi-kisi.
func (s *BlueprintService) CreateItem(ctx context.Context, blueprintID uuid.UUID, in BlueprintItemInput) error {
	if err := validateBlueprintItem(in); err != nil {
		return err
	}
	_, err := s.q.CreateBlueprintItem(ctx, gen.CreateBlueprintItemParams{
		BlueprintID:   blueprintID,
		Code:          strings.TrimSpace(in.Code),
		Name:          strings.TrimSpace(in.Name),
		QuestionType:  in.QuestionType,
		QuestionCount: in.QuestionCount,
		Point:         floatToNumeric(in.Point),
		WrongPoint:    floatToNumeric(in.WrongPoint),
		Part:          in.Part,
		Sequence:      in.Sequence,
	})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode item sudah dipakai di kompetensi ini", ErrValidation)
	}
	return err
}

// UpdateItem mengubah item kisi-kisi.
func (s *BlueprintService) UpdateItem(ctx context.Context, id uuid.UUID, in BlueprintItemInput) error {
	if err := validateBlueprintItem(in); err != nil {
		return err
	}
	err := s.q.UpdateBlueprintItem(ctx, gen.UpdateBlueprintItemParams{
		ID:            id,
		Code:          strings.TrimSpace(in.Code),
		Name:          strings.TrimSpace(in.Name),
		QuestionType:  in.QuestionType,
		QuestionCount: in.QuestionCount,
		Point:         floatToNumeric(in.Point),
		WrongPoint:    floatToNumeric(in.WrongPoint),
		Part:          in.Part,
		Sequence:      in.Sequence,
	})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode item sudah dipakai di kompetensi ini", ErrValidation)
	}
	return err
}

// DeleteItems menghapus item kisi-kisi terpilih.
func (s *BlueprintService) DeleteItems(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteBlueprintItems(ctx, ids)
}

func validateBlueprint(in BlueprintInput) error {
	if strings.TrimSpace(in.Code) == "" {
		return fmt.Errorf("%w: kode wajib diisi", ErrValidation)
	}
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama wajib diisi", ErrValidation)
	}
	return nil
}

func validateBlueprintItem(in BlueprintItemInput) error {
	if strings.TrimSpace(in.Code) == "" {
		return fmt.Errorf("%w: kode item wajib diisi", ErrValidation)
	}
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama item wajib diisi", ErrValidation)
	}
	if in.QuestionType < 1 || in.QuestionType > 16 {
		return fmt.Errorf("%w: tipe soal harus 1-16", ErrValidation)
	}
	if in.QuestionCount < 0 {
		return fmt.Errorf("%w: jumlah soal tidak boleh negatif", ErrValidation)
	}
	if in.Part < 1 {
		return fmt.Errorf("%w: part minimal 1", ErrValidation)
	}
	return nil
}

func numericToFloat(n pgtype.Numeric) float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return 0
	}
	return f.Float64
}

func floatToNumeric(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	if err := n.Scan(strconv.FormatFloat(f, 'f', 2, 64)); err != nil {
		return pgtype.Numeric{Int: big.NewInt(0), Exp: 0, Valid: true}
	}
	return n
}
