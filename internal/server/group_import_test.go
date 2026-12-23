package server

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/service"
)

// Urutan tempelan dipertahankan; peserta di ruang lain ditandai pindah.
func TestBuildMemberCheck(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	found := map[string]service.StudentBrief{
		"A1": {ID: a, ExamNo: "A1"}, "A2": {ID: b, ExamNo: "A2"}, "A3": {ID: c, ExamNo: "A3"},
	}
	v := buildMemberCheck([]string{"A3", "X9", "A1", "A2"}, found, map[uuid.UUID]bool{a: true}, map[uuid.UUID]string{b: "Ruang 2"})
	if v.New != 1 || v.Moved != 1 || v.AlreadyMember != 1 || !reflect.DeepEqual(v.Missing, []string{"X9"}) {
		t.Fatalf("hitungan salah: %+v", v)
	}
	if len(v.Rows) != 3 || v.Rows[0].ExamNo != "A3" || !v.Rows[1].Member || v.Rows[2].From != "Ruang 2" {
		t.Fatalf("baris salah: %+v", v.Rows)
	}
}

func TestSplitExamNos(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
		dup  int
	}{
		{"kolom excel", "2026-001\r\n2026-002\r\n2026-003\r\n", []string{"2026-001", "2026-002", "2026-003"}, 0},
		{"campuran pemisah", "2026-001, 2026-002;2026-003\t2026-004", []string{"2026-001", "2026-002", "2026-003", "2026-004"}, 0},
		{"ganda dihitung sekali", "A1\nA2\nA1\n A2 \nA3", []string{"A1", "A2", "A3"}, 2},
		{"kutip dari csv", `"A1","A2"`, []string{"A1", "A2"}, 0},
		{"kosong", " \n\n , ", nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, dup := splitExamNos(tc.raw)
			if !reflect.DeepEqual(got, tc.want) || dup != tc.dup {
				t.Fatalf("splitExamNos(%q) = %v, %d; mau %v, %d", tc.raw, got, dup, tc.want, tc.dup)
			}
		})
	}
}
