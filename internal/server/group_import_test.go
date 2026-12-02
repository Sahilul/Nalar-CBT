package server

import (
	"reflect"
	"testing"
)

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
