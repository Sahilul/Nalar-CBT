package importer

import (
	"strings"
	"unicode"
)

// ommlConv mengubah rumus Equation Word (OMML) menjadi LaTeX yang dirender
// KaTeX di CBT. Elemen yang belum dikenal tidak dibuang: isinya tetap
// dikonversi apa adanya dan unsupported diisi supaya halaman validasi bisa
// memberi pengingat.
type ommlConv struct {
	unsupported []string
}

// ommlToLatex mengonversi satu <m:oMath> atau <m:oMathPara>.
func ommlToLatex(n *xnode) (latex string, unsupported []string) {
	c := &ommlConv{}
	var out string
	if n.isMath("oMathPara") {
		parts := make([]string, 0, 1)
		for i := range n.Nodes {
			if n.Nodes[i].isMath("oMath") {
				parts = append(parts, c.seq(&n.Nodes[i]))
			}
		}
		out = strings.Join(parts, ` \\ `)
	} else {
		out = c.seq(n)
	}
	return strings.TrimSpace(out), c.unsupported
}

// seq mengonversi semua anak secara berurutan.
func (c *ommlConv) seq(n *xnode) string {
	var sb strings.Builder
	for i := range n.Nodes {
		c.write(&sb, c.node(&n.Nodes[i]))
	}
	return sb.String()
}

// write menyambung potongan LaTeX; spasi disisipkan bila perintah (\alpha)
// bertemu huruf supaya tidak terbaca sebagai \alphax.
func (c *ommlConv) write(sb *strings.Builder, s string) {
	if s == "" {
		return
	}
	cur := sb.String()
	if cur != "" && endsWithCommand(cur) {
		r := []rune(s)[0]
		if unicode.IsLetter(r) {
			sb.WriteByte(' ')
		}
	}
	sb.WriteString(s)
}

func endsWithCommand(s string) bool {
	i := len(s) - 1
	for i >= 0 && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z')) {
		i--
	}
	return i >= 0 && i < len(s)-1 && s[i] == '\\'
}

// arg mengonversi anak bernama local (mis. num, den, e, sub, sup).
func (c *ommlConv) arg(n *xnode, local string) string {
	a := n.child(local)
	if a == nil {
		return ""
	}
	return c.seq(a)
}

func group(s string) string { return "{" + s + "}" }

// base membungkus basis pangkat/indeks dengan {} kecuali satu karakter
// atau satu perintah (x^{2}, \alpha^{2}), sama dengan cara umum menulis.
func base(s string) string {
	t := strings.TrimSpace(s)
	if len([]rune(t)) == 1 {
		return t
	}
	if strings.HasPrefix(t, `\`) && len(t) > 1 && isPlainWord(t[1:]) {
		return t
	}
	return group(s)
}

func (c *ommlConv) node(n *xnode) string {
	if !n.isM() {
		// Run Word di dalam rumus (jarang) atau elemen lain: ambil teksnya.
		if n.is("r") || n.is("t") {
			return latexText(plainText(n))
		}
		return ""
	}
	switch n.XMLName.Local {
	case "r":
		return c.run(n)
	case "t":
		return latexText(n.Text)
	case "f":
		num, den := c.arg(n, "num"), c.arg(n, "den")
		typ := ""
		if pr := n.child("fPr"); pr != nil {
			typ, _ = pr.val("type")
		}
		switch typ {
		case "lin":
			return num + "/" + den
		case "skw":
			return "^{" + num + "}/_{" + den + "}"
		case "noBar":
			return `\genfrac{}{}{0pt}{}` + group(num) + group(den)
		}
		return `\frac` + group(num) + group(den)
	case "sSup":
		return base(c.arg(n, "e")) + "^" + group(c.arg(n, "sup"))
	case "sSub":
		return base(c.arg(n, "e")) + "_" + group(c.arg(n, "sub"))
	case "sSubSup":
		return base(c.arg(n, "e")) + "_" + group(c.arg(n, "sub")) + "^" + group(c.arg(n, "sup"))
	case "sPre":
		return "{}_" + group(c.arg(n, "sub")) + "^" + group(c.arg(n, "sup")) + group(c.arg(n, "e"))
	case "rad":
		deg := c.arg(n, "deg")
		hide := false
		if pr := n.child("radPr"); pr != nil {
			hide = pr.on("degHide")
		}
		if hide || strings.TrimSpace(deg) == "" {
			return `\sqrt` + group(c.arg(n, "e"))
		}
		return `\sqrt[` + deg + `]` + group(c.arg(n, "e"))
	case "nary":
		return c.nary(n)
	case "d":
		return c.delim(n)
	case "m":
		return c.matrix(n)
	case "func":
		return c.fn(n)
	case "limLow":
		e, lim := c.arg(n, "e"), c.arg(n, "lim")
		if op, ok := limitOperator(e); ok {
			return op + "_" + group(lim)
		}
		return `\underset` + group(lim) + group(e)
	case "limUpp":
		e, lim := c.arg(n, "e"), c.arg(n, "lim")
		if op, ok := limitOperator(e); ok {
			return op + "^" + group(lim)
		}
		return `\overset` + group(lim) + group(e)
	case "acc":
		chr := "̂"
		if pr := n.child("accPr"); pr != nil {
			if v, ok := pr.val("chr"); ok && v != "" {
				chr = v
			}
		}
		return accentCommand(chr) + group(c.arg(n, "e"))
	case "bar":
		pos := "bot"
		if pr := n.child("barPr"); pr != nil {
			if v, ok := pr.val("pos"); ok && v != "" {
				pos = v
			}
		}
		if pos == "top" {
			return `\overline` + group(c.arg(n, "e"))
		}
		return `\underline` + group(c.arg(n, "e"))
	case "groupChr":
		chr, pos := "⏟", "bot"
		if pr := n.child("groupChrPr"); pr != nil {
			if v, ok := pr.val("chr"); ok && v != "" {
				chr = v
			}
			if v, ok := pr.val("pos"); ok && v != "" {
				pos = v
			}
		}
		e := c.arg(n, "e")
		switch {
		case chr == "⏟":
			return `\underbrace` + group(e)
		case chr == "⏞":
			return `\overbrace` + group(e)
		case pos == "top":
			return `\overset` + group(latexText(chr)) + group(e)
		}
		return `\underset` + group(latexText(chr)) + group(e)
	case "borderBox":
		return `\boxed` + group(c.arg(n, "e"))
	case "box", "phant":
		return c.arg(n, "e")
	case "eqArr":
		rows := make([]string, 0, len(n.Nodes))
		for i := range n.Nodes {
			if n.Nodes[i].isMath("e") {
				rows = append(rows, c.seq(&n.Nodes[i]))
			}
		}
		return `\begin{aligned}` + strings.Join(rows, ` \\ `) + `\end{aligned}`
	case "e", "num", "den", "sub", "sup", "deg", "lim", "fName", "oMath":
		return c.seq(n)
	case "rPr", "fPr", "radPr", "naryPr", "dPr", "mPr", "funcPr", "limLowPr", "limUppPr",
		"accPr", "barPr", "groupChrPr", "borderBoxPr", "boxPr", "eqArrPr", "sSupPr", "sSubPr",
		"sSubSupPr", "sPrePr", "phantPr", "ctrlPr", "argPr", "oMathParaPr":
		return ""
	}
	c.unsupported = append(c.unsupported, n.XMLName.Local)
	return c.seq(n)
}

// run mengonversi m:r. Teks normal (m:nor) menjadi \text{...}.
func (c *ommlConv) run(n *xnode) string {
	normal := false
	if pr := n.child("rPr"); pr != nil {
		normal = pr.on("nor")
	}
	var sb strings.Builder
	for i := range n.Nodes {
		ch := &n.Nodes[i]
		if ch.XMLName.Local == "t" {
			if normal {
				sb.WriteString(`\text{` + textModeEscape(ch.Text) + `}`)
			} else {
				c.write(&sb, latexText(ch.Text))
			}
		}
	}
	return sb.String()
}

func (c *ommlConv) nary(n *xnode) string {
	chr, limLoc := "∫", ""
	subHide, supHide := false, false
	if pr := n.child("naryPr"); pr != nil {
		if v, ok := pr.val("chr"); ok && v != "" {
			chr = v
		}
		limLoc, _ = pr.val("limLoc")
		subHide = pr.on("subHide")
		supHide = pr.on("supHide")
	}
	op, ok := naryOps[chr]
	if !ok {
		op = latexText(chr)
	}
	if limLoc == "undOvr" && (op == `\int` || op == `\iint` || op == `\iiint` || op == `\oint`) {
		op += `\limits`
	}
	sub, sup := c.arg(n, "sub"), c.arg(n, "sup")
	out := op
	if !subHide && strings.TrimSpace(sub) != "" {
		out += "_" + group(sub)
	}
	if !supHide && strings.TrimSpace(sup) != "" {
		out += "^" + group(sup)
	}
	return out + " " + c.arg(n, "e")
}

var naryOps = map[string]string{
	"∑": `\sum`, "∏": `\prod`, "∐": `\coprod`,
	"∫": `\int`, "∬": `\iint`, "∭": `\iiint`, "∮": `\oint`,
	"⋃": `\bigcup`, "⋂": `\bigcap`, "⋁": `\bigvee`, "⋀": `\bigwedge`,
}

// delim mengonversi m:d (kurung). Beberapa m:e dipisah sepChr (bawaan |).
func (c *ommlConv) delim(n *xnode) string {
	beg, end, sep := "(", ")", "|"
	if pr := n.child("dPr"); pr != nil {
		if v, ok := pr.val("begChr"); ok {
			beg = v
		}
		if v, ok := pr.val("endChr"); ok {
			end = v
		}
		if v, ok := pr.val("sepChr"); ok {
			sep = v
		}
	}
	parts := make([]string, 0, 1)
	for i := range n.Nodes {
		if n.Nodes[i].isMath("e") {
			parts = append(parts, c.seq(&n.Nodes[i]))
		}
	}
	inner := strings.Join(parts, delimSep(sep))
	// Matriks di dalam kurung ditulis sebagai pmatrix/bmatrix/vmatrix.
	if len(parts) == 1 && strings.HasPrefix(inner, `\begin{matrix}`) && strings.HasSuffix(inner, `\end{matrix}`) {
		body := strings.TrimSuffix(strings.TrimPrefix(inner, `\begin{matrix}`), `\end{matrix}`)
		switch beg + end {
		case "()":
			return `\begin{pmatrix}` + body + `\end{pmatrix}`
		case "[]":
			return `\begin{bmatrix}` + body + `\end{bmatrix}`
		case "||":
			return `\begin{vmatrix}` + body + `\end{vmatrix}`
		case "{}":
			return `\begin{Bmatrix}` + body + `\end{Bmatrix}`
		}
	}
	return `\left` + delimChar(beg) + inner + `\right` + delimChar(end)
}

func delimSep(s string) string {
	switch s {
	case "|":
		return `\mid `
	case "":
		return ""
	}
	return latexText(s)
}

func delimChar(s string) string {
	switch s {
	case "":
		return "."
	case "(", ")", "[", "]", "|", "/":
		return s
	case "{":
		return `\{`
	case "}":
		return `\}`
	case "‖":
		return `\|`
	case "⟨", "〈":
		return `\langle`
	case "⟩", "〉":
		return `\rangle`
	case "⌊":
		return `\lfloor`
	case "⌋":
		return `\rfloor`
	case "⌈":
		return `\lceil`
	case "⌉":
		return `\rceil`
	}
	return "."
}

func (c *ommlConv) matrix(n *xnode) string {
	rows := make([]string, 0)
	for i := range n.Nodes {
		r := &n.Nodes[i]
		if !r.isMath("mr") {
			continue
		}
		cells := make([]string, 0)
		for j := range r.Nodes {
			if r.Nodes[j].isMath("e") {
				cells = append(cells, c.seq(&r.Nodes[j]))
			}
		}
		rows = append(rows, strings.Join(cells, " & "))
	}
	return `\begin{matrix}` + strings.Join(rows, ` \\ `) + `\end{matrix}`
}

// fn mengonversi m:func: nama fungsi dikenal menjadi perintah KaTeX.
func (c *ommlConv) fn(n *xnode) string {
	name := strings.TrimSpace(c.arg(n, "fName"))
	e := c.arg(n, "e")
	if op, ok := functionCommand(name); ok {
		name = op
	} else if isPlainWord(name) {
		name = `\operatorname{` + name + `}`
	}
	return name + " " + e
}

var knownFunctions = map[string]bool{
	"sin": true, "cos": true, "tan": true, "cot": true, "sec": true, "csc": true,
	"arcsin": true, "arccos": true, "arctan": true, "sinh": true, "cosh": true, "tanh": true,
	"log": true, "ln": true, "lg": true, "exp": true, "lim": true, "max": true, "min": true,
	"sup": true, "inf": true, "det": true, "deg": true, "gcd": true, "arg": true, "dim": true,
}

func functionCommand(name string) (string, bool) {
	if knownFunctions[name] {
		return `\` + name, true
	}
	// Nama yang sudah berupa perintah (\lim dari limLow) dibiarkan.
	if strings.HasPrefix(name, `\`) {
		return name, true
	}
	return "", false
}

// limitOperator: m:limLow dengan isi "lim"/"max"/... ditulis \lim_{...}.
func limitOperator(e string) (string, bool) {
	t := strings.TrimSpace(e)
	if knownFunctions[t] {
		return `\` + t, true
	}
	if strings.HasPrefix(t, `\`) && knownFunctions[strings.TrimPrefix(t, `\`)] {
		return t, true
	}
	return "", false
}

func isPlainWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func accentCommand(chr string) string {
	switch chr {
	case "̂", "^":
		return `\hat`
	case "̃", "~":
		return `\tilde`
	case "̄", "̅", "¯":
		return `\bar`
	case "⃗", "→":
		return `\vec`
	case "̇", "˙":
		return `\dot`
	case "̈", "¨":
		return `\ddot`
	case "̌", "ˇ":
		return `\check`
	case "́", "´":
		return `\acute`
	case "̀", "`":
		return `\grave`
	case "̆", "˘":
		return `\breve`
	case "⃖", "←":
		return `\overleftarrow`
	}
	return `\hat`
}

// latexText mengubah teks rumus (huruf, angka, simbol Unicode) ke LaTeX.
func latexText(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if cmd, ok := symbolCommands[r]; ok {
			if sb.Len() > 0 && endsWithCommand(sb.String()) && !strings.HasPrefix(cmd, `\`) && unicode.IsLetter([]rune(cmd)[0]) {
				sb.WriteByte(' ')
			}
			sb.WriteString(cmd)
			continue
		}
		switch r {
		case '{', '}', '%', '#', '$', '_':
			sb.WriteByte('\\')
			sb.WriteRune(r)
		case '\\':
			sb.WriteString(`\backslash `)
		case '~':
			sb.WriteString(`\sim `)
		case '^':
			sb.WriteString(`\hat{}`)
		case ' ':
			sb.WriteString(`\ `)
		case ' ', ' ', ' ', ' ':
			// Spasi di rumus diatur KaTeX; spasi Word diabaikan.
		default:
			if endsWithCommand(sb.String()) && unicode.IsLetter(r) {
				sb.WriteByte(' ')
			}
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// textModeEscape menyiapkan teks untuk \text{...}.
func textModeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\textbackslash{}`, "{", `\{`, "}", `\}`, "%", `\%`, "#", `\#`, "$", `\$`, "_", `\_`, "&", `\&`, "~", `\textasciitilde{}`, "^", `\textasciicircum{}`)
	return r.Replace(s)
}

// symbolCommands memetakan simbol Unicode yang umum di Equation Word.
var symbolCommands = map[rune]string{
	// Huruf Yunani
	'α': `\alpha`, 'β': `\beta`, 'γ': `\gamma`, 'δ': `\delta`, 'ε': `\varepsilon`, 'ϵ': `\epsilon`,
	'ζ': `\zeta`, 'η': `\eta`, 'θ': `\theta`, 'ϑ': `\vartheta`, 'ι': `\iota`, 'κ': `\kappa`,
	'λ': `\lambda`, 'μ': `\mu`, 'ν': `\nu`, 'ξ': `\xi`, 'π': `\pi`, 'ϖ': `\varpi`, 'ρ': `\rho`,
	'ϱ': `\varrho`, 'σ': `\sigma`, 'ς': `\varsigma`, 'τ': `\tau`, 'υ': `\upsilon`, 'φ': `\varphi`,
	'ϕ': `\phi`, 'χ': `\chi`, 'ψ': `\psi`, 'ω': `\omega`,
	'Γ': `\Gamma`, 'Δ': `\Delta`, 'Θ': `\Theta`, 'Λ': `\Lambda`, 'Ξ': `\Xi`, 'Π': `\Pi`,
	'Σ': `\Sigma`, 'Υ': `\Upsilon`, 'Φ': `\Phi`, 'Ψ': `\Psi`, 'Ω': `\Omega`, '∆': `\Delta`,
	// Operator dan relasi
	'×': `\times `, '÷': `\div `, '±': `\pm `, '∓': `\mp `, '⋅': `\cdot `, '·': `\cdot `, '∗': `\ast `,
	'∘': `\circ `, '≤': `\le `, '≥': `\ge `, '≠': `\ne `, '≈': `\approx `, '≡': `\equiv `,
	'≅': `\cong `, '∼': `\sim `, '≃': `\simeq `, '∝': `\propto `, '≪': `\ll `, '≫': `\gg `,
	'∈': `\in `, '∉': `\notin `, '∋': `\ni `, '⊂': `\subset `, '⊃': `\supset `, '⊆': `\subseteq `,
	'⊇': `\supseteq `, '∪': `\cup `, '∩': `\cap `, '∅': `\emptyset `, '∧': `\land `, '∨': `\lor `,
	'¬': `\neg `, '∀': `\forall `, '∃': `\exists `, '∄': `\nexists `, '∴': `\therefore `, '∵': `\because `,
	'∞': `\infty `, '∂': `\partial `, '∇': `\nabla `, '√': `\surd `, '∠': `\angle `, '⊥': `\perp `,
	'∥': `\parallel `, '△': `\triangle `, '°': `^{\circ}`, '′': `'`, '″': `''`, '…': `\ldots `,
	'⋯': `\cdots `, '⋮': `\vdots `, '⋱': `\ddots `, '→': `\to `, '←': `\leftarrow `,
	'↔': `\leftrightarrow `, '⇒': `\Rightarrow `, '⇐': `\Leftarrow `, '⇔': `\Leftrightarrow `,
	'↑': `\uparrow `, '↓': `\downarrow `, '↦': `\mapsto `, 'ℝ': `\mathbb{R}`, 'ℕ': `\mathbb{N}`,
	'ℤ': `\mathbb{Z}`, 'ℚ': `\mathbb{Q}`, 'ℂ': `\mathbb{C}`, 'ℓ': `\ell `, 'ℏ': `\hbar `,
	'−': `-`, '–': `-`, '⁄': `/`, '∣': `\mid `, '∤': `\nmid `, '⟂': `\perp `,
}
