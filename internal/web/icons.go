package web

import "strings"

// iconPaths berisi isi SVG (viewBox 0 0 24 24, gaya stroke) per nama ikon.
// Ikon digambar sendiri; tidak diambil dari aset aplikasi referensi.
var iconPaths = map[string]string{
	"home":      `<path d="M3 11.5 12 4l9 7.5"/><path d="M5 10v10h5v-6h4v6h5V10"/>`,
	"logout":    `<path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 16l-4-4 4-4"/><path d="M6 12h10"/>`,
	"user":      `<circle cx="12" cy="8" r="4"/><path d="M4 20c1.5-4 4.5-6 8-6s6.5 2 8 6"/>`,
	"users":     `<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c1-3.5 3.5-5.5 6.5-5.5s5.5 2 6.5 5.5"/><path d="M16 4.5a3.5 3.5 0 0 1 0 7"/><path d="M18 14.5c1.8.7 3 2.6 3.5 5.5"/>`,
	"logo":      `<path d="M12 3 2 8l10 5 10-5-10-5z"/><path d="M6 10.5V16c0 1.5 2.7 3 6 3s6-1.5 6-3v-5.5"/><path d="M22 8v6"/>`,
	"database":  `<ellipse cx="12" cy="5.5" rx="8" ry="2.5"/><path d="M4 5.5v13c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5v-13"/><path d="M4 12c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5"/>`,
	"idcard":    `<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="11" r="2"/><path d="M5.5 16c.7-1.3 1.9-2 3.5-2s2.8.7 3.5 2M14.5 10h4M14.5 13.5h3"/>`,
	"clipboard": `<rect x="5" y="4" width="14" height="17" rx="2"/><path d="M9 4V3h6v1"/><path d="M8.5 11h7M8.5 15h5"/>`,
	"play":      `<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7l5.5-3.5z"/>`,
	"chart":     `<path d="M4 20V4"/><path d="M4 20h16"/><path d="M8 16v-4M12 16V8M16 16v-6"/>`,
	"cog":       `<circle cx="12" cy="12" r="3"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1"/>`,
	"layers":    `<path d="M12 3 3 8l9 5 9-5-9-5z"/><path d="M3 13l9 5 9-5"/>`,
	"branch":    `<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="8" r="2"/><path d="M6 7v10"/><path d="M18 10c0 4-6 3-12 7"/>`,
	"book":      `<path d="M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2V5z"/><path d="M4 19a2 2 0 0 1 2-2h13"/>`,
	"usercog":   `<circle cx="10" cy="8" r="3.5"/><path d="M3 20c1-3.5 3.5-5.5 7-5.5"/><circle cx="17.5" cy="17" r="2.5"/><path d="M17.5 13v1.5M17.5 19.5V21M13.5 17H15M20 17h1.5"/>`,
	"moon":      `<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>`,
	"target":    `<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1"/>`,
	"archive":   `<rect x="3" y="4" width="18" height="4" rx="1"/><path d="M5 8v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8"/><path d="M10 12h4"/>`,
	"image":     `<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="9.5" r="1.5"/><path d="M21 16l-5-5-9 9"/>`,
	"pen":       `<path d="M4 20h4L19 9l-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>`,
	"flag":      `<path d="M5 21V4"/><path d="M5 4h11l-2 4 2 4H5"/>`,
	"calendar":  `<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>`,
	"lock":      `<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5"/>`,
	"key":       `<circle cx="8" cy="14" r="4"/><path d="M11 11l9-9M17 5l2 2M15 7l2 2"/>`,
	"monitor":   `<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>`,
	"filecheck": `<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5z"/><path d="M14 3v5h5"/><path d="M9 14l2 2 4-4"/>`,
	"login":     `<path d="M9 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h3"/><path d="M14 16l4-4-4-4"/><path d="M18 12H8"/>`,
	"check":     `<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 12l3 3 5-6"/>`,
	"award":     `<circle cx="12" cy="9" r="6"/><path d="M8.5 14 7 22l5-3 5 3-1.5-8"/>`,
	"barchart":  `<rect x="4" y="12" width="4" height="8" rx="1"/><rect x="10" y="6" width="4" height="14" rx="1"/><rect x="16" y="9" width="4" height="11" rx="1"/>`,
	"table":     `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M3 15h18M9 10v10"/>`,
	"building":  `<path d="M4 21V5a1 1 0 0 1 1-1h9a1 1 0 0 1 1 1v16"/><path d="M15 9h4a1 1 0 0 1 1 1v11"/><path d="M3 21h18"/><path d="M8 8h3M8 12h3M8 16h3"/>`,
	"shield":    `<path d="M12 3l8 3v6c0 4.5-3.4 8-8 9-4.6-1-8-4.5-8-9V6l8-3z"/><path d="M9 12l2 2 4-4"/>`,
	"list":      `<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="5" cy="6" r="1"/><circle cx="5" cy="12" r="1"/><circle cx="5" cy="18" r="1"/>`,
	"clock":     `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`,
	"info":      `<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.5"/>`,
	"heart":     `<path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"/>`,
	"bolt":      `<path d="M13 3 5 13h6l-1 8 8-10h-6l1-8z"/>`,
	"quote":     `<path d="M9 7H6a2 2 0 0 0-2 2v3h5v5H4"/><path d="M20 7h-3a2 2 0 0 0-2 2v3h5v5h-5"/>`,
	"search":    `<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`,
	"plus":      `<path d="M12 5v14M5 12h14"/>`,
	"chevron":   `<path d="M9 6l6 6-6 6"/>`,
	"printer":   `<path d="M7 9V3h10v6"/><rect x="3" y="9" width="18" height="8" rx="2"/><path d="M7 14h10v7H7z"/>`,
	"upload":    `<path d="M12 16V4M7 9l5-5 5 5"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>`,
	"eye":       `<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>`,
	"x":         `<path d="M6 6l12 12M18 6 6 18"/>`,
	"download":  `<path d="M12 4v12M7 11l5 5 5-5"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>`,
	"palette":   `<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.5-.8 1.5-1.5 0-.9-.7-1.3-.7-2.2 0-.9.7-1.6 1.6-1.6H16a5 5 0 0 0 5-5c0-4.2-4-7.7-9-7.7z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>`,
	"trash":     `<path d="M4 7h16"/><path d="M10 11v6M14 11v6"/><path d="M6 7l1 13h10l1-13"/><path d="M9 7V4h6v3"/>`,
	"more":      `<circle cx="5.5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="18.5" cy="12" r="1.2"/>`,
	"send":      `<path d="M21 3 10 14"/><path d="M21 3l-7 18-4-7-7-4z"/>`,
	"pause":     `<circle cx="12" cy="12" r="9"/><path d="M10 9v6M14 9v6"/>`,
	"filter":    `<path d="M4 5h16l-6 7.5V19l-4-2v-4.5z"/>`,
	"tick":      `<path d="M5 12.5l4.5 4.5L19 7.5"/>`,
	"bullets":   `<path d="M9 6h11M9 12h11M9 18h11"/><path d="M4.5 6h.01M4.5 12h.01M4.5 18h.01"/>`,
	"numbers":   `<path d="M10 6h10M10 12h10M10 18h10"/><path d="M4 5l1.5-1v5M4 13.5h2.5L4 17h2.5"/>`,
	"alignl":    `<path d="M4 6h16M4 12h10M4 18h13"/>`,
	"alignc":    `<path d="M4 6h16M7 12h10M5.5 18h13"/>`,
	"alignr":    `<path d="M4 6h16M10 12h10M7 18h13"/>`,
	"sigma":     `<path d="M17 6V5H6l6 7-6 7h11v-1"/>`,
	"audio":     `<path d="M4 9.5v5h3.5l4.5 4v-13l-4.5 4z"/><path d="M15.5 9.5a4 4 0 0 1 0 5M18 7a7.5 7.5 0 0 1 0 10"/>`,
	"spark":     `<path d="M12 3v5M12 16v5M3 12h5M16 12h5M6 6l3 3M15 15l3 3M18 6l-3 3M9 15l-3 3"/>`,
	"copy":      `<path d="M9 9h11v11H9z"/><path d="M5 15H4V4h11v1"/>`,
	"message":   `<path d="M4 4.5h16v12h-9l-4 4v-4H4z"/>`,
	"warn":      `<path d="M12 4 2.8 20h18.4z"/><path d="M12 10v4.5M12 17.2v.1"/>`,
	"unlock":    `<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 7.6-1.7"/>`,
	"menu":      `<path d="M4 6h16M4 12h16M4 18h16"/>`,
	"expand":    `<path d="M14 4h6v6M20 4l-7 7"/><path d="M10 20H4v-6M4 20l7-7"/>`,
	"rotate":    `<path d="M4 12a8 8 0 1 0 2.4-5.7"/><path d="M4 4v4h4"/>`,
}

// iconSVG merender ikon sebagai SVG inline. Nama tidak dikenal menghasilkan lingkaran.
func iconSVG(name, class string) string {
	p, ok := iconPaths[name]
	if !ok {
		p = `<circle cx="12" cy="12" r="8"/>`
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square" stroke-linejoin="miter" aria-hidden="true" class="`)
	b.WriteString(class)
	b.WriteString(`">`)
	b.WriteString(p)
	b.WriteString(`</svg>`)
	return b.String()
}
