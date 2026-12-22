package web

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestCardPages(t *testing.T) {
	cards := make([]PrintCard, 17)
	pages := cardPages(cards)
	if len(pages) != 3 || len(pages[0]) != 8 || len(pages[2]) != 1 {
		t.Fatalf("halaman = %d", len(pages))
	}
	if len(cardPages(nil)) != 0 {
		t.Fatal("tanpa kartu seharusnya tanpa halaman")
	}
}

func TestPrintCardsPassword(t *testing.T) {
	var buf bytes.Buffer
	p := PrintCards{EventName: "PAS", HeadTitle: "Kepala Sekolah", Cards: []PrintCard{{ExamNo: "P01", StudentName: "Ani", Password: "rahasia1"}}}
	if err := PrintCardsPage(p).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"rahasia1", "Tempel foto 3×4", "NIP ........................"} {
		if !strings.Contains(out, want) {
			t.Errorf("kartu tidak memuat %q", want)
		}
	}
	// Password lama yang hanya tersimpan sebagai hash: titik-titik.
	buf.Reset()
	p.Cards[0].Password = ""
	if err := PrintCardsPage(p).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<dd class="k-pass">............</dd>`) {
		t.Error("kartu tanpa password seharusnya memuat titik-titik")
	}
}

// Berita acara kosong tidak boleh memuat data kehadiran; yang terisi memuat.
func TestPrintMinutesFilled(t *testing.T) {
	sheet := PrintSheet{EventName: "PAS", ScheduleName: "Matematika", RoomName: "R01", Total: 3,
		Present: 2, AbsentNos: []string{"P09"}, StartClock: "07.31", EndClock: "09.00", DayName: "Senin", DateText: "21 Desember 2026"}
	var buf bytes.Buffer
	sheet.Filled = true
	if err := PrintMinutesPage(PrintSheets{Sheets: []PrintSheet{sheet}}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"P09", "07.31", "09.00", "2 orang"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("berita acara terisi tidak memuat %q", want)
		}
	}
	buf.Reset()
	sheet.Filled = false
	sheet.StartClock, sheet.EndClock = "", ""
	if err := PrintMinutesPage(PrintSheets{Sheets: []PrintSheet{sheet}}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "P09") || strings.Contains(buf.String(), "2 orang") {
		t.Error("berita acara kosong memuat data kehadiran")
	}
	if !strings.Contains(buf.String(), "3 orang") {
		t.Error("berita acara kosong tetap memuat jumlah peserta seharusnya")
	}
}

// Nomor tanda tangan ganjil di kolom kiri, genap di kolom kanan.
func TestPrintAttendanceAlternates(t *testing.T) {
	sheet := PrintSheet{Rows: []PrintSheetRow{{Number: 1, ExamNo: "P01"}, {Number: 2, ExamNo: "P02"}}}
	var buf bytes.Buffer
	if err := PrintAttendancePage(PrintSheets{Sheets: []PrintSheet{sheet}}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `<td class="ttd">1.</td><td class="ttd"></td>`) {
		t.Error("nomor 1 seharusnya di kolom kiri")
	}
	if !strings.Contains(out, `<td class="ttd"></td><td class="ttd">2.</td>`) {
		t.Error("nomor 2 seharusnya di kolom kanan")
	}
}
