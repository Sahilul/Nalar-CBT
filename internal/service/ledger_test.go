package service

import (
	"testing"

	"github.com/google/uuid"
)

func f64(v float64) *float64 { return &v }

func TestLedgerRankTiesAndAverages(t *testing.T) {
	l := Ledger{
		Columns: []LedgerColumn{{}, {}},
		Rows: []LedgerRow{
			{StudentID: uuid.New(), Cells: []LedgerCell{{Status: "graded", Score: f64(80)}, {Status: "graded", Score: f64(90)}}},
			{StudentID: uuid.New(), Cells: []LedgerCell{{Status: "graded", Score: f64(100)}, {Status: "graded", Score: f64(70)}}},
			{StudentID: uuid.New(), Cells: []LedgerCell{{Status: "graded", Score: f64(60)}, {Status: "submitted"}}},
			{StudentID: uuid.New(), Cells: []LedgerCell{{}, {}}},
		},
	}
	l.Keep(nil)
	if l.Rows[0].Rank != 1 || l.Rows[1].Rank != 1 || l.Rows[2].Rank != 3 || l.Rows[3].Rank != 0 {
		t.Fatalf("peringkat salah: %d %d %d %d", l.Rows[0].Rank, l.Rows[1].Rank, l.Rows[2].Rank, l.Rows[3].Rank)
	}
	if *l.Rows[2].Average != 60 || l.Rows[3].Average != nil {
		t.Fatal("rata-rata peserta hanya dari nilai yang ada")
	}
	if l.Rows[2].Cells[1].State != "pending" || l.Rows[3].Cells[0].State != "none" {
		t.Fatal("keadaan sel salah")
	}
	if *l.ClassAverage[0] != 80 || *l.ClassAverage[1] != 80 {
		t.Fatalf("rata-rata kelas: %v %v", *l.ClassAverage[0], *l.ClassAverage[1])
	}
	keep := map[uuid.UUID]bool{l.Rows[2].StudentID: true}
	l.Keep(keep)
	if len(l.Rows) != 1 || l.Rows[0].Rank != 1 {
		t.Fatal("peringkat dihitung ulang setelah disaring")
	}
}
