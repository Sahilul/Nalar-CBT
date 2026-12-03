package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

// Sesi adalah data master (Master > Sesi): sif peserta yang berlaku untuk
// semua event (docs/spec/sesi-ulang.md). Setiap peserta punya satu sesi;
// jadwal membuka satu sesi pada satu waktu.

// ErrNotReady dikembalikan saat sesi jadwal dibuka tetapi cek kesiapan gagal.
var ErrNotReady = errors.New("jadwal belum siap")

// Session adalah satu sesi master.
type Session struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Position     int32     `json:"position"`
	StudentCount int64     `json:"student_count"`
}

// ListSessions mengembalikan semua sesi, urut posisi (untuk pilihan).
func (s *EventService) ListSessions(ctx context.Context) ([]Session, error) {
	out, _, err := s.SessionPage(ctx, "", 1, 1000)
	return out, err
}

// SessionPage mengembalikan sesi per halaman untuk Master > Sesi.
func (s *EventService) SessionPage(ctx context.Context, q string, page, perPage int) ([]Session, int64, error) {
	page, perPage = normPage(page, perPage)
	rows, err := s.q.ListExamSessions(ctx, gen.ListExamSessionsParams{
		Q: textOrNull(q), Limit: int32(perPage), Offset: int32((page - 1) * perPage), //nolint:gosec // dibatasi normPage
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountExamSessions(ctx, textOrNull(q))
	if err != nil {
		return nil, 0, err
	}
	out := make([]Session, 0, len(rows))
	for _, r := range rows {
		out = append(out, Session{ID: r.ID, Code: r.Code, Name: r.Name, Position: r.Position, StudentCount: r.StudentCount})
	}
	return out, total, nil
}

// GetSession mengambil satu sesi.
func (s *EventService) GetSession(ctx context.Context, id uuid.UUID) (Session, error) {
	r, err := s.q.GetExamSession(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrNotFound
		}
		return Session{}, err
	}
	return Session{ID: r.ID, Code: r.Code, Name: r.Name, Position: r.Position, StudentCount: r.StudentCount}, nil
}

// CreateSession menambah sesi di akhir urutan.
func (s *EventService) CreateSession(ctx context.Context, code, name string) (uuid.UUID, error) {
	code, name, err := sessionInput(code, name)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := s.q.CreateExamSession(ctx, gen.CreateExamSessionParams{Code: code, Name: name})
	if IsUniqueViolation(err) {
		return uuid.Nil, fmt.Errorf("%w: kode sesi %s sudah dipakai", ErrValidation, code)
	}
	return id, err
}

// UpdateSession mengubah kode dan nama sesi.
func (s *EventService) UpdateSession(ctx context.Context, id uuid.UUID, code, name string) error {
	code, name, err := sessionInput(code, name)
	if err != nil {
		return err
	}
	err = s.q.UpdateExamSession(ctx, gen.UpdateExamSessionParams{ID: id, Code: code, Name: name})
	if IsUniqueViolation(err) {
		return fmt.Errorf("%w: kode sesi %s sudah dipakai", ErrValidation, code)
	}
	return err
}

// DeleteSessions menghapus sesi. Ditolak bila sesi masih dipakai peserta atau
// sedang dibuka di jadwal.
func (s *EventService) DeleteSessions(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	used, err := s.q.SessionsInUse(ctx, ids)
	if err != nil {
		return err
	}
	if len(used) > 0 {
		parts := make([]string, 0, len(used))
		for _, u := range used {
			var why []string
			if u.Students > 0 {
				why = append(why, strconv.Itoa(int(u.Students))+" peserta")
			}
			if u.Schedules > 0 {
				why = append(why, "dibuka di "+strconv.Itoa(int(u.Schedules))+" jadwal")
			}
			parts = append(parts, u.Name+" ("+strings.Join(why, ", ")+")")
		}
		return fmt.Errorf("%w: sesi masih dipakai: %s. Pindahkan pesertanya atau tutup jadwalnya dulu", ErrValidation, strings.Join(parts, "; "))
	}
	return s.q.DeleteExamSessions(ctx, ids)
}

// OpenSession membuka sesi jadwal (sessionID uuid.Nil = tutup). Cek kesiapan
// harus lolos; bila tidak, hasil cek dikembalikan bersama ErrNotReady.
func (s *EventService) OpenSession(ctx context.Context, scheduleID, sessionID uuid.UUID) (Readiness, error) {
	if _, err := s.GetSchedule(ctx, scheduleID); err != nil {
		return Readiness{}, err
	}
	if sessionID == uuid.Nil {
		_, err := s.q.OpenScheduleSession(ctx, gen.OpenScheduleSessionParams{ID: scheduleID})
		return Readiness{OK: true}, err
	}
	if _, err := s.GetSession(ctx, sessionID); err != nil {
		return Readiness{}, fmt.Errorf("%w: sesi tidak ditemukan", ErrValidation)
	}
	ready, err := s.CheckReadiness(ctx, scheduleID)
	if err != nil {
		return Readiness{}, err
	}
	if !ready.OK {
		return ready, ErrNotReady
	}
	_, err = s.q.OpenScheduleSession(ctx, gen.OpenScheduleSessionParams{ID: scheduleID, OpenSessionID: pgUUID(sessionID)})
	return ready, err
}

// OpenSessionResult adalah hasil buka/tutup sesi untuk banyak jadwal.
type OpenSessionResult struct {
	Done    int      `json:"done"`
	Skipped []string `json:"skipped"` // "Nama jadwal (alasan)"
}

// OpenSessionMany membuka sesi yang sama (uuid.Nil = tutup) di banyak jadwal.
// Jadwal yang belum siap dilewati.
func (s *EventService) OpenSessionMany(ctx context.Context, scheduleIDs []uuid.UUID, sessionID uuid.UUID) (OpenSessionResult, error) {
	res := OpenSessionResult{Skipped: []string{}}
	for _, id := range scheduleIDs {
		ready, err := s.OpenSession(ctx, id, sessionID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if errors.Is(err, ErrNotReady) {
			name := id.String()
			if sc, gerr := s.GetSchedule(ctx, id); gerr == nil {
				name = sc.Name
			}
			res.Skipped = append(res.Skipped, name+" ("+strings.Join(ready.Problems, "; ")+")")
			continue
		}
		if err != nil {
			return res, err
		}
		res.Done++
	}
	return res, nil
}

// TodayScheduleIDs mengembalikan jadwal dengan tanggal ujian hari ini.
func (s *EventService) TodayScheduleIDs(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.q.ListTodaySchedulesForOpen(ctx, Today())
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// Today adalah tanggal hari ini di zona aplikasi (TZ), untuk query yang
// membandingkan tanggal ujian. CURRENT_DATE di database memakai zona UTC.
func Today() pgtype.Date {
	now := time.Now()
	return pgtype.Date{Time: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func sessionInput(code, name string) (string, string, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return "", "", fmt.Errorf("%w: kode dan nama sesi wajib diisi", ErrValidation)
	}
	return code, name, nil
}
