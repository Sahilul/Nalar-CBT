package service

import (
	"context"
	"math"
	"sort"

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
	// State: "none" (belum ikut), "pending" (menunggu koreksi/nilai),
	// "running" (sedang mengerjakan), "scored" (punya nilai).
	State string `json:"state"`
}

// LedgerRow adalah satu baris ledger (peserta) dengan kolom per jadwal.
type LedgerRow struct {
	StudentID   uuid.UUID    `json:"student_id"`
	ExamNo      string       `json:"exam_no"`
	StudentName string       `json:"student_name"`
	MajorName   string       `json:"major_name"`
	Cells       []LedgerCell `json:"cells"`
	Total       float64      `json:"total"`
	Average     *float64     `json:"average"`
	// Rank adalah peringkat berdasarkan total (nilai sama = peringkat sama);
	// 0 bila peserta belum punya nilai sama sekali.
	Rank int `json:"rank"`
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
	// ClassAverage adalah rata-rata tiap kolom dari peserta yang punya nilai.
	ClassAverage []*float64 `json:"class_average"`
}

// Keep menyisakan baris peserta yang ada di set (nil = semua) lalu
// menghitung ulang rata-rata, peringkat, dan rata-rata kelas.
func (l *Ledger) Keep(set map[uuid.UUID]bool) {
	if set != nil {
		kept := l.Rows[:0]
		for _, r := range l.Rows {
			if set[r.StudentID] {
				kept = append(kept, r)
			}
		}
		l.Rows = kept
	}
	l.finalize()
}

func (l *Ledger) finalize() {
	sums := make([]float64, len(l.Columns))
	counts := make([]int, len(l.Columns))
	type ranked struct {
		i     int
		total float64
	}
	var order []ranked
	for i := range l.Rows {
		r := &l.Rows[i]
		r.Total, r.Average, r.Rank = 0, nil, 0
		n := 0
		for ci := range r.Cells {
			c := &r.Cells[ci]
			c.State = ledgerState(c.Status, c.Score)
			if c.Score != nil {
				r.Total += *c.Score
				n++
				if ci < len(sums) {
					sums[ci] += *c.Score
					counts[ci]++
				}
			}
		}
		r.Total = math.Round(r.Total*100) / 100
		if n > 0 {
			avg := math.Round(r.Total/float64(n)*100) / 100
			r.Average = &avg
			order = append(order, ranked{i, r.Total})
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return order[a].total > order[b].total })
	for k, o := range order {
		rank := k + 1
		if k > 0 && o.total == order[k-1].total {
			rank = l.Rows[order[k-1].i].Rank
		}
		l.Rows[o.i].Rank = rank
	}
	l.ClassAverage = make([]*float64, len(l.Columns))
	for ci := range l.Columns {
		if counts[ci] > 0 {
			v := math.Round(sums[ci]/float64(counts[ci])*100) / 100
			l.ClassAverage[ci] = &v
		}
	}
}

func ledgerState(status string, score *float64) string {
	switch {
	case score != nil:
		return "scored"
	case status == "":
		return "none"
	case status == "submitted" || status == "graded":
		return "pending"
	case status == "not_started":
		return "none"
	}
	return "running"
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
	}
	// Kolom bisa bertambah setelah baris dibuat; samakan panjang cells di semua baris.
	for i := range out.Rows {
		for len(out.Rows[i].Cells) < len(out.Columns) {
			c := out.Columns[len(out.Rows[i].Cells)]
			out.Rows[i].Cells = append(out.Rows[i].Cells, LedgerCell{ScheduleID: c.ScheduleID, ScheduleName: c.ScheduleName, SubjectName: c.SubjectName})
		}
	}
	out.finalize()
	return out, nil
}
