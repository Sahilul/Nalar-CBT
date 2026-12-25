package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

// ErrDeviceNotFound dikembalikan bila perangkat tidak ada.
var ErrDeviceNotFound = errors.New("perangkat tidak ditemukan")

// DeviceRow adalah baris daftar perangkat peserta.
type DeviceRow struct {
	ID          uuid.UUID  `json:"id"`
	StudentID   uuid.UUID  `json:"student_id"`
	ExamNo      string     `json:"exam_no"`
	StudentName string     `json:"student_name"`
	DeviceID    string     `json:"device_id"`
	OS          string     `json:"os"`
	Name        string     `json:"name"`
	IP          string     `json:"ip"`
	BlurCount   int32      `json:"blur_count"`
	Verified    bool       `json:"verified"`
	VerifiedAt  *time.Time `json:"verified_at"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
}

// DeviceService mengelola perangkat peserta.
type DeviceService struct {
	q *gen.Queries
}

// NewDeviceService membuat service perangkat.
func NewDeviceService(q *gen.Queries) *DeviceService {
	return &DeviceService{q: q}
}

// DeviceFilter menyaring daftar perangkat. Verified nil berarti semua.
type DeviceFilter struct {
	Q        string
	Verified *bool
}

// List mengembalikan perangkat dengan filter dan paginasi.
func (s *DeviceService) List(ctx context.Context, f DeviceFilter, page, perPage int) ([]DeviceRow, int64, error) {
	page, perPage = normPage(page, perPage)
	q, verified := textOrNull(f.Q), pgtype.Bool{}
	if f.Verified != nil {
		verified = pgtype.Bool{Bool: *f.Verified, Valid: true}
	}
	rows, err := s.q.ListDevices(ctx, gen.ListDevicesParams{
		Limit:    int32(perPage),              //nolint:gosec // dibatasi normPage
		Offset:   int32((page - 1) * perPage), //nolint:gosec // dibatasi normPage
		Q:        q,
		Verified: verified,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountDevices(ctx, gen.CountDevicesParams{Q: q, Verified: verified})
	if err != nil {
		return nil, 0, err
	}
	out := make([]DeviceRow, 0, len(rows))
	for _, r := range rows {
		var verifiedAt *time.Time
		if r.VerifiedAt.Valid {
			t := r.VerifiedAt.Time
			verifiedAt = &t
		}
		out = append(out, DeviceRow{
			ID:          r.ID,
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			DeviceID:    r.DeviceID,
			OS:          r.Os,
			Name:        r.Name,
			IP:          r.Ip,
			BlurCount:   r.BlurCount,
			Verified:    r.Verified,
			VerifiedAt:  verifiedAt,
			LastSeenAt:  r.LastSeenAt,
		})
	}
	return out, total, nil
}

// Register mencatat atau memperbarui perangkat peserta.
func (s *DeviceService) Register(ctx context.Context, studentID uuid.UUID, deviceID, os, name, ip string) (gen.Device, error) {
	return s.q.UpsertDevice(ctx, gen.UpsertDeviceParams{
		StudentID: studentID,
		DeviceID:  deviceID,
		Os:        os,
		Name:      name,
		Ip:        ip,
	})
}

// SetVerified menyetujui atau menolak perangkat.
func (s *DeviceService) SetVerified(ctx context.Context, id uuid.UUID, verified bool, by uuid.UUID) error {
	return s.q.SetDeviceVerified(ctx, gen.SetDeviceVerifiedParams{
		ID:         id,
		Verified:   verified,
		VerifiedBy: pgtype.UUID{Bytes: by, Valid: true},
	})
}

// Delete menghapus perangkat.
func (s *DeviceService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.q.DeleteDevice(ctx, id)
}

// IsVerified melaporkan apakah perangkat peserta sudah diverifikasi.
func (s *DeviceService) IsVerified(ctx context.Context, studentID uuid.UUID, deviceID string) (bool, error) {
	d, err := s.q.GetDeviceByStudentDevice(ctx, gen.GetDeviceByStudentDeviceParams{
		StudentID: studentID,
		DeviceID:  deviceID,
	})
	if err != nil {
		return false, ErrDeviceNotFound
	}
	return d.Verified, nil
}
