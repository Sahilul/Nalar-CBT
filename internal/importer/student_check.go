package importer

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nalar/internal/excel"
	"nalar/internal/service"
)

// Issue adalah satu temuan pemeriksaan berkas import peserta.
type Issue struct {
	Row     int    `json:"row"`
	Kind    string `json:"kind"`
	ExamNo  string `json:"exam_no,omitempty"`
	Message string `json:"message"`
}

// CheckReport adalah hasil pemeriksaan berkas sebelum import.
type CheckReport struct {
	Total    int     `json:"total"`
	Valid    int     `json:"valid"`
	Empty    int     `json:"empty"`
	Dup      int     `json:"dup"`
	Exists   int     `json:"exists"`
	Issues   []Issue `json:"issues"`
	Warnings []Issue `json:"warnings"`
	rows     []excel.Row
}

// Rows mengembalikan baris yang lolos pemeriksaan.
func (r *CheckReport) Rows() []excel.Row { return r.rows }

// Check memeriksa berkas: kolom wajib kosong, No Ujian dobel di berkas, dan
// No Ujian yang sudah terdaftar. Kode jurusan/agama tak dikenal hanya peringatan.
func (s *StudentImporter) Check(ctx context.Context, data []byte, cols []excel.Column) (*CheckReport, error) {
	rep, err := excel.ParseBytes(data, cols)
	if err != nil {
		return nil, err
	}
	out := &CheckReport{Total: len(rep.Rows) + len(rep.Errors)}
	for _, e := range rep.Errors {
		out.Issues = append(out.Issues, Issue{Row: e.Row, Kind: "kosong", Message: strings.Replace(e.Message, "kolom wajib kosong: ", "Kolom wajib kosong: ", 1)})
		out.Empty++
	}

	seen := make(map[string][]int, len(rep.Rows))
	nos := make([]string, 0, len(rep.Rows))
	for _, row := range rep.Rows {
		no := row.Get("exam_no")
		if _, ok := seen[no]; !ok {
			nos = append(nos, no)
		}
		seen[no] = append(seen[no], row.Number)
	}
	exists, err := s.students.ExistingExamNos(ctx, nos)
	if err != nil {
		return nil, err
	}
	majors, err := s.students.MajorLookup(ctx)
	if err != nil {
		return nil, err
	}
	religions, err := s.students.ReligionLookup(ctx)
	if err != nil {
		return nil, err
	}
	sessions, err := s.students.SessionLookup(ctx)
	if err != nil {
		return nil, err
	}

	for _, row := range rep.Rows {
		no := row.Get("exam_no")
		if at := seen[no]; len(at) > 1 {
			out.Issues = append(out.Issues, Issue{Row: row.Number, Kind: "dobel", ExamNo: no,
				Message: "No Ujian " + no + " dobel di berkas (baris " + joinInts(at) + ")"})
			out.Dup++
			continue
		}
		if exists[no] {
			out.Issues = append(out.Issues, Issue{Row: row.Number, Kind: "terdaftar", ExamNo: no,
				Message: "No Ujian " + no + " sudah terdaftar"})
			out.Exists++
			continue
		}
		if lookupCode(sessions, row.Get("sesi")) == "" {
			out.Issues = append(out.Issues, Issue{Row: row.Number, Kind: "sesi", ExamNo: no, Message: sessionCodeMsg(row.Get("sesi"))})
			out.Empty++
			continue
		}
		if v := row.Get("major"); v != "" && lookupCode(majors, v) == "" {
			out.Warnings = append(out.Warnings, Issue{Row: row.Number, Kind: "kode", ExamNo: no,
				Message: fmt.Sprintf("Kode jurusan %q tidak dikenal, dikosongkan", v)})
		}
		if v := row.Get("agama"); v != "" && lookupReligion(religions, v) == 0 {
			out.Warnings = append(out.Warnings, Issue{Row: row.Number, Kind: "kode", ExamNo: no,
				Message: fmt.Sprintf("Kode agama %q tidak dikenal, dikosongkan", v)})
		}
		out.rows = append(out.rows, row)
	}
	out.Valid = len(out.rows)
	sort.SliceStable(out.Issues, func(i, j int) bool { return out.Issues[i].Row < out.Issues[j].Row })
	return out, nil
}

// Progress dipanggil setiap satu baris selesai diproses.
type Progress func(done, created int, fail *Issue)

// ImportRows membuat peserta dari baris yang sudah diperiksa. Password yang
// dibuat sistem (kolom Password kosong) dikembalikan, dipetakan ke no ujian.
func (s *StudentImporter) ImportRows(ctx context.Context, rows []excel.Row, fn Progress) (int, []service.StudentCredential, error) {
	var creds []service.StudentCredential
	majors, err := s.students.MajorLookup(ctx)
	if err != nil {
		return 0, nil, err
	}
	religions, err := s.students.ReligionLookup(ctx)
	if err != nil {
		return 0, nil, err
	}
	sessions, err := s.students.SessionLookup(ctx)
	if err != nil {
		return 0, nil, err
	}
	created := 0
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return created, creds, err
		}
		in := service.StudentInput{
			ExamNo:     row.Get("exam_no"),
			Name:       row.Get("nama"),
			MajorID:    lookupCode(majors, row.Get("major")),
			ReligionID: lookupReligion(religions, row.Get("agama")),
			Password:   row.Get("password"),
			IsActive:   true,
			SessionID:  lookupCode(sessions, row.Get("sesi")),
		}
		var fail *Issue
		if _, plain, err := s.students.Create(ctx, in); err != nil {
			fail = &Issue{Row: row.Number, Kind: "gagal", ExamNo: in.ExamNo, Message: err.Error()}
		} else {
			created++
			if strings.TrimSpace(in.Password) == "" {
				creds = append(creds, service.StudentCredential{ExamNo: strings.TrimSpace(in.ExamNo), Name: strings.TrimSpace(in.Name), Password: plain})
			}
		}
		if fn != nil {
			fn(i+1, created, fail)
		}
	}
	return created, creds, nil
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ", ")
}
