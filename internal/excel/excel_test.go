package excel

import (
	"bytes"
	"testing"
)

var testCols = []Column{
	{Key: "username", Header: "Username", Required: true, Example: "budi"},
	{Key: "nama", Header: "Nama", Required: true, Example: "Budi Santoso"},
	{Key: "email", Header: "Email"},
}

func TestTemplateAndParseRoundTrip(t *testing.T) {
	data, err := Template("Pengguna", testCols)
	if err != nil {
		t.Fatalf("Template: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("template kosong")
	}
	rep, err := ParseBytes(data, testCols)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	// Templat apa adanya hanya berisi baris contoh: tidak ada yang di-import.
	if len(rep.Rows) != 0 || len(rep.Errors) != 0 {
		t.Fatalf("baris contoh ikut terbaca: rows=%v errors=%v", rep.Rows, rep.Errors)
	}
}

// Baris contoh (L9) dilewati, baris di bawahnya tetap di-import. Contoh dari
// templat lama yang masih memuat password juga dikenali.
func TestParseSkipsExampleRow(t *testing.T) {
	cols := append([]Column{}, testCols...)
	cols = append(cols, Column{Key: "password", Header: "Password"})
	data, err := Export("Sheet1", []string{"Username", "Nama", "Email", "Password"}, [][]string{
		{"budi", "Budi Santoso", "", "Rahasia#123"},
		{"BUDI", "budi santoso", "", ""},
		{"siti", "Siti", "", "rahasiaSiti1"},
		{"budi", "Budi Hartono", "", ""},
	})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	rep, err := ParseBytes(data, cols)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("rows = %d (%v), mau 2 (siti dan budi hartono)", len(rep.Rows), rep.Rows)
	}
	if rep.Rows[0].Get("username") != "siti" || rep.Rows[0].Number != 4 {
		t.Fatalf("baris pertama = %+v", rep.Rows[0])
	}
	if rep.Rows[1].Get("nama") != "Budi Hartono" {
		t.Fatalf("baris yang hanya mirip contoh ikut dibuang: %+v", rep.Rows[1])
	}
}

func TestParseMissingRequired(t *testing.T) {
	data, err := Export("Sheet1", []string{"Username", "Nama", "Email"}, [][]string{
		{"budi", "", "budi@example.com"},
		{"", "", ""},
		{"siti", "Siti", ""},
	})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	rep, err := ParseBytes(data, testCols)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rep.Rows))
	}
	if rep.Rows[0].Get("username") != "siti" {
		t.Fatalf("unexpected row: %+v", rep.Rows[0])
	}
	if len(rep.Errors) != 1 {
		t.Fatalf("errors = %d, want 1", len(rep.Errors))
	}
	if rep.Errors[0].Row != 2 {
		t.Fatalf("error row = %d, want 2", rep.Errors[0].Row)
	}
}

func TestParseInvalidFile(t *testing.T) {
	if _, err := ParseBytes([]byte("bukan excel"), testCols); err == nil {
		t.Fatal("expected error for invalid file")
	}
}

func TestExport(t *testing.T) {
	data, err := Export("Peserta", []string{"No Ujian", "Nama"}, [][]string{
		{"9001", "Budi"},
		{"9002", "Siti"},
	})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("PK")) {
		t.Fatal("hasil export bukan file xlsx")
	}
}
