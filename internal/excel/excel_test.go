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
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rep.Rows))
	}
	if got := rep.Rows[0].Get("username"); got != "budi" {
		t.Fatalf("username = %q", got)
	}
	if rep.Rows[0].Number != 2 {
		t.Fatalf("row number = %d, want 2", rep.Rows[0].Number)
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
