package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
	"nalar/internal/storage"
)

// ErrBackupInvalid menandai berkas backup tidak valid.
var ErrBackupInvalid = errors.New("berkas backup tidak valid")

// Versi format backup bank soal.
const bankBackupVersion = 1

// BankBackup adalah isi manifest backup satu bank soal.
type BankBackup struct {
	Version   int             `json:"version"`
	CreatedAt string          `json:"created_at"`
	Bank      BankBackupBank  `json:"bank"`
	Supports  []BankBackupSup `json:"supports"`
	Questions []BankBackupQ   `json:"questions"`
	Media     []BankBackupMed `json:"media"`
}

// BankBackupBank adalah data bank soal.
type BankBackupBank struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	SubjectCode string `json:"subject_code"`
	Description string `json:"description"`
	Sequence    int32  `json:"sequence"`
}

// BankBackupSup adalah data support (bahan bacaan/gambar/audio).
type BankBackupSup struct {
	Code    string `json:"code"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
	MediaID string `json:"media_id,omitempty"`
}

// BankBackupQ adalah data soal.
type BankBackupQ struct {
	QuestionType  int16           `json:"question_type"`
	Payload       json.RawMessage `json:"payload"`
	AnswerKey     json.RawMessage `json:"answer_key"`
	AbsoluteEval  bool            `json:"absolute_eval"`
	CaseSensitive bool            `json:"case_sensitive"`
	Sequence      int32           `json:"sequence"`
	SupportCodes  []string        `json:"support_codes,omitempty"`
}

// BankBackupMed adalah metadata media yang ikut dibackup.
type BankBackupMed struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Mime       string `json:"mime"`
	Kind       string `json:"kind"`
	SizeBytes  int64  `json:"size_bytes"`
	StorageKey string `json:"storage_key"`
	File       string `json:"file"`
}

// BackupService menangani backup dan restore bank soal.
type BackupService struct {
	q     *gen.Queries
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewBackupService membuat BackupService.
func NewBackupService(pool *pgxpool.Pool, store storage.Storage) *BackupService {
	return &BackupService{q: gen.New(pool), pool: pool, store: store}
}

// ExportBank membuat arsip zip berisi manifest dan media satu bank soal.
func (s *BackupService) ExportBank(ctx context.Context, bankID uuid.UUID) ([]byte, string, error) {
	var (
		code, name, desc, subjectCode string
		sequence                      int32
	)
	err := s.pool.QueryRow(ctx, `
		SELECT b.code, b.name, b.description, b.sequence, s.code
		FROM question_banks b JOIN subjects s ON s.id = b.subject_id
		WHERE b.id = $1`, bankID).Scan(&code, &name, &desc, &sequence, &subjectCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", ErrBankNotFound
		}
		return nil, "", err
	}

	backup := BankBackup{
		Version:   bankBackupVersion,
		CreatedAt: time.Now().Format(time.RFC3339),
		Bank: BankBackupBank{
			Code:        code,
			Name:        name,
			SubjectCode: subjectCode,
			Description: desc,
			Sequence:    sequence,
		},
	}

	// Supports.
	supRows, err := s.pool.Query(ctx, `
		SELECT code, kind, name, content, COALESCE(media_id::text, '')
		FROM supports WHERE bank_id = $1 ORDER BY code`, bankID)
	if err != nil {
		return nil, "", err
	}
	mediaIDs := map[string]bool{}
	for supRows.Next() {
		var sup BankBackupSup
		if err := supRows.Scan(&sup.Code, &sup.Kind, &sup.Name, &sup.Content, &sup.MediaID); err != nil {
			supRows.Close()
			return nil, "", err
		}
		if sup.MediaID != "" {
			mediaIDs[sup.MediaID] = true
		}
		backup.Supports = append(backup.Supports, sup)
	}
	supRows.Close()
	if err := supRows.Err(); err != nil {
		return nil, "", err
	}

	// Soal dan relasi support.
	qRows, err := s.pool.Query(ctx, `
		SELECT q.id, q.question_type, q.payload, q.answer_key, q.absolute_eval,
		       q.case_sensitive, q.sequence,
		       COALESCE(array_agg(s.code) FILTER (WHERE s.code IS NOT NULL), '{}')
		FROM questions q
		LEFT JOIN question_supports qs ON qs.question_id = q.id
		LEFT JOIN supports s ON s.id = qs.support_id
		WHERE q.bank_id = $1
		GROUP BY q.id
		ORDER BY q.sequence, q.created_at`, bankID)
	if err != nil {
		return nil, "", err
	}
	for qRows.Next() {
		var (
			qid  uuid.UUID
			item BankBackupQ
		)
		if err := qRows.Scan(&qid, &item.QuestionType, &item.Payload, &item.AnswerKey,
			&item.AbsoluteEval, &item.CaseSensitive, &item.Sequence, &item.SupportCodes); err != nil {
			qRows.Close()
			return nil, "", err
		}
		backup.Questions = append(backup.Questions, item)
	}
	qRows.Close()
	if err := qRows.Err(); err != nil {
		return nil, "", err
	}

	// Media yang dirujuk support.
	if len(mediaIDs) > 0 {
		ids := make([]string, 0, len(mediaIDs))
		for id := range mediaIDs {
			ids = append(ids, id)
		}
		mRows, err := s.pool.Query(ctx, `
			SELECT id::text, name, mime, kind, size_bytes, storage_key
			FROM medias WHERE id::text = ANY($1)`, ids)
		if err != nil {
			return nil, "", err
		}
		for mRows.Next() {
			var m BankBackupMed
			if err := mRows.Scan(&m.ID, &m.Name, &m.Mime, &m.Kind, &m.SizeBytes, &m.StorageKey); err != nil {
				mRows.Close()
				return nil, "", err
			}
			m.File = "media/" + m.ID
			backup.Media = append(backup.Media, m)
		}
		mRows.Close()
		if err := mRows.Err(); err != nil {
			return nil, "", err
		}
	}

	// Susun zip.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifest, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		return nil, "", err
	}
	fw, err := zw.Create("manifest.json")
	if err != nil {
		return nil, "", err
	}
	if _, err := fw.Write(manifest); err != nil {
		return nil, "", err
	}
	for _, m := range backup.Media {
		rc, gerr := s.store.Get(ctx, m.StorageKey)
		if gerr != nil {
			// Media hilang di storage: lewati, manifest tetap mencatat.
			continue
		}
		w, cerr := zw.Create(m.File)
		if cerr != nil {
			rc.Close()
			return nil, "", cerr
		}
		if _, cerr := io.Copy(w, rc); cerr != nil {
			rc.Close()
			return nil, "", cerr
		}
		rc.Close()
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("bank-%s-%s.zip", code, time.Now().Format("20060102-150405"))
	return buf.Bytes(), filename, nil
}

// ImportBank memulihkan bank soal dari arsip zip.
// Bila bank dengan kode sama sudah ada, kode diberi akhiran agar tidak bentrok.
func (s *BackupService) ImportBank(ctx context.Context, data []byte, authorID uuid.UUID) (uuid.UUID, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return uuid.Nil, ErrBackupInvalid
	}
	var backup BankBackup
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	mf, ok := files["manifest.json"]
	if !ok {
		return uuid.Nil, ErrBackupInvalid
	}
	rc, err := mf.Open()
	if err != nil {
		return uuid.Nil, ErrBackupInvalid
	}
	if err := json.NewDecoder(rc).Decode(&backup); err != nil {
		rc.Close()
		return uuid.Nil, ErrBackupInvalid
	}
	rc.Close()
	if backup.Version != bankBackupVersion {
		return uuid.Nil, ErrBackupInvalid
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var subjectID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM subjects WHERE code = $1`, backup.Bank.SubjectCode).Scan(&subjectID); err != nil {
		return uuid.Nil, fmt.Errorf("mapel %q tidak ditemukan", backup.Bank.SubjectCode)
	}

	code := backup.Bank.Code
	for i := 0; i < 100; i++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM question_banks WHERE code = $1)`, code).Scan(&exists); err != nil {
			return uuid.Nil, err
		}
		if !exists {
			break
		}
		code = fmt.Sprintf("%s-%d", backup.Bank.Code, i+2)
	}

	var bankID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO question_banks (code, name, subject_id, author_id, sequence, description)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		code, backup.Bank.Name, subjectID, authorID, backup.Bank.Sequence, backup.Bank.Description).Scan(&bankID); err != nil {
		return uuid.Nil, err
	}

	// Media: simpan ulang ke storage dengan key baru.
	mediaMap := map[string]uuid.UUID{}
	for _, m := range backup.Media {
		f, ok := files[m.File]
		if !ok {
			continue
		}
		fr, err := f.Open()
		if err != nil {
			return uuid.Nil, err
		}
		key := fmt.Sprintf("media/%s/%s", time.Now().Format("2006/01"), m.ID)
		if err := s.store.Put(ctx, key, fr, m.SizeBytes, m.Mime); err != nil {
			fr.Close()
			return uuid.Nil, err
		}
		fr.Close()
		var newID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO medias (name, storage_key, mime, size_bytes, kind, uploaded_by)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			m.Name, key, m.Mime, m.SizeBytes, m.Kind, authorID).Scan(&newID); err != nil {
			return uuid.Nil, err
		}
		mediaMap[m.ID] = newID
	}

	// Supports.
	supportMap := map[string]uuid.UUID{}
	for _, sup := range backup.Supports {
		var mediaID any
		if sup.MediaID != "" {
			if nid, ok := mediaMap[sup.MediaID]; ok {
				mediaID = nid
			}
		}
		var sid uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO supports (bank_id, code, kind, name, content, media_id)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			bankID, sup.Code, sup.Kind, sup.Name, sup.Content, mediaID).Scan(&sid); err != nil {
			return uuid.Nil, err
		}
		supportMap[sup.Code] = sid
	}

	// Soal.
	for _, item := range backup.Questions {
		// Backup lama bisa berisi tipe 15 (pilihan ganda citra) yang sudah
		// digabung ke PG.
		qt, payload, err := question.UpgradeLegacyPayload(question.Type(item.QuestionType), item.Payload)
		if err != nil {
			return uuid.Nil, err
		}
		item.QuestionType, item.Payload = int16(qt), payload
		var qid uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO questions (bank_id, question_type, payload, answer_key, absolute_eval, case_sensitive, sequence)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			bankID, item.QuestionType, item.Payload, item.AnswerKey,
			item.AbsoluteEval, item.CaseSensitive, item.Sequence).Scan(&qid); err != nil {
			return uuid.Nil, err
		}
		for _, sc := range item.SupportCodes {
			if sid, ok := supportMap[sc]; ok {
				if _, err := tx.Exec(ctx, `
					INSERT INTO question_supports (question_id, support_id) VALUES ($1, $2)
					ON CONFLICT DO NOTHING`, qid, sid); err != nil {
					return uuid.Nil, err
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return bankID, nil
}
