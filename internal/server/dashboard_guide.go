package server

import (
	"context"
	"nalar/internal/paths"

	"nalar/internal/web"
)

// dashboardGuide menyusun langkah panduan "mulai dari nol" beserta status
// penyelesaiannya berdasarkan data yang sudah ada.
func (a *App) dashboardGuide(ctx context.Context, can web.CanFunc) []web.DashGuideStep {
	var (
		students, banks, questions, events, schedules int64
	)
	if a.pool != nil {
		_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM students").Scan(&students)
		_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM question_banks").Scan(&banks)
		_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM questions").Scan(&questions)
		_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM events").Scan(&events)
		_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM exam_schedules").Scan(&schedules)
	}

	steps := []web.DashGuideStep{
		{
			Title: "Atur identitas sekolah",
			Desc:  "Nama, kota, alamat, dan logo dipakai pada kop naskah cetak.",
			Href:  paths.Admin + "/setting",
			Done:  a.settingFilled(ctx, "school.name"),
		},
		{
			Title: "Tambah data master",
			Desc:  "Agama, jurusan, dan mata pelajaran sebagai dasar bank soal.",
			Href:  paths.Admin + "/matpel",
			Done:  a.masterFilled(ctx),
		},
		{
			Title: "Impor peserta",
			Desc:  "Masukkan data peserta beserta nomor ujian dan foto.",
			Href:  paths.Admin + "/peserta",
			Done:  students > 0,
		},
		{
			Title: "Buat bank soal",
			Desc:  "Kumpulkan soal per mata pelajaran beserta kunci jawabannya.",
			Href:  paths.Admin + "/banksoal",
			Done:  banks > 0 && questions > 0,
		},
		{
			Title: "Susun event dan jadwal",
			Desc:  "Tentukan ruang, sesi, dan jadwal. Token ujian dibuat sekali di halaman Token untuk semua jadwal.",
			Href:  paths.Admin + "/jadwal",
			Done:  events > 0 && schedules > 0,
		}, {
			Title: "Pantau dan koreksi",
			Desc:  "Ikuti progres peserta, koreksi esai, lalu terbitkan hasil.",
			Href:  paths.Admin + "/monitor",
			Done:  false,
		},
	}

	out := make([]web.DashGuideStep, 0, len(steps))
	for _, s := range steps {
		if s.Href != "" && !can(permForHref(s.Href)) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// permForHref memetakan href panduan ke izin yang dibutuhkan.
func permForHref(href string) string {
	switch href {
	case paths.Admin + "/setting":
		return "setting.view"
	case paths.Admin + "/matpel":
		return "matpel.view"
	case paths.Admin + "/peserta":
		return "peserta.view"
	case paths.Admin + "/banksoal":
		return "bank.view"
	case paths.Admin + "/jadwal":
		return "jadwal.view"
	case paths.Admin + "/monitor":
		return "monitor.view"
	}
	return ""
}

// settingFilled melaporkan apakah sebuah setting sudah diisi.
func (a *App) settingFilled(ctx context.Context, key string) bool {
	if a.settings == nil {
		return false
	}
	v, err := a.settings.Get(ctx, key)
	return err == nil && v != ""
}

// masterFilled melaporkan apakah data master dasar sudah ada.
func (a *App) masterFilled(ctx context.Context) bool {
	if a.pool == nil {
		return false
	}
	var n int64
	_ = a.pool.QueryRow(ctx, "SELECT count(*) FROM subjects").Scan(&n)
	return n > 0
}
