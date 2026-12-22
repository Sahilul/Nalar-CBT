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
	"nalar/internal/domain/question"
	"nalar/internal/richtext"
)

// Question adalah satu soal tersimpan pada bank soal.
type Question struct {
	ID            uuid.UUID
	BankID        uuid.UUID
	Type          question.Type
	Payload       question.Payload
	AnswerKey     question.AnswerKey
	AbsoluteEval  bool
	CaseSensitive bool
	Sequence      int32
	// CompetenceID adalah item kompetensi (kisi-kisi) soal; uuid.Nil = tidak ada.
	CompetenceID uuid.UUID
	CreatedAt    string
	UpdatedAt    string
}

// QuestionInput adalah masukan pembuatan/perubahan soal.
type QuestionInput struct {
	Type          question.Type
	Payload       question.Payload
	AnswerKey     question.AnswerKey
	AbsoluteEval  bool
	CaseSensitive bool
	Sequence      int32
	CompetenceID  uuid.UUID
}

// QuestionFilter membatasi daftar soal.
type QuestionFilter struct {
	Type    question.Type // 0 = semua tipe
	Page    int
	PerPage int
}

// QuestionService mengelola soal pada bank soal.
type QuestionService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewQuestionService membuat QuestionService.
func NewQuestionService(pool *pgxpool.Pool) *QuestionService {
	return &QuestionService{q: gen.New(pool), pool: pool}
}

// List mengembalikan soal pada sebuah bank beserta totalnya.
func (s *QuestionService) List(ctx context.Context, bankID uuid.UUID, f QuestionFilter) ([]Question, int64, error) {
	page, perPage := normPage(f.Page, f.PerPage)
	var typeArg pgtype.Int2
	if f.Type.Valid() {
		typeArg = pgtype.Int2{Int16: int16(f.Type), Valid: true}
	}
	total, err := s.q.CountQuestions(ctx, gen.CountQuestionsParams{BankID: bankID, QuestionType: typeArg})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListQuestions(ctx, gen.ListQuestionsParams{
		BankID:       bankID,
		Limit:        int32(perPage),              //nolint:gosec // perPage dibatasi normalizePage
		Offset:       int32((page - 1) * perPage), //nolint:gosec // nilai kecil
		QuestionType: typeArg,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Question, 0, len(rows))
	for _, r := range rows {
		out = append(out, questionFromRow(r))
	}
	return out, total, nil
}

// Get mengambil satu soal.
func (s *QuestionService) Get(ctx context.Context, id uuid.UUID) (*Question, error) {
	r, err := s.q.GetQuestion(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	q := questionFromRow(r)
	return &q, nil
}

// Create menyimpan soal baru pada bank soal.
func (s *QuestionService) Create(ctx context.Context, bankID uuid.UUID, in QuestionInput) (uuid.UUID, error) {
	normalizeQuestionHTML(&in)
	if err := validateQuestionInput(in); err != nil {
		return uuid.Nil, err
	}
	payload, answerKey, err := marshalQuestionParts(in)
	if err != nil {
		return uuid.Nil, err
	}
	seq := in.Sequence
	if seq <= 0 {
		next, err := s.q.NextQuestionSequence(ctx, bankID)
		if err != nil {
			return uuid.Nil, err
		}
		seq = next
	}
	row, err := s.q.CreateQuestion(ctx, gen.CreateQuestionParams{
		BankID:          bankID,
		QuestionType:    int16(in.Type),
		Payload:         payload,
		AnswerKey:       answerKey,
		AbsoluteEval:    in.AbsoluteEval,
		CaseSensitive:   in.CaseSensitive,
		Sequence:        seq,
		BlueprintItemID: pgUUID(in.CompetenceID),
	})
	if err != nil {
		return uuid.Nil, err
	}
	return row.ID, nil
}

// Update mengubah soal.
func (s *QuestionService) Update(ctx context.Context, id uuid.UUID, in QuestionInput) error {
	normalizeQuestionHTML(&in)
	if err := validateQuestionInput(in); err != nil {
		return err
	}
	payload, answerKey, err := marshalQuestionParts(in)
	if err != nil {
		return err
	}
	return s.q.UpdateQuestion(ctx, gen.UpdateQuestionParams{
		ID:              id,
		QuestionType:    int16(in.Type),
		Payload:         payload,
		AnswerKey:       answerKey,
		AbsoluteEval:    in.AbsoluteEval,
		CaseSensitive:   in.CaseSensitive,
		Sequence:        in.Sequence,
		BlueprintItemID: pgUUID(in.CompetenceID),
	})
}

// CompetenceOption adalah item kompetensi yang dapat dipasang pada soal.
type CompetenceOption struct {
	ID    uuid.UUID
	Label string
}

// CompetenceOptions mengembalikan item kompetensi aktif yang cocok dengan
// mata pelajaran bank soal.
func (s *QuestionService) CompetenceOptions(ctx context.Context, bankID uuid.UUID) ([]CompetenceOption, error) {
	rows, err := s.q.ListCompetenceOptionsForBank(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make([]CompetenceOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, CompetenceOption{ID: r.ID, Label: r.BlueprintCode + " / " + r.Code + " " + r.Name})
	}
	return out, nil
}

// SetCompetence memasang (atau melepas bila uuid.Nil) item kompetensi pada
// sejumlah soal dalam satu bank. Mengembalikan jumlah soal yang berubah.
func (s *QuestionService) SetCompetence(ctx context.Context, bankID uuid.UUID, ids []uuid.UUID, competenceID uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, fmt.Errorf("%w: pilih minimal satu soal", ErrValidation)
	}
	return s.q.SetQuestionsBlueprintItem(ctx, gen.SetQuestionsBlueprintItemParams{
		BlueprintItemID: pgUUID(competenceID),
		BankID:          bankID,
		Ids:             ids,
	})
}

// CompetenceLabels memetakan ID soal ke label kompetensinya.
func (s *QuestionService) CompetenceLabels(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListQuestionCompetences(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.Code + " " + r.Name
	}
	return out, nil
}

// HasAnswers melaporkan apakah soal sudah pernah dijawab peserta.
func (s *QuestionService) HasAnswers(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.q.QuestionHasAnswers(ctx, id)
}

// ErrQuestionAnswered menandai soal yang sudah dijawab peserta sehingga
// tidak boleh dihapus (nilai dan koreksi esai ikut hilang).
var ErrQuestionAnswered = errors.New("soal sudah dijawab peserta")

// Delete menghapus soal pada bank bankID. Soal bank lain diabaikan. Soal yang
// sudah punya jawaban peserta ditolak dengan ErrQuestionAnswered.
func (s *QuestionService) Delete(ctx context.Context, bankID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := s.q.CountAnsweredQuestions(ctx, ids)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrQuestionAnswered
	}
	return s.q.DeleteQuestions(ctx, gen.DeleteQuestionsParams{BankID: bankID, Ids: ids})
}

// CountByType mengembalikan jumlah soal per tipe pada sebuah bank.
func (s *QuestionService) CountByType(ctx context.Context, bankID uuid.UUID) (map[int16]int64, error) {
	rows, err := s.q.CountQuestionsByType(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make(map[int16]int64, len(rows))
	for _, r := range rows {
		out[r.QuestionType] = r.Total
	}
	return out, nil
}

func questionFromRow(r gen.Question) Question {
	t := question.Type(r.QuestionType)
	q := Question{
		ID:            r.ID,
		BankID:        r.BankID,
		Type:          t,
		AbsoluteEval:  r.AbsoluteEval,
		CaseSensitive: r.CaseSensitive,
		Sequence:      r.Sequence,
		CompetenceID:  uuid.UUID(r.BlueprintItemID.Bytes),
		CreatedAt:     r.CreatedAt.Format("2006-01-02 15:04"),
		UpdatedAt:     r.UpdatedAt.Format("2006-01-02 15:04"),
	}
	// Soal lama yang melanggar aturan baru tetap dibaca utuh supaya bisa
	// dibetulkan di editor; aturannya ditegakkan saat menyimpan.
	parsed, _ := question.Parse(t, r.Payload, r.AnswerKey)
	q.Payload = parsed.Payload
	q.AnswerKey = parsed.AnswerKey
	return q
}

// marshalQuestionParts menyiapkan JSON payload dan kunci jawaban.
func marshalQuestionParts(in QuestionInput) ([]byte, []byte, error) {
	q := question.Question{Type: in.Type, Payload: in.Payload, AnswerKey: in.AnswerKey}
	payload, err := q.MarshalPayload()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: payload tidak dapat disimpan", ErrValidation)
	}
	answerKey, err := q.MarshalAnswerKey()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: kunci jawaban tidak dapat disimpan", ErrValidation)
	}
	return payload, answerKey, nil
}

func validateQuestionInput(in QuestionInput) error {
	if !in.Type.Valid() {
		return fmt.Errorf("%w: tipe soal tidak dikenal", ErrValidation)
	}
	q := question.Question{
		Type:          in.Type,
		Payload:       in.Payload,
		AnswerKey:     in.AnswerKey,
		AbsoluteEval:  in.AbsoluteEval,
		CaseSensitive: in.CaseSensitive,
	}
	if err := q.Validate(); err != nil {
		msg := strings.TrimPrefix(err.Error(), question.ErrInvalid.Error()+": ")
		return fmt.Errorf("%w: %s", ErrValidation, msg)
	}
	return nil
}

// normalizeQuestionHTML memperbaiki HTML ter-escape ganda dan menyaring tag
// berbahaya pada teks tampilan soal. Field yang dicocokkan dengan kunci
// jawaban lewat teksnya (pasangan, urutan, kategori) disaring dengan
// richtext.Field, dan kunci yang cocok disaring dengan fungsi yang sama
// supaya tetap sama persis.
func normalizeQuestionHTML(in *QuestionInput) {
	NormalizeQuestion(&in.Payload, &in.AnswerKey)
}

// NormalizeQuestion menyaring semua teks soal yang dirender sebagai HTML di
// halaman peserta dan admin. Dipakai saat simpan, import, dan restore.
func NormalizeQuestion(p *question.Payload, k *question.AnswerKey) {
	p.Text = richtext.Normalize(p.Text)
	for i := range p.Options {
		p.Options[i].Text = richtext.Normalize(p.Options[i].Text)
	}
	for i := range p.Statements {
		p.Statements[i].Text = richtext.Normalize(p.Statements[i].Text)
	}
	for i := range p.Pairs {
		p.Pairs[i].Left = richtext.Field(p.Pairs[i].Left)
		p.Pairs[i].Right = richtext.Field(p.Pairs[i].Right)
	}
	fieldAll(p.Distractors)
	fieldAll(p.Items)
	fieldAll(p.Columns)
	for i := range p.Rows {
		p.Rows[i].Label = richtext.Field(p.Rows[i].Label)
	}
	for i := range p.Categories {
		p.Categories[i].Name = richtext.Field(p.Categories[i].Name)
		fieldAll(p.Categories[i].Items)
	}
	for i := range k.Pairs {
		k.Pairs[i].Left = richtext.Field(k.Pairs[i].Left)
		k.Pairs[i].Right = richtext.Field(k.Pairs[i].Right)
	}
	fieldAll(k.Order)
	fieldAll(k.Groups)
}

func fieldAll(xs []string) {
	for i := range xs {
		xs[i] = richtext.Field(xs[i])
	}
}
