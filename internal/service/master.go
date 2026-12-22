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
)

// ErrNotFound menandakan data master tidak ditemukan.
var ErrNotFound = errors.New("data tidak ditemukan")

// Religion adalah agama referensi.
type Religion struct {
	ID   int16
	Code string
	Name string
}

// Major adalah jurusan.
type Major struct {
	ID   uuid.UUID
	Code string
	Name string
}

// Subject adalah mata pelajaran.
type Subject struct {
	ID           uuid.UUID
	Code         string
	Name         string
	ReligionIDs  []int16
	MajorIDs     []uuid.UUID
	CorrectorIDs []uuid.UUID
}

// Group adalah kelas/rombel.
type Group struct {
	ID          uuid.UUID
	ParentID    string
	Name        string
	MemberCount int64
}

// GroupMember adalah anggota group.
type GroupMember struct {
	ID        uuid.UUID
	ExamNo    string
	Name      string
	MajorName string
}

// MasterService mengelola data master.
type MasterService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewMasterService membuat MasterService.
func NewMasterService(pool *pgxpool.Pool) *MasterService {
	return &MasterService{q: gen.New(pool), pool: pool}
}

// Religions mengembalikan daftar agama.
func (s *MasterService) Religions(ctx context.Context) ([]Religion, error) {
	rows, err := s.q.ListReligions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Religion, 0, len(rows))
	for _, r := range rows {
		out = append(out, Religion{ID: r.ID, Code: r.Code, Name: r.Name})
	}
	return out, nil
}

// CreateReligion menambah agama referensi. Kode disimpan huruf kecil.
func (s *MasterService) CreateReligion(ctx context.Context, code, name string) (int16, error) {
	code, name = strings.ToLower(strings.TrimSpace(code)), strings.TrimSpace(name)
	if code == "" || name == "" {
		return 0, fmt.Errorf("%w: kode dan nama wajib", ErrValidation)
	}
	var id int16
	err := s.pool.QueryRow(ctx, `INSERT INTO religions (code, name) VALUES ($1, $2) RETURNING id`, code, name).Scan(&id)
	if err != nil {
		if IsUniqueViolation(err) {
			return 0, fmt.Errorf("%w: kode agama sudah dipakai", ErrValidation)
		}
		return 0, err
	}
	return id, nil
}

// Majors mengembalikan jurusan dengan paginasi.
func (s *MasterService) Majors(ctx context.Context, q string, page, perPage int) ([]Major, int64, error) {
	page, perPage = normPage(page, perPage)
	rows, err := s.q.ListMajors(ctx, gen.ListMajorsParams{
		Limit:  int32(perPage),              //nolint:gosec // dibatasi
		Offset: int32((page - 1) * perPage), //nolint:gosec // dibatasi
		Q:      textOrNull(q),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountMajors(ctx, textOrNull(q))
	if err != nil {
		return nil, 0, err
	}
	out := make([]Major, 0, len(rows))
	for _, r := range rows {
		out = append(out, Major{ID: r.ID, Code: r.Code, Name: r.Name})
	}
	return out, total, nil
}

// CreateMajor membuat jurusan baru.
func (s *MasterService) CreateMajor(ctx context.Context, code, name string) (uuid.UUID, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return uuid.Nil, fmt.Errorf("%w: kode dan nama wajib", ErrValidation)
	}
	m, err := s.q.CreateMajor(ctx, gen.CreateMajorParams{Code: code, Name: name})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, fmt.Errorf("%w: kode jurusan sudah dipakai", ErrValidation)
		}
		return uuid.Nil, err
	}
	return m.ID, nil
}

// UpdateMajor mengubah jurusan.
func (s *MasterService) UpdateMajor(ctx context.Context, id uuid.UUID, code, name string) error {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return fmt.Errorf("%w: kode dan nama wajib", ErrValidation)
	}
	err := s.q.UpdateMajor(ctx, gen.UpdateMajorParams{ID: id, Code: code, Name: name})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode jurusan sudah dipakai", ErrValidation)
	}
	return err
}

// DeleteMajors menghapus jurusan terpilih.
func (s *MasterService) DeleteMajors(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteMajors(ctx, ids)
}

// GetMajor mengambil satu jurusan.
func (s *MasterService) GetMajor(ctx context.Context, id uuid.UUID) (Major, error) {
	var m Major
	err := s.pool.QueryRow(ctx, "SELECT id, code, name FROM majors WHERE id = $1", id).
		Scan(&m.ID, &m.Code, &m.Name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Major{}, ErrNotFound
		}
		return Major{}, err
	}
	return m, nil
}

// Subjects mengembalikan mapel dengan paginasi.
func (s *MasterService) Subjects(ctx context.Context, q string, page, perPage int) ([]Subject, int64, error) {
	page, perPage = normPage(page, perPage)
	rows, err := s.q.ListSubjects(ctx, gen.ListSubjectsParams{
		Limit:  int32(perPage),              //nolint:gosec // dibatasi
		Offset: int32((page - 1) * perPage), //nolint:gosec // dibatasi
		Q:      textOrNull(q),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountSubjects(ctx, textOrNull(q))
	if err != nil {
		return nil, 0, err
	}
	out := make([]Subject, 0, len(rows))
	for _, r := range rows {
		out = append(out, Subject{
			ID:           r.ID,
			Code:         r.Code,
			Name:         r.Name,
			ReligionIDs:  r.ReligionIds,
			MajorIDs:     r.MajorIds,
			CorrectorIDs: r.CorrectorIds,
		})
	}
	return out, total, nil
}

// GetSubject mengambil satu mapel.
func (s *MasterService) GetSubject(ctx context.Context, id uuid.UUID) (Subject, error) {
	r, err := s.q.GetSubject(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Subject{}, ErrNotFound
		}
		return Subject{}, err
	}
	return Subject{
		ID:           r.ID,
		Code:         r.Code,
		Name:         r.Name,
		ReligionIDs:  r.ReligionIds,
		MajorIDs:     r.MajorIds,
		CorrectorIDs: r.CorrectorIds,
	}, nil
}

// SubjectInput adalah masukan mapel.
type SubjectInput struct {
	Code         string
	Name         string
	ReligionIDs  []int16
	MajorIDs     []uuid.UUID
	CorrectorIDs []uuid.UUID
}

// CreateSubject membuat mapel beserta relasinya.
func (s *MasterService) CreateSubject(ctx context.Context, in SubjectInput) (uuid.UUID, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return uuid.Nil, fmt.Errorf("%w: kode dan nama wajib", ErrValidation)
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := gen.New(tx)
		sub, err := q.CreateSubject(ctx, gen.CreateSubjectParams{Code: in.Code, Name: in.Name})
		if err != nil {
			return err
		}
		id = sub.ID
		return saveSubjectRelations(ctx, q, id, in)
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, fmt.Errorf("%w: kode mapel sudah dipakai", ErrValidation)
		}
		return uuid.Nil, err
	}
	return id, nil
}

// UpdateSubject mengubah mapel beserta relasinya.
func (s *MasterService) UpdateSubject(ctx context.Context, id uuid.UUID, in SubjectInput) error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return fmt.Errorf("%w: kode dan nama wajib", ErrValidation)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := gen.New(tx)
		if err := q.UpdateSubject(ctx, gen.UpdateSubjectParams{ID: id, Code: in.Code, Name: in.Name}); err != nil {
			return err
		}
		if err := q.DeleteSubjectReligions(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteSubjectMajors(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteSubjectCorrectors(ctx, id); err != nil {
			return err
		}
		return saveSubjectRelations(ctx, q, id, in)
	})
	if err != nil && IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode mapel sudah dipakai", ErrValidation)
	}
	return err
}

// DeleteSubjects menghapus mapel terpilih.
func (s *MasterService) DeleteSubjects(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteSubjects(ctx, ids)
}

// Gurus mengembalikan daftar guru aktif untuk pilihan korektor.
func (s *MasterService) Gurus(ctx context.Context) ([]UserOption, error) {
	rows, err := s.q.ListGuru(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]UserOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserOption{ID: r.ID, Username: r.Username, Name: r.Name})
	}
	return out, nil
}

// UserOption adalah pilihan pengguna.
type UserOption struct {
	ID       uuid.UUID
	Username string
	Name     string
}

func saveSubjectRelations(ctx context.Context, q *gen.Queries, id uuid.UUID, in SubjectInput) error {
	for _, rid := range in.ReligionIDs {
		if err := q.InsertSubjectReligion(ctx, gen.InsertSubjectReligionParams{SubjectID: id, ReligionID: rid}); err != nil {
			return err
		}
	}
	for _, mid := range in.MajorIDs {
		if err := q.InsertSubjectMajor(ctx, gen.InsertSubjectMajorParams{SubjectID: id, MajorID: mid}); err != nil {
			return err
		}
	}
	for _, uid := range in.CorrectorIDs {
		if err := q.InsertSubjectCorrector(ctx, gen.InsertSubjectCorrectorParams{SubjectID: id, UserID: uid}); err != nil {
			return err
		}
	}
	return nil
}

// Groups mengembalikan semua group (flat, dengan parent).
func (s *MasterService) Groups(ctx context.Context) ([]Group, error) {
	rows, err := s.q.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(rows))
	for _, r := range rows {
		g := Group{ID: r.ID, Name: r.Name, MemberCount: r.MemberCount}
		if r.ParentID.Valid {
			g.ParentID = uuid.UUID(r.ParentID.Bytes).String()
		}
		out = append(out, g)
	}
	return out, nil
}

// CreateGroup membuat group baru.
func (s *MasterService) CreateGroup(ctx context.Context, parentID, name string) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("%w: nama group wajib", ErrValidation)
	}
	pid, err := nullableUUID(parentID)
	if err != nil {
		return uuid.Nil, err
	}
	g, err := s.q.CreateGroup(ctx, gen.CreateGroupParams{ParentID: pid, Name: name})
	if err != nil {
		return uuid.Nil, err
	}
	return g.ID, nil
}

// UpdateGroup mengubah group.
func (s *MasterService) UpdateGroup(ctx context.Context, id uuid.UUID, parentID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: nama group wajib", ErrValidation)
	}
	pid, err := nullableUUID(parentID)
	if err != nil {
		return err
	}
	if pid.Valid && uuid.UUID(pid.Bytes) == id {
		return fmt.Errorf("%w: group tidak boleh menjadi induk dirinya", ErrValidation)
	}
	return s.q.UpdateGroup(ctx, gen.UpdateGroupParams{ID: id, ParentID: pid, Name: name})
}

// DeleteGroups menghapus group terpilih. Ditolak bila sub-groupnya tidak ikut
// dipilih, atau masih menjadi target jadwal hari ini, mendatang, atau yang
// sedang dikerjakan: peserta jadwal itu akan kehilangan ujiannya.
func (s *MasterService) DeleteGroups(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LockGroupsForDelete(ctx, ids); err != nil {
		return err
	}
	parents, err := q.ListGroupsWithOtherChildren(ctx, ids)
	if err != nil {
		return err
	}
	if len(parents) > 0 {
		return fmt.Errorf("%w: group %s masih punya sub-group. Pilih juga sub-groupnya, atau pindahkan dulu ke induk lain", ErrValidation, joinSome(parents, 5))
	}
	busy, err := q.ListGroupOpenSchedules(ctx, gen.ListGroupOpenSchedulesParams{Ids: ids, Today: Today()})
	if err != nil {
		return err
	}
	if len(busy) > 0 {
		return fmt.Errorf("%w: group masih dipakai jadwal %s. Ganti target group jadwal itu dulu", ErrValidation, joinSome(busy, 5))
	}
	if err := q.DeleteGroups(ctx, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// joinSome menggabungkan paling banyak n nama; sisanya ditulis jumlahnya.
func joinSome(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s, dan %d lainnya", strings.Join(names[:n], ", "), len(names)-n)
}

// GroupMembers mengembalikan anggota group.
func (s *MasterService) GroupMembers(ctx context.Context, groupID uuid.UUID) ([]GroupMember, error) {
	rows, err := s.q.ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, err
	}
	out := make([]GroupMember, 0, len(rows))
	for _, r := range rows {
		m := GroupMember{ID: r.ID, ExamNo: r.ExamNo, Name: r.Name}
		if r.MajorName.Valid {
			m.MajorName = r.MajorName.String
		}
		out = append(out, m)
	}
	return out, nil
}

// AddGroupMembers menambahkan peserta ke group.
func (s *MasterService) AddGroupMembers(ctx context.Context, groupID uuid.UUID, studentIDs []uuid.UUID) error {
	for _, sid := range studentIDs {
		if err := s.q.AddGroupMember(ctx, gen.AddGroupMemberParams{GroupID: groupID, StudentID: sid}); err != nil {
			if IsUniqueViolation(err) {
				continue
			}
			return err
		}
	}
	return nil
}

// RemoveGroupMembers mengeluarkan peserta dari group.
func (s *MasterService) RemoveGroupMembers(ctx context.Context, groupID uuid.UUID, studentIDs []uuid.UUID) error {
	if len(studentIDs) == 0 {
		return nil
	}
	return s.q.RemoveGroupMembers(ctx, gen.RemoveGroupMembersParams{GroupID: groupID, Column2: studentIDs})
}

func normPage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 5000 { // 5000 = pilihan "Semua" (web.PerPageAll)
		perPage = 25
	}
	return page, perPage
}
