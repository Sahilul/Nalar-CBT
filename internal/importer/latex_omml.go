package importer

import (
	"errors"
	"html"
	"strings"
	"unicode"
)

// latexToOMML mengubah LaTeX (subset yang dipakai editor dan ommlToLatex)
// menjadi isi <m:oMath>. ok=false bila ada bentuk yang belum didukung;
// pemanggil lalu menulis LaTeX apa adanya sebagai teks supaya unggah ulang
// tetap menghasilkan rumus yang sama.
func latexToOMML(src string) (string, bool) {
	p := &latexParser{toks: tokenizeLatex(src)}
	out, err := p.seq("")
	if err != nil || p.pos < len(p.toks) {
		return "", false
	}
	return out, true
}

type latexTok struct {
	kind byte // 'c' perintah, 'g' {, 'G' }, '^', '_', '&', 'n' baris baru (\\), 't' karakter
	val  string
}

func tokenizeLatex(s string) []latexTok {
	var out []latexTok
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\\':
			if i+1 >= len(rs) {
				out = append(out, latexTok{'t', `\`})
				continue
			}
			n := rs[i+1]
			if n == '\\' {
				out = append(out, latexTok{'n', ""})
				i++
				continue
			}
			if !unicode.IsLetter(n) {
				out = append(out, latexTok{'c', string(n)})
				i++
				continue
			}
			j := i + 1
			for j < len(rs) && unicode.IsLetter(rs[j]) && rs[j] < 128 {
				j++
			}
			out = append(out, latexTok{'c', string(rs[i+1 : j])})
			i = j - 1
			for i+1 < len(rs) && rs[i+1] == ' ' {
				i++
			}
		case r == '{':
			out = append(out, latexTok{'g', "{"})
		case r == '}':
			out = append(out, latexTok{'G', "}"})
		case r == '^' || r == '_' || r == '&':
			out = append(out, latexTok{byte(r), string(r)})
		case unicode.IsSpace(r):
			// Spasi di mode matematika tidak bermakna.
		default:
			out = append(out, latexTok{'t', string(r)})
		}
	}
	return out
}

type latexParser struct {
	toks []latexTok
	pos  int
}

var errLatex = errors.New("latex tidak didukung")

func (p *latexParser) peek() *latexTok {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

// seq membaca rangkaian atom sampai } / \right / \end / & / \\ (sesuai stop).
func (p *latexParser) seq(stop string) (string, error) {
	var sb strings.Builder
	for {
		t := p.peek()
		if t == nil {
			if stop == "}" {
				return "", errLatex
			}
			return sb.String(), nil
		}
		if t.kind == 'G' {
			if stop == "}" {
				return sb.String(), nil
			}
			return "", errLatex
		}
		if t.kind == 'c' && (t.val == "right" || t.val == "end") {
			if stop == "right" || stop == "env" {
				return sb.String(), nil
			}
			return "", errLatex
		}
		if t.kind == '&' || t.kind == 'n' {
			if stop == "env" {
				return sb.String(), nil
			}
			return "", errLatex
		}
		atom, err := p.scripted()
		if err != nil {
			return "", err
		}
		sb.WriteString(atom)
	}
}

// scripted membaca satu atom beserta pangkat/indeks yang mengikutinya.
func (p *latexParser) scripted() (string, error) {
	t := p.peek()
	// Operator n-ary dan limit memakai _/^ sebagai batas, bukan indeks.
	if t.kind == 'c' {
		if chr, ok := latexNary[t.val]; ok {
			p.pos++
			return p.nary(chr)
		}
		if _, ok := knownFunctions[t.val]; ok {
			p.pos++
			return p.function(t.val)
		}
	}
	base, err := p.atom()
	if err != nil {
		return "", err
	}
	var sub, sup string
	hasSub, hasSup := false, false
	for {
		n := p.peek()
		if n == nil || (n.kind != '^' && n.kind != '_') {
			break
		}
		p.pos++
		arg, err := p.atom()
		if err != nil {
			return "", err
		}
		if n.kind == '^' {
			sup, hasSup = arg, true
		} else {
			sub, hasSub = arg, true
		}
	}
	switch {
	case hasSub && hasSup:
		return "<m:sSubSup><m:e>" + base + "</m:e><m:sub>" + sub + "</m:sub><m:sup>" + sup + "</m:sup></m:sSubSup>", nil
	case hasSup:
		return "<m:sSup><m:e>" + base + "</m:e><m:sup>" + sup + "</m:sup></m:sSup>", nil
	case hasSub:
		return "<m:sSub><m:e>" + base + "</m:e><m:sub>" + sub + "</m:sub></m:sSub>", nil
	}
	return base, nil
}

func (p *latexParser) group() (string, error) {
	t := p.peek()
	if t == nil || t.kind != 'g' {
		return p.atom()
	}
	p.pos++
	s, err := p.seq("}")
	if err != nil {
		return "", err
	}
	p.pos++ // }
	return s, nil
}

// rawGroup membaca isi {...} sebagai teks mentah (untuk \text, \mathbb).
func (p *latexParser) rawGroup() (string, error) {
	t := p.peek()
	if t == nil || t.kind != 'g' {
		return "", errLatex
	}
	p.pos++
	var sb strings.Builder
	depth := 0
	for {
		t := p.peek()
		if t == nil {
			return "", errLatex
		}
		p.pos++
		switch t.kind {
		case 'g':
			depth++
			sb.WriteString("{")
		case 'G':
			if depth == 0 {
				return sb.String(), nil
			}
			depth--
			sb.WriteString("}")
		case 'c':
			if len(t.val) == 1 && !unicode.IsLetter(rune(t.val[0])) {
				sb.WriteString(t.val)
			} else {
				sb.WriteString(`\` + t.val)
			}
		default:
			sb.WriteString(t.val)
		}
	}
}

func mrun(text string) string {
	return `<m:r><m:t xml:space="preserve">` + html.EscapeString(text) + `</m:t></m:r>`
}

func mrunPlain(text string) string {
	return `<m:r><m:rPr><m:sty m:val="p"/></m:rPr><m:t xml:space="preserve">` + html.EscapeString(text) + `</m:t></m:r>`
}

func (p *latexParser) atom() (string, error) {
	t := p.peek()
	if t == nil {
		return "", errLatex
	}
	switch t.kind {
	case 'g':
		return p.group()
	case 't':
		p.pos++
		return mrun(t.val), nil
	case 'c':
		p.pos++
		return p.command(t.val)
	}
	return "", errLatex
}

func (p *latexParser) command(name string) (string, error) {
	if s, ok := latexSymbols[name]; ok {
		return mrun(s), nil
	}
	switch name {
	case "{", "}", "%", "#", "$", "_", "|":
		return mrun(name), nil
	case ",", ";", ":", "!", " ", "quad", "qquad":
		return mrun(" "), nil
	case "limits", "nolimits", "displaystyle", "textstyle":
		return "", nil
	case "frac", "dfrac", "tfrac":
		num, err := p.group()
		if err != nil {
			return "", err
		}
		den, err := p.group()
		if err != nil {
			return "", err
		}
		return "<m:f><m:num>" + num + "</m:num><m:den>" + den + "</m:den></m:f>", nil
	case "sqrt":
		deg := ""
		if t := p.peek(); t != nil && t.kind == 't' && t.val == "[" {
			p.pos++
			var sb strings.Builder
			for {
				t := p.peek()
				if t == nil {
					return "", errLatex
				}
				if t.kind == 't' && t.val == "]" {
					p.pos++
					break
				}
				a, err := p.scripted()
				if err != nil {
					return "", err
				}
				sb.WriteString(a)
			}
			deg = sb.String()
		}
		e, err := p.group()
		if err != nil {
			return "", err
		}
		if deg == "" {
			return `<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/><m:e>` + e + `</m:e></m:rad>`, nil
		}
		return "<m:rad><m:deg>" + deg + "</m:deg><m:e>" + e + "</m:e></m:rad>", nil
	case "left":
		beg := p.delimiter()
		inner, err := p.seq("right")
		if err != nil {
			return "", err
		}
		if t := p.peek(); t == nil || t.kind != 'c' || t.val != "right" {
			return "", errLatex
		}
		p.pos++
		end := p.delimiter()
		return `<m:d><m:dPr><m:begChr m:val="` + html.EscapeString(beg) + `"/><m:endChr m:val="` + html.EscapeString(end) + `"/></m:dPr><m:e>` + inner + `</m:e></m:d>`, nil
	case "begin":
		return p.environment()
	case "text", "mathrm", "textrm", "mbox":
		s, err := p.rawGroup()
		if err != nil {
			return "", err
		}
		return `<m:r><m:rPr><m:nor/></m:rPr><m:t xml:space="preserve">` + html.EscapeString(unescapeTextMode(s)) + `</m:t></m:r>`, nil
	case "operatorname":
		s, err := p.rawGroup()
		if err != nil {
			return "", err
		}
		return p.functionNamed(mrunPlain(s))
	case "mathbb":
		s, err := p.rawGroup()
		if err != nil {
			return "", err
		}
		if r, ok := latexBlackboard[s]; ok {
			return mrun(r), nil
		}
		return "", errLatex
	case "boxed":
		e, err := p.group()
		if err != nil {
			return "", err
		}
		return "<m:borderBox><m:e>" + e + "</m:e></m:borderBox>", nil
	case "overline", "underline":
		e, err := p.group()
		if err != nil {
			return "", err
		}
		pos := "top"
		if name == "underline" {
			pos = "bot"
		}
		return `<m:bar><m:barPr><m:pos m:val="` + pos + `"/></m:barPr><m:e>` + e + `</m:e></m:bar>`, nil
	case "overbrace", "underbrace":
		e, err := p.group()
		if err != nil {
			return "", err
		}
		chr, pos := "⏞", "top"
		if name == "underbrace" {
			chr, pos = "⏟", "bot"
		}
		return `<m:groupChr><m:groupChrPr><m:chr m:val="` + chr + `"/><m:pos m:val="` + pos + `"/></m:groupChrPr><m:e>` + e + `</m:e></m:groupChr>`, nil
	case "overset", "underset":
		top, err := p.group()
		if err != nil {
			return "", err
		}
		e, err := p.group()
		if err != nil {
			return "", err
		}
		if name == "overset" {
			return "<m:limUpp><m:e>" + e + "</m:e><m:lim>" + top + "</m:lim></m:limUpp>", nil
		}
		return "<m:limLow><m:e>" + e + "</m:e><m:lim>" + top + "</m:lim></m:limLow>", nil
	case "genfrac":
		// \genfrac{}{}{0pt}{}{a}{b} dari pecahan tanpa garis.
		for i := 0; i < 4; i++ {
			if _, err := p.rawGroup(); err != nil {
				return "", err
			}
		}
		num, err := p.group()
		if err != nil {
			return "", err
		}
		den, err := p.group()
		if err != nil {
			return "", err
		}
		return `<m:f><m:fPr><m:type m:val="noBar"/></m:fPr><m:num>` + num + "</m:num><m:den>" + den + "</m:den></m:f>", nil
	}
	if chr, ok := latexAccents[name]; ok {
		e, err := p.group()
		if err != nil {
			return "", err
		}
		return `<m:acc><m:accPr><m:chr m:val="` + chr + `"/></m:accPr><m:e>` + e + `</m:e></m:acc>`, nil
	}
	return "", errLatex
}

// delimiter membaca karakter kurung setelah \left / \right.
func (p *latexParser) delimiter() string {
	t := p.peek()
	if t == nil {
		return ""
	}
	p.pos++
	if t.kind == 't' {
		if t.val == "." {
			return ""
		}
		return t.val
	}
	if t.kind == 'c' {
		switch t.val {
		case "{", "}", "|":
			if t.val == "|" {
				return "‖"
			}
			return t.val
		case "langle":
			return "⟨"
		case "rangle":
			return "⟩"
		case "lfloor":
			return "⌊"
		case "rfloor":
			return "⌋"
		case "lceil":
			return "⌈"
		case "rceil":
			return "⌉"
		}
	}
	return ""
}

func (p *latexParser) environment() (string, error) {
	name, err := p.rawGroup()
	if err != nil {
		return "", err
	}
	var rows [][]string
	cur := []string{}
	for {
		cell, err := p.seq("env")
		if err != nil {
			return "", err
		}
		t := p.peek()
		if t == nil {
			return "", errLatex
		}
		p.pos++
		cur = append(cur, cell)
		if t.kind == '&' {
			continue
		}
		rows = append(rows, cur)
		cur = []string{}
		if t.kind == 'c' && t.val == "end" {
			if _, err := p.rawGroup(); err != nil {
				return "", err
			}
			break
		}
	}
	if name == "aligned" || name == "align" || name == "gathered" {
		var sb strings.Builder
		sb.WriteString("<m:eqArr>")
		for _, r := range rows {
			sb.WriteString("<m:e>" + strings.Join(r, mrun("&")) + "</m:e>")
		}
		sb.WriteString("</m:eqArr>")
		return sb.String(), nil
	}
	beg, end, ok := matrixDelims(name)
	if !ok {
		return "", errLatex
	}
	var sb strings.Builder
	sb.WriteString("<m:m>")
	for _, r := range rows {
		sb.WriteString("<m:mr>")
		for _, c := range r {
			sb.WriteString("<m:e>" + c + "</m:e>")
		}
		sb.WriteString("</m:mr>")
	}
	sb.WriteString("</m:m>")
	if beg == "" && end == "" {
		return sb.String(), nil
	}
	return `<m:d><m:dPr><m:begChr m:val="` + html.EscapeString(beg) + `"/><m:endChr m:val="` + html.EscapeString(end) + `"/></m:dPr><m:e>` + sb.String() + `</m:e></m:d>`, nil
}

func matrixDelims(env string) (string, string, bool) {
	switch env {
	case "matrix":
		return "", "", true
	case "pmatrix":
		return "(", ")", true
	case "bmatrix":
		return "[", "]", true
	case "vmatrix":
		return "|", "|", true
	case "Bmatrix":
		return "{", "}", true
	}
	return "", "", false
}

// nary membaca \sum_{..}^{..} isi. Isi = atom berikutnya.
func (p *latexParser) nary(chr string) (string, error) {
	var sub, sup string
	for {
		t := p.peek()
		if t != nil && t.kind == 'c' && (t.val == "limits" || t.val == "nolimits") {
			p.pos++
			continue
		}
		if t == nil || (t.kind != '^' && t.kind != '_') {
			break
		}
		p.pos++
		a, err := p.atom()
		if err != nil {
			return "", err
		}
		if t.kind == '^' {
			sup = a
		} else {
			sub = a
		}
	}
	e := ""
	if t := p.peek(); t != nil && t.kind != 'G' && !(t.kind == 'c' && (t.val == "right" || t.val == "end")) && t.kind != '&' && t.kind != 'n' {
		a, err := p.scripted()
		if err != nil {
			return "", err
		}
		e = a
	}
	pr := `<m:naryPr><m:chr m:val="` + chr + `"/>`
	if sub == "" {
		pr += `<m:subHide m:val="1"/>`
	}
	if sup == "" {
		pr += `<m:supHide m:val="1"/>`
	}
	pr += `</m:naryPr>`
	return "<m:nary>" + pr + "<m:sub>" + sub + "</m:sub><m:sup>" + sup + "</m:sup><m:e>" + e + "</m:e></m:nary>", nil
}

// function membaca \sin x, \lim_{x\to 0} f(x), \log_{2} 8.
func (p *latexParser) function(name string) (string, error) {
	fname := mrunPlain(name)
	var sub string
	hasSub := false
	for {
		t := p.peek()
		if t != nil && t.kind == 'c' && (t.val == "limits" || t.val == "nolimits") {
			p.pos++
			continue
		}
		if t == nil || t.kind != '_' {
			break
		}
		p.pos++
		a, err := p.atom()
		if err != nil {
			return "", err
		}
		sub, hasSub = a, true
	}
	if hasSub {
		if name == "lim" || name == "max" || name == "min" || name == "sup" || name == "inf" {
			fname = "<m:limLow><m:e>" + fname + "</m:e><m:lim>" + sub + "</m:lim></m:limLow>"
		} else {
			fname = "<m:sSub><m:e>" + fname + "</m:e><m:sub>" + sub + "</m:sub></m:sSub>"
		}
	}
	return p.functionNamed(fname)
}

func (p *latexParser) functionNamed(fname string) (string, error) {
	e := ""
	if t := p.peek(); t != nil && t.kind != 'G' && !(t.kind == 'c' && (t.val == "right" || t.val == "end")) && t.kind != '&' && t.kind != 'n' {
		a, err := p.scripted()
		if err != nil {
			return "", err
		}
		e = a
	}
	return "<m:func><m:fName>" + fname + "</m:fName><m:e>" + e + "</m:e></m:func>", nil
}

func unescapeTextMode(s string) string {
	r := strings.NewReplacer(`\textbackslash{}`, `\`, `\{`, "{", `\}`, "}", `\%`, "%", `\#`, "#", `\$`, "$", `\_`, "_", `\&`, "&", `\textasciitilde{}`, "~", `\textasciicircum{}`, "^")
	return r.Replace(s)
}

var latexNary = map[string]string{
	"sum": "∑", "prod": "∏", "coprod": "∐", "int": "∫", "iint": "∬",
	"iiint": "∭", "oint": "∮", "bigcup": "⋃", "bigcap": "⋂",
	"bigvee": "⋁", "bigwedge": "⋀",
}

var latexAccents = map[string]string{
	"hat": "̂", "widehat": "̂", "tilde": "̃", "widetilde": "̃", "bar": "̄",
	"vec": "⃗", "dot": "̇", "ddot": "̈", "check": "̌", "acute": "́",
	"grave": "̀", "breve": "̆", "overrightarrow": "⃗", "overleftarrow": "⃖",
}

var latexBlackboard = map[string]string{"R": "ℝ", "N": "ℕ", "Z": "ℤ", "Q": "ℚ", "C": "ℂ"}

// latexSymbols adalah kebalikan symbolCommands, ditambah alias umum.
var latexSymbols = func() map[string]string {
	m := map[string]string{}
	for r, cmd := range symbolCommands {
		c := strings.TrimSpace(cmd)
		if strings.HasPrefix(c, `\`) && !strings.ContainsAny(c, "{}^") {
			name := strings.TrimPrefix(c, `\`)
			if _, ok := m[name]; !ok {
				m[name] = string(r)
			}
		}
	}
	m["Delta"] = "Δ"
	m["epsilon"] = "ϵ"
	m["leq"], m["geq"], m["neq"] = "≤", "≥", "≠"
	m["rightarrow"], m["gets"] = "→", "←"
	m["lbrace"], m["rbrace"] = "{", "}"
	m["backslash"] = `\`
	m["sim"] = "∼"
	m["cdot"] = "⋅"
	m["prime"] = "′"
	m["dots"], m["ldots"] = "…", "…"
	m["land"], m["wedge"] = "∧", "∧"
	m["lor"], m["vee"] = "∨", "∨"
	m["lnot"], m["neg"] = "¬", "¬"
	m["le"], m["ge"], m["ne"] = "≤", "≥", "≠"
	return m
}()
