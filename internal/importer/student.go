package importer

import (
	"context"
	"fmt"
	"strings"

	"nalar/internal/excel"
	"nalar/internal/service"
)

// StudentResult merangkum hasil import peserta.
type StudentResult struct {
	Created int
	Errors  []excel.RowError
	// Credentials berisi password yang dibuat sistem untuk baris tanpa
	// password, supaya bisa dibagikan ke peserta.
	Credentials []service.StudentCredential
}

// StudentImporter mengimpor peserta dari berkas Excel.
type StudentImporter struct {
	students *service.StudentService
}

// NewStudentImporter membuat StudentImporter.
func NewStudentImporter(students *service.StudentService) *StudentImporter {
	return &StudentImporter{students: students}
}

// Import membaca berkas Excel dan membuat peserta baru.
// cols adalah definisi kolom yang sama dengan template yang diunduh pengguna.
func (s *StudentImporter) Import(ctx context.Context, data []byte, cols []excel.Column) (StudentResult, error) {
	var res StudentResult
	rep, err := excel.ParseBytes(data, cols)
	if err != nil {
		return res, err
	}
	res.Errors = append(res.Errors, rep.Errors...)

	majors, err := s.students.MajorLookup(ctx)
	if err != nil {
		return res, err
	}
	religions, err := s.students.ReligionLookup(ctx)
	if err != nil {
		return res, err
	}
	sessions, err := s.students.SessionLookup(ctx)
	if err != nil {
		return res, err
	}

	for _, row := range rep.Rows {
		examNo := strings.TrimSpace(row.Get("exam_no"))
		name := strings.TrimSpace(row.Get("nama"))
		if examNo == "" || name == "" {
			res.Errors = append(res.Errors, excel.RowError{Row: row.Number, Message: "no ujian dan nama wajib diisi"})
			continue
		}
		sid := lookupCode(sessions, row.Get("sesi"))
		if sid == "" {
			res.Errors = append(res.Errors, excel.RowError{Row: row.Number, Message: sessionCodeMsg(row.Get("sesi"))})
			continue
		}
		in := service.StudentInput{
			ExamNo:     examNo,
			Name:       name,
			MajorID:    lookupCode(majors, row.Get("major")),
			ReligionID: lookupReligion(religions, row.Get("agama")),
			Password:   strings.TrimSpace(row.Get("password")),
			IsActive:   true,
			SessionID:  sid,
		}
		_, plain, err := s.students.Create(ctx, in)
		if err != nil {
			res.Errors = append(res.Errors, excel.RowError{Row: row.Number, Message: err.Error()})
			continue
		}
		res.Created++
		if in.Password == "" {
			res.Credentials = append(res.Credentials, service.StudentCredential{ExamNo: examNo, Name: name, Password: plain})
		}
	}
	return res, nil
}

// lookupCode mencari ID jurusan berdasarkan kode atau nama.
func lookupCode(m map[string]string, v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	return m[strings.ToUpper(v)]
}

// sessionCodeMsg menjelaskan kolom Kode Sesi yang kosong atau tidak dikenal.
func sessionCodeMsg(v string) string {
	if strings.TrimSpace(v) == "" {
		return "Kode Sesi wajib diisi"
	}
	return fmt.Sprintf("Kode sesi %q tidak dikenal. Lihat kode di Master > Sesi", strings.TrimSpace(v))
}

// lookupReligion mencari ID agama berdasarkan nama atau kode.
func lookupReligion(m map[string]int16, v string) int16 {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	return m[strings.ToUpper(v)]
}

// Summary mengembalikan ringkasan hasil import dalam satu baris.
func (r StudentResult) Summary() string {
	return fmt.Sprintf("%d peserta dibuat, %d baris gagal", r.Created, len(r.Errors))
}
