package web

// MenuGroups mengembalikan struktur menu admin sesuai FEATURES §6B.
// Setiap item punya izin; menu difilter oleh can().
// Warna grup: blue, red, green, indigo, amber (dipakai navbar & quick access).
func MenuGroups(active string) []NavGroup {
	groups := []NavGroup{
		{Label: "Master", Icon: "database", Color: "blue", Items: []NavItem{
			{Label: "Peserta", Href: "/adm/peserta", Perm: "peserta.view", Icon: "users", Active: active == "peserta"},
			{Label: "Group", Href: "/adm/group", Perm: "group.view", Icon: "layers", Active: active == "group"},
			{Label: "Jurusan", Href: "/adm/jurusan", Perm: "jurusan.view", Icon: "branch", Active: active == "jurusan"},
			{Label: "Agama", Href: "/adm/agama", Perm: "agama.view", Icon: "moon", Active: active == "agama"},
			{Label: "Matpel", Href: "/adm/matpel", Perm: "matpel.view", Icon: "book", Active: active == "matpel"},
			{Label: "Pengguna", Href: "/adm/pengguna", Perm: "user.view", Icon: "usercog", Active: active == "pengguna"},
		}},
		{Label: "Persiapan", Icon: "clipboard", Color: "red", Items: []NavItem{
			{Label: "Banksoal", Href: "/adm/banksoal", Perm: "bank.view", Icon: "archive", Active: active == "banksoal"},
			{Label: "Mode Fokus", Href: "/adm/fokus", Perm: "bank.view", Icon: "target", Active: active == "fokus"},
			{Label: "Media", Href: "/adm/media", Perm: "media.view", Icon: "image", Active: active == "media"},
			{Label: "Editor", Href: "/adm/editor", Perm: "bank.view", Icon: "pen", Active: active == "editor"},
			{Label: "Event", Href: "/adm/event", Perm: "event.view", Icon: "flag", Active: active == "event"},
		}},
		{Label: "Pelaksanaan", Icon: "play", Color: "green", Items: []NavItem{
			{Label: "Jadwal", Href: "/adm/jadwal", Perm: "jadwal.view", Icon: "calendar", Active: active == "jadwal"},
			{Label: "Token", Href: "/adm/token", Perm: "token.view", Icon: "key", Active: active == "token"},
			{Label: "Monitor peserta", Href: "/adm/monitor", Perm: "monitor.view", Icon: "monitor", Active: active == "monitor"},
			{Label: "Ujian peserta", Href: "/adm/ujian-peserta", Perm: "monitor.view", Icon: "filecheck", Active: active == "ujian-peserta"},
			{Label: "Login peserta", Href: "/adm/login-peserta", Perm: "monitor.reset", Icon: "login", Active: active == "login-peserta"},
		}},
		{Label: "Evaluasi", Icon: "chart", Color: "indigo", Items: []NavItem{
			{Label: "Koreksi", Href: "/adm/koreksi", Perm: "koreksi.view", Icon: "check", Active: active == "koreksi"},
			{Label: "Hasil ujian", Href: "/adm/hasil", Perm: "hasil.view", Icon: "award", Active: active == "hasil"},
			{Label: "Summary banksoal", Href: "/adm/summary", Perm: "summary.view", Icon: "barchart", Active: active == "summary"},
			{Label: "Ledger peserta", Href: "/adm/ledger", Perm: "ledger.view", Icon: "table", Active: active == "ledger"},
		}},
		{Label: "Setting", Icon: "cog", Color: "amber", Items: []NavItem{
			{Label: "Instansi", Href: "/adm/setting", Perm: "setting.view", Icon: "building", Active: active == "setting"},
			{Label: "Hak akses", Href: "/adm/hak-akses", Perm: "setting.menu", Icon: "shield", Active: active == "hak-akses"},
			{Label: "Audit log", Href: "/adm/audit", Perm: "audit.view", Icon: "list", Active: active == "audit"},
			{Label: "Acuan UI", Href: "/adm/acuan-ui", Perm: "setting.menu", Icon: "palette", Active: active == "acuan-ui"},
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
