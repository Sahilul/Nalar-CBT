package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// Setting yang dianggap punya tempat sendiri tetapi tidak dirender akan hilang
// dari layar tanpa galat. Tiap setting hanya boleh ada di satu halaman.
func TestSettingFormLengkap(t *testing.T) {
	p := OpsPage{Kind: "setting", Perms: map[string]bool{"setting.update": true}, Settings: map[string]string{}}
	pages := make([]string, 0, 3)
	for _, c := range []templ.Component{settingSchool(p), settingLook(p), settingRules(p)} {
		var b strings.Builder
		if err := c.Render(t.Context(), &b); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, b.String())
	}
	for _, key := range settingKeys {
		n := 0
		for _, html := range pages {
			if strings.Contains(html, `="`+key+`"`) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s ada di %d halaman, seharusnya 1", key, n)
		}
	}
}

func TestPermSectionsLengkap(t *testing.T) {
	rows := []PermRowView{
		{Code: "peserta.view", Module: "peserta", Action: "view"},
		{Code: "peserta.toggle", Module: "peserta", Action: "toggle"},
		{Code: "monitor.reset", Module: "monitor", Action: "reset"},
		{Code: "baru.view", Module: "baru", Action: "view"},
	}
	got := map[string]bool{}
	for _, sec := range permSections(rows) {
		for _, m := range sec.Modules {
			for _, r := range m.Main {
				if r != nil {
					got[r.Code] = true
				}
			}
			for _, r := range m.Extra {
				got[r.Code] = true
			}
		}
	}
	for _, r := range rows {
		if !got[r.Code] {
			t.Errorf("%s hilang dari layar", r.Code)
		}
	}
}

// Setiap kode yang dicatat handler harus punya kalimatnya sendiri.
func TestAuditLabelLengkap(t *testing.T) {
	files, err := filepath.Glob("../server/*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("berkas handler tidak ditemukan", err)
	}
	re := regexp.MustCompile(`a\.audit\w*\(c, "([a-z_.]+)"[,)]`)
	n := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			n++
			if auditLabel(m[1]) == m[1] {
				t.Errorf("%s belum punya kalimat", m[1])
			}
		}
	}
	if n < 40 {
		t.Fatalf("hanya %d kode terbaca, pola pencarian perlu diperbarui", n)
	}
	for _, op := range []string{"bulk_extend", "bulk_reset_login", "bulk_reset", "bulk_finish", "pause", "resume"} {
		if code := "monitor." + op; auditLabel(code) == code {
			t.Errorf("%s belum punya kalimat", code)
		}
	}
}
