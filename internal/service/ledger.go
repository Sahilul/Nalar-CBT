package service

import (
	"context"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
)

// LedgerCell adalah nilai satu peserta pada satu jadwal.
type LedgerCell struct {
	ScheduleID   uuid.UUID `json:"schedule_id"`
	ScheduleName string    `json:"schedule_name"`
	SubjectName  string    `json:"subject_name"`
	Status       string    `json:"status"`
	Score        *float64  `json:"score"`
}

// LedgerRow adalah satu baris ledger (peserta) dengan kolom per jadwal.
type LedgerRow struct {
	StudentID   uuid.UUID    `json:"student_id"`
	ExamNo      string       `json:"exam_no"`
	StudentName string       `json:"student_name"`
	MajorName   string       `json:"major_name"`
	Cells       []LedgerCell `json:"cells"`
	Total       float64      `json:"total"`
}

// LedgerColumn adalah kolom jadwal pada ledger.
type LedgerColumn struct {
	ScheduleID   uuid.UUID `json:"schedule_id"`
	ScheduleName string    `json:"schedule_name"`
	SubjectName  string    `json:"subject_name"`
}

// Ledger adalah rekap nilai peserta per event.
type Ledger struct {
	EventID uuid.UUID      `json:"event_id"`
	Columns []LedgerColumn `json:"columns"`
	Rows    []LedgerRow    `json:"rows"`
}

// LedgerService mengelola ledger nilai peserta.
type LedgerService struct {
	q *gen.Queries
}

// NewLedgerService membuat service ledger.
func NewLedgerService(q *gen.Queries) *LedgerService {
	return &LedgerService{q: q}
}

// ByEvent membangun ledger peserta untuk satu event.
func (s *LedgerService) ByEvent(ctx context.Context, eventID uuid.UUID) (Ledger, error) {
	rows, err := s.q.ListEventLedger(ctx, eventID)
	if err != nil {
		return Ledger{}, err
	}
	out := Ledger{EventID: eventID, Columns: []LedgerColumn{}, Rows: []LedgerRow{}}
	colIdx := map[uuid.UUID]int{}
	rowIdx := map[uuid.UUID]int{}
	for _, r := range rows {
		ci, ok := colIdx[r.ScheduleID]
		if !ok {
			ci = len(out.Columns)
			colIdx[r.ScheduleID] = ci
			out.Columns = append(out.Columns, LedgerColumn{
				ScheduleID:   r.ScheduleID,
				ScheduleName: r.ScheduleName,
				SubjectName:  r.SubjectName.String,
			})
		}
		ri, ok := rowIdx[r.StudentID]
		if !ok {
			ri = len(out.Rows)
			rowIdx[r.StudentID] = ri
			out.Rows = append(out.Rows, LedgerRow{
				StudentID:   r.StudentID,
				ExamNo:      r.ExamNo,
				StudentName: r.StudentName,
				MajorName:   r.MajorName.String,
				Cells:       make([]LedgerCell, len(out.Columns)),
			})
		}
		// Pastikan panjang cells mengikuti jumlah kolom terbaru.
		for len(out.Rows[ri].Cells) < len(out.Columns) {
			out.Rows[ri].Cells = append(out.Rows[ri].Cells, LedgerCell{})
		}
		score := numericToPtr(r.Score)
		out.Rows[ri].Cells[ci] = LedgerCell{
			ScheduleID:   r.ScheduleID,
			ScheduleName: r.ScheduleName,
			SubjectName:  r.SubjectName.String,
			Status:       r.Status,
			Score:        score,
		}
		if score != nil {
			out.Rows[ri].Total += *score
		}
	}
	// Kolom bisa bertambah setelah baris dibuat; samakan panjang cells di semua baris.
	for i := range out.Rows {
		for len(out.Rows[i].Cells) < len(out.Columns) {
			c := out.Columns[len(out.Rows[i].Cells)]
			out.Rows[i].Cells = append(out.Rows[i].Cells, LedgerCell{ScheduleID: c.ScheduleID, ScheduleName: c.ScheduleName, SubjectName: c.SubjectName})
		}
	}
	return out, nil
}
