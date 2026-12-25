package server

import (
	"testing"

	"nalar/internal/importer"
)

func TestImportItemsPage(t *testing.T) {
	// Nomor 1-60 tanpa nomor 10, supaya posisi dan nomor tidak selalu sama.
	var items []importPlanItem
	for n := 1; n <= 60; n++ {
		if n != 10 {
			items = append(items, importPlanItem{StagedQuestion: importer.StagedQuestion{Number: n}})
		}
	}
	cases := []struct {
		name                         string
		page, per, number            int
		wantPage, wantFirst, wantLen int
	}{
		{"halaman pertama", 1, 25, 0, 1, 1, 25},
		{"halaman terakhir", 3, 25, 0, 3, 52, 9},
		{"halaman kejauhan dipindah ke terakhir", 9, 25, 0, 3, 52, 9},
		{"halaman nol", 0, 25, 0, 1, 1, 25},
		{"nomor dari peta", 1, 25, 26, 1, 1, 25},
		{"nomor dari peta di halaman kedua", 1, 25, 27, 2, 27, 25},
		{"nomor yang tidak ada di berkas", 2, 25, 10, 2, 27, 25},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, page := importItemsPage(items, tc.page, tc.per, tc.number)
			if page != tc.wantPage || len(got) != tc.wantLen || got[0].Number != tc.wantFirst {
				t.Fatalf("halaman %d, %d item mulai nomor %d; mau %d, %d, %d", page, len(got), got[0].Number, tc.wantPage, tc.wantLen, tc.wantFirst)
			}
		})
	}
	if got, page := importItemsPage(nil, 4, 25, 3); len(got) != 0 || page != 1 {
		t.Fatalf("daftar kosong: %d item, halaman %d", len(got), page)
	}
}
