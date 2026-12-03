package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/db/gen"
)

// Student adalah peserta ujian.
type Student struct {
	ID           uuid.UUID
	ExamNo       string
	Name         string
	MajorID      string
	MajorName    string
	ReligionID   int16
	ReligionName string
	IsActive     bool
	PhotoPath    string
	CreatedAt    string
	UpdatedAt    string
	SessionID    string
	SessionName  string
}

// StudentInput adalah masukan peserta. SessionID kosong berarti sesi master
// pertama (dipakai impor versi lama; form dan Excel mewajibkan sesi).
type StudentInput struct {
	ExamNo     string
	Name       string
	MajorID    string
	ReligionID int16
	Password   string
	IsActive   bool
	SessionID  string
}

// studentSession mengubah SessionID masukan menjadi sesi yang tersimpan.
func (s *StudentService) studentSession(ctx context.Context, raw string) (pgtype.UUID, error) {
	if strings.TrimSpace(raw) == "" {
		id, err := s.q.FirstExamSession(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, fmt.Errorf("%w: belum ada sesi. Tambahkan di Master > Sesi", ErrValidation)
		}
		if err != nil {
			return pgtype.UUID{}, err
		}
		return pgtype.UUID{Bytes: id, Valid: true}, nil
	}
	u, err := nullableUUID(raw)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: sesi tidak valid", ErrValidation)
	}
	return u, nil
}

// StudentService mengelola peserta.
type StudentService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewStudentService membuat StudentService.
func NewStudentService(pool *pgxpool.Pool) *StudentService {
	return &StudentService{q: gen.New(pool), pool: pool}
}

// StudentFilter adalah filter daftar peserta (semua opsional).
type StudentFilter struct {
	Q, MajorID, GroupID, RoomID, EventID, SessionID string
}

// List mengembalikan peserta dengan filter dan paginasi.
func (s *StudentService) List(ctx context.Context, f StudentFilter, page, perPage int) ([]Student, int64, error) {
	page, perPage = normPage(page, perPage)
	ids := make([]pgtype.UUID, 5)
	for i, v := range []string{f.MajorID, f.GroupID, f.RoomID, f.EventID, f.SessionID} {
		u, err := nullableUUID(v)
		if err != nil {
			return nil, 0, err
		}
		ids[i] = u
	}
	rows, err := s.q.ListStudents(ctx, gen.ListStudentsParams{
		Limit:     int32(perPage),              //nolint:gosec // dibatasi
		Offset:    int32((page - 1) * perPage), //nolint:gosec // dibatasi
		Q:         textOrNull(f.Q),
		MajorID:   ids[0],
		GroupID:   ids[1],
		RoomID:    ids[2],
		EventID:   ids[3],
		SessionID: ids[4],
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountStudents(ctx, gen.CountStudentsParams{
		Q:         textOrNull(f.Q),
		MajorID:   ids[0],
		GroupID:   ids[1],
		RoomID:    ids[2],
		EventID:   ids[3],
		SessionID: ids[4],
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Student, 0, len(rows))
	for _, r := range rows {
		out = append(out, studentFromRow(r))
	}
	return out, total, nil
}

// Get mengambil satu peserta.
func (s *StudentService) Get(ctx context.Context, id uuid.UUID) (Student, error) {
	r, err := s.q.GetStudent(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Student{}, ErrNotFound
		}
		return Student{}, err
	}
	return studentFromGetRow(r), nil
}

// Create membuat peserta baru dan mengembalikan password cetak.
func (s *StudentService) Create(ctx context.Context, in StudentInput) (uuid.UUID, string, error) {
	in.ExamNo, in.Name = strings.TrimSpace(in.ExamNo), strings.TrimSpace(in.Name)
	if in.ExamNo == "" || in.Name == "" {
		return uuid.Nil, "", fmt.Errorf("%w: no ujian dan nama wajib", ErrValidation)
	}
	plain := strings.TrimSpace(in.Password)
	if plain == "" {
		var err error
		plain, err = GeneratePassword(8)
		if err != nil {
			return uuid.Nil, "", err
		}
	}
	hash, err := auth.HashPassword(plain)
	if err != nil {
		return uuid.Nil, "", err
	}
	mid, err := nullableUUID(in.MajorID)
	if err != nil {
		return uuid.Nil, "", err
	}
	rid := pgtype.Int2{}
	if in.ReligionID > 0 {
		rid = pgtype.Int2{Int16: in.ReligionID, Valid: true}
	}
	sid, err := s.studentSession(ctx, in.SessionID)
	if err != nil {
		return uuid.Nil, "", err
	}
	id, err := s.q.CreateStudent(ctx, gen.CreateStudentParams{
		ExamNo:       in.ExamNo,
		Name:         in.Name,
		MajorID:      mid,
		ReligionID:   rid,
		PasswordHash: hash,
		IsActive:     in.IsActive,
		SessionID:    sid,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, "", fmt.Errorf("%w: no ujian sudah dipakai", ErrValidation)
		}
		if isForeignKeyViolation(err) {
			return uuid.Nil, "", fmt.Errorf("%w: sesi tidak ditemukan", ErrValidation)
		}
		return uuid.Nil, "", err
	}
	return id, plain, nil
}

// Update mengubah peserta.
func (s *StudentService) Update(ctx context.Context, id uuid.UUID, in StudentInput) error {
	in.ExamNo, in.Name = strings.TrimSpace(in.ExamNo), strings.TrimSpace(in.Name)
	if in.ExamNo == "" || in.Name == "" {
		return fmt.Errorf("%w: no ujian dan nama wajib", ErrValidation)
	}
	mid, err := nullableUUID(in.MajorID)
	if err != nil {
		return err
	}
	rid := pgtype.Int2{}
	if in.ReligionID > 0 {
		rid = pgtype.Int2{Int16: in.ReligionID, Valid: true}
	}
	sid, err := s.studentSession(ctx, in.SessionID)
	if err != nil {
		return err
	}
	err = s.q.UpdateStudent(ctx, gen.UpdateStudentParams{
		ID:         id,
		ExamNo:     in.ExamNo,
		Name:       in.Name,
		MajorID:    mid,
		ReligionID: rid,
		IsActive:   in.IsActive,
		SessionID:  sid,
	})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: no ujian sudah dipakai", ErrValidation)
	}
	if err != nil && isForeignKeyViolation(err) {
		return fmt.Errorf("%w: sesi tidak ditemukan", ErrValidation)
	}
	return err
}

// Delete menghapus peserta terpilih.
func (s *StudentService) Delete(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteStudents(ctx, ids)
}

// SetActive mengaktifkan/menonaktifkan peserta terpilih.
func (s *StudentService) SetActive(ctx context.Context, ids []uuid.UUID, active bool) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.SetStudentsActive(ctx, gen.SetStudentsActiveParams{Column1: ids, IsActive: active})
}

// StudentCredential adalah password peserta yang baru dibuat sistem, untuk
// dibagikan ke peserta (diunduh admin sekali sebagai xlsx).
type StudentCredential struct {
	ExamNo   string
	Name     string
	Password string
}

// RegeneratePasswords membuat password baru untuk peserta terpilih dan
// mengembalikannya urut nomor ujian. Peserta yang tidak ditemukan dilewati.
func (s *StudentService) RegeneratePasswords(ctx context.Context, ids []uuid.UUID) ([]StudentCredential, error) {
	out := make([]StudentCredential, 0, len(ids))
	for _, id := range ids {
		st, err := s.q.GetStudent(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, err
		}
		plain, err := GeneratePassword(8)
		if err != nil {
			return nil, err
		}
		hash, err := auth.HashPassword(plain)
		if err != nil {
			return nil, err
		}
		if err := s.q.UpdateStudentPassword(ctx, gen.UpdateStudentPasswordParams{ID: id, PasswordHash: hash}); err != nil {
			return nil, err
		}
		out = append(out, StudentCredential{ExamNo: st.ExamNo, Name: st.Name, Password: plain})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExamNo < out[j].ExamNo })
	return out, nil
}

// IDsByExamNo mencari id peserta berdasarkan nomor ujian.
func (s *StudentService) IDsByExamNo(ctx context.Context, examNos []string) ([]uuid.UUID, error) {
	if len(examNos) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListStudentIDsByExamNo(ctx, examNos)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out, nil
}

// SetPhoto menyimpan path foto peserta.
func (s *StudentService) SetPhoto(ctx context.Context, id uuid.UUID, key string) error {
	return s.q.UpdateStudentPhoto(ctx, gen.UpdateStudentPhotoParams{ID: id, PhotoPath: key})
}

// GeneratePassword membuat password acak sepanjang n karakter.
func GeneratePassword(n int) (string, error) {
	const charset = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, n)
	max := big.NewInt(int64(len(charset)))
	for i := range buf {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = charset[v.Int64()]
	}
	return string(buf), nil
}

func studentFromRow(r gen.ListStudentsRow) Student {
	st := buildStudent(r.ID, r.ExamNo, r.Name, r.MajorID, r.MajorName, r.ReligionID, r.ReligionName, r.IsActive, r.PhotoPath, r.CreatedAt, r.UpdatedAt)
	st.SessionID, st.SessionName = uuidText(r.SessionID), r.SessionName.String
	return st
}

func studentFromGetRow(r gen.GetStudentRow) Student {
	st := buildStudent(r.ID, r.ExamNo, r.Name, r.MajorID, r.MajorName, r.ReligionID, r.ReligionName, r.IsActive, r.PhotoPath, r.CreatedAt, r.UpdatedAt)
	st.SessionID, st.SessionName = uuidText(r.SessionID), r.SessionName.String
	return st
}

// SessionLookup memetakan kode dan nama sesi (huruf besar) ke ID, untuk
// impor Excel peserta.
func (s *StudentService) SessionLookup(ctx context.Context) (map[string]string, error) {
	rows, err := s.q.ListExamSessions(ctx, gen.ListExamSessionsParams{Limit: 1000})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows)*2)
	for _, r := range rows {
		out[strings.ToUpper(r.Code)] = r.ID.String()
		out[strings.ToUpper(r.Name)] = r.ID.String()
	}
	return out, nil
}

// uuidText menulis pgtype.UUID sebagai string (kosong bila NULL).
func uuidText(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return uuid.UUID(u.Bytes).String()
}

// isForeignKeyViolation melaporkan galat foreign key PostgreSQL (23503).
func isForeignKeyViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23503"
}

func buildStudent(id uuid.UUID, examNo, name string, majorID pgtype.UUID, majorName pgtype.Text, religionID pgtype.Int2, religionName pgtype.Text, isActive bool, photoPath string, createdAt, updatedAt time.Time) Student {
	st := Student{
		ID:        id,
		ExamNo:    examNo,
		Name:      name,
		IsActive:  isActive,
		PhotoPath: photoPath,
		CreatedAt: createdAt.Format("2006-01-02 15:04"),
		UpdatedAt: updatedAt.Format("2006-01-02 15:04"),
	}
	if majorID.Valid {
		st.MajorID = uuid.UUID(majorID.Bytes).String()
	}
	if majorName.Valid {
		st.MajorName = majorName.String
	}
	if religionID.Valid {
		st.ReligionID = religionID.Int16
	}
	if religionName.Valid {
		st.ReligionName = religionName.String
	}
	return st
}

func nullableUUID(s string) (pgtype.UUID, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.UUID{}, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: id tidak valid", ErrValidation)
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

// MajorLookup memetakan kode dan nama jurusan (huruf besar) ke ID.
func (s *StudentService) MajorLookup(ctx context.Context) (map[string]string, error) {
	rows, err := s.q.ListMajors(ctx, gen.ListMajorsParams{Limit: 1000, Offset: 0})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows)*2)
	for _, r := range rows {
		out[strings.ToUpper(r.Code)] = r.ID.String()
		out[strings.ToUpper(r.Name)] = r.ID.String()
	}
	return out, nil
}

// StudentBrief adalah ringkasan peserta untuk halaman pengecekan impor.
type StudentBrief struct {
	ID        uuid.UUID
	ExamNo    string
	Name      string
	MajorName string
	IsActive  bool
}

// BriefByExamNo mencari peserta berdasarkan nomor ujian; kunci map = nomor ujian.
func (s *StudentService) BriefByExamNo(ctx context.Context, nos []string) (map[string]StudentBrief, error) {
	out := make(map[string]StudentBrief, len(nos))
	if len(nos) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT s.id, s.exam_no, s.name, COALESCE(m.name, ''), s.is_active
		FROM students s LEFT JOIN majors m ON m.id = s.major_id
		WHERE s.exam_no = ANY($1)`, nos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b StudentBrief
		if err := rows.Scan(&b.ID, &b.ExamNo, &b.Name, &b.MajorName, &b.IsActive); err != nil {
			return nil, err
		}
		out[b.ExamNo] = b
	}
	return out, rows.Err()
}

// ExistingExamNos mengembalikan nomor ujian dari daftar yang sudah terdaftar.
func (s *StudentService) ExistingExamNos(ctx context.Context, nos []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if len(nos) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT exam_no FROM students WHERE exam_no = ANY($1)`, nos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var no string
		if err := rows.Scan(&no); err != nil {
			return nil, err
		}
		out[no] = true
	}
	return out, rows.Err()
}

// ReligionLookup memetakan kode dan nama agama (huruf besar) ke ID.
func (s *StudentService) ReligionLookup(ctx context.Context) (map[string]int16, error) {
	rows, err := s.q.ListReligions(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int16, len(rows)*2)
	for _, r := range rows {
		out[strings.ToUpper(r.Code)] = r.ID
		out[strings.ToUpper(r.Name)] = r.ID
	}
	return out, nil
}

// IsEmpty melaporkan apakah filter tidak membatasi apa pun (selain Q).
func (f StudentFilter) IsEmpty() bool {
	return f.MajorID == "" && f.GroupID == "" && f.RoomID == "" && f.EventID == "" && f.SessionID == ""
}

// IDSet mengembalikan himpunan ID peserta yang cocok dengan filter.
func (s *StudentService) IDSet(ctx context.Context, f StudentFilter) (map[uuid.UUID]bool, error) {
	ids := make([]pgtype.UUID, 5)
	for i, v := range []string{f.MajorID, f.GroupID, f.RoomID, f.EventID, f.SessionID} {
		u, err := nullableUUID(v)
		if err != nil {
			return nil, err
		}
		ids[i] = u
	}
	rows, err := s.q.ListStudentIDsFiltered(ctx, gen.ListStudentIDsFilteredParams{
		Q: textOrNull(f.Q), MajorID: ids[0], GroupID: ids[1], RoomID: ids[2], EventID: ids[3], SessionID: ids[4],
	})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		out[r] = true
	}
	return out, nil
}
