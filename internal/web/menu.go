package web

import "nalar/internal/paths"

// MenuGroups mengembalikan struktur menu admin sesuai FEATURES §6B.
// Setiap item punya izin; menu difilter oleh can().
// Warna grup: blue, green, indigo, amber (dipakai navbar & quick access).
// Grup Persiapan dihapus 2026-12-03; Banksoal dan Event masuk Pelaksanaan.
func MenuGroups(active string) []NavGroup {
	groups := []NavGroup{
		{Label: "Master", Icon: "database", Color: "blue", Items: []NavItem{
			{Label: "Peserta", Href: paths.Admin + "/peserta", Perm: "peserta.view", Icon: "users", Active: active == "peserta"},
			{Label: "Group", Href: paths.Admin + "/group", Perm: "group.view", Icon: "layers", Active: active == "group"},
			{Label: "Sesi", Href: paths.Admin + "/sesi", Perm: "sesi.view", Icon: "clock", Active: active == "sesi"},
			{Label: "Jurusan", Href: paths.Admin + "/jurusan", Perm: "jurusan.view", Icon: "branch", Active: active == "jurusan"},
			{Label: "Agama", Href: paths.Admin + "/agama", Perm: "agama.view", Icon: "moon", Active: active == "agama"},
			{Label: "Matpel", Href: paths.Admin + "/matpel", Perm: "matpel.view", Icon: "book", Active: active == "matpel"},
			{Label: "Pengguna", Href: paths.Admin + "/pengguna", Perm: "user.view", Icon: "usercog", Active: active == "pengguna"},
		}},
		{Label: "Pelaksanaan", Icon: "play", Color: "green", Items: []NavItem{
			{Label: "Banksoal", Href: paths.Admin + "/banksoal", Perm: "bank.view", Icon: "archive", Active: active == "banksoal"},
			{Label: "Event", Href: paths.Admin + "/event", Perm: "event.view", Icon: "flag", Active: active == "event"},
			{Label: "Jadwal", Href: paths.Admin + "/jadwal", Perm: "jadwal.view", Icon: "calendar", Active: active == "jadwal"},
			{Label: "Token", Href: paths.Admin + "/token", Perm: "token.view", Icon: "key", Active: active == "token"},
			{Label: "Monitor peserta", Href: paths.Admin + "/monitor", Perm: "monitor.view", Icon: "monitor", Active: active == "monitor"},
			{Label: "Kartu ujian", Href: paths.Admin + "/kartu", Perm: "kartu.view", Icon: "idcard", Active: active == "kartu"},
			{Label: "Administrasi", Href: paths.Admin + "/administrasi", Perm: "administrasi.view", Icon: "clipboard", Active: active == "administrasi"},
		}},
		{Label: "Evaluasi", Icon: "chart", Color: "indigo", Items: []NavItem{
			{Label: "Koreksi", Href: paths.Admin + "/koreksi", Perm: "koreksi.view", Icon: "check", Active: active == "koreksi"},
			{Label: "Hasil ujian", Href: paths.Admin + "/hasil", Perm: "hasil.view", Icon: "award", Active: active == "hasil"},
			{Label: "Analisis soal", Href: paths.Admin + "/summary", Perm: "summary.view", Icon: "barchart", Active: active == "summary"},
			{Label: "Ledger nilai", Href: paths.Admin + "/ledger", Perm: "ledger.view", Icon: "table", Active: active == "ledger"},
		}},
		{Label: "Setting", Icon: "cog", Color: "amber", Items: []NavItem{
			{Label: "Instansi", Href: paths.Admin + "/setting", Perm: "setting.view", Icon: "building", Active: active == "setting"},
			{Label: "Hak akses", Href: paths.Admin + "/hak-akses", Perm: "setting.menu", Icon: "shield", Active: active == "hak-akses"},
			{Label: "Audit log", Href: paths.Admin + "/audit", Perm: "audit.view", Icon: "list", Active: active == "audit"},
			{Label: "Acuan UI", Href: paths.Admin + "/acuan-ui", Perm: "setting.menu", Icon: "palette", Active: active == "acuan-ui"},
		}},
	}
	for i := range groups {
		for _, it := range groups[i].Items {
			if it.Active {
				groups[i].Active = true
			}
		}
	}
	return groups
}
