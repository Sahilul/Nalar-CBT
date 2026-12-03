package richtext

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"&lt;p&gt;Tentukan benar atau salah&lt;/p&gt;", "<p>Tentukan benar atau salah</p>"},
		{"&amp;lt;p&amp;gt;Ganda&amp;lt;/p&amp;gt;", "<p>Ganda</p>"},
		{"<p>Biasa</p>", "<p>Biasa</p>"},
		{"Apa fungsi tag &lt;p&gt;?", "Apa fungsi tag &lt;p&gt;?"},
		{"<p>Tag &lt;b&gt; tebal</p>", "<p>Tag &lt;b&gt; tebal</p>"},
		{`<p style="text-align: center;">Tengah</p>`, `<p style="text-align: center">Tengah</p>`},
		{`<img src="/dapur/media/x/file" alt="a">`, `<img src="/dapur/media/x/file" alt="a">`},
		{`<img src="/dapur/media/x/file" alt="" data-media-id="9850ed36-7414-4895-bb06-e4ada6c29c3e">`, `<img src="/dapur/media/x/file" alt="" data-media-id="9850ed36-7414-4895-bb06-e4ada6c29c3e">`},
		{"  ", ""},
	}
	for _, c := range cases {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, mau %q", c.in, got, c.want)
		}
	}
}

func TestSanitizeXSS(t *testing.T) {
	bad := []string{
		`<img src=x onerror=alert(1)>`,
		`<script>alert(1)</script>`,
		`<a href="javascript:alert(1)">x</a>`,
		`&lt;img src=x onerror=alert(1)&gt;`,
		`<p style="background:url(javascript:alert(1))">x</p>`,
	}
	for _, b := range bad {
		got := Normalize(b)
		low := strings.ToLower(got)
		if strings.Contains(low, "<script") || strings.Contains(low, "onerror") || strings.Contains(low, "javascript:") {
			t.Errorf("Normalize(%q) masih berbahaya: %q", b, got)
		}
	}
}

func TestField(t *testing.T) {
	keep := []string{
		"Tom's & Jerry",
		"a < b",
		"&lt;img src=x onerror=alert(1)&gt;",
		"<p>Jakarta</p>",
		`<img src="/dapur/media/9850ed36-7414-4895-bb06-e4ada6c29c3e/file" alt="">`,
		"<p>Tom's</p>",
	}
	for _, s := range keep {
		if got := Field(s); got != s {
			t.Errorf("Field(%q) = %q, mau tetap", s, got)
		}
	}
	bad := []string{
		`<img src=x onerror=alert(1)>`,
		`<p>x</p><script>alert(1)</script>`,
		`<a href="javascript:alert(1)">x</a>`,
		`<svg onload=alert(1)>`,
	}
	for _, s := range bad {
		got := Field(s)
		low := strings.ToLower(got)
		if strings.Contains(low, "<script") || strings.Contains(low, "onerror") || strings.Contains(low, "onload") || strings.Contains(low, "javascript:") {
			t.Errorf("Field(%q) masih berbahaya: %q", s, got)
		}
		if Field(got) != got {
			t.Errorf("Field tidak idempoten untuk %q: %q lalu %q", s, got, Field(got))
		}
	}
}
