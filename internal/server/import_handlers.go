package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"nalar/internal/paths"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"nalar/internal/auth"
	"nalar/internal/domain/question"
	authmw "nalar/internal/http/authmw"
	"nalar/internal/importer"
	"nalar/internal/service"
	"nalar/internal/web"
)

// maxSoalImportBytes adalah batas ukuran berkas import soal.
const maxSoalImportBytes = 10 << 20

// importTTL adalah lama hasil baca berkas disimpan sebelum guru menyimpan.
const importTTL = 60 * time.Minute

func (a *App) registerImportRoutes(admin fiber.Router) {
	g := admin.Group("/banksoal/:id/import", authmw.RequirePerm("bank.import"))
	g.Get("/", a.handleImportPage)
	g.Post("/", a.handleImportSubmit)
	g.Get("/templat-word", a.handleImportWordTemplate)
	g.Get("/validasi/:token", a.handleImportValidation)
	g.Get("/validasi/:token/gambar/:n", a.handleImportStagedImage)
	g.Post("/validasi/:token/simpan", a.handleImportCommit)
	g.Post("/validasi/:token/batal", a.handleImportCancel)
}

// handleImportPage: import soal berupa modal di halaman Soal. Alamat lama
// diarahkan ke sana dan modal langsung terbuka (?impor=1).
func (a *App) handleImportPage(c *fiber.Ctx) error {
	return c.Redirect(paths.Admin+"/banksoal/"+c.Params("id")+"/soal?impor=1", fiber.StatusSeeOther)
}

// importSession adalah hasil baca satu berkas yang menunggu disimpan.
// Disimpan di Redis supaya bisa dibuka dari node aplikasi mana pun.
type importSession struct {
	BankID    string          `json:"bank_id"`
	UserID    string          `json:"user_id"`
	FileName  string          `json:"file_name"`
	Source    string          `json:"source"` // selalu "word"
	CreatedAt time.Time       `json:"created_at"`
	Staged    importer.Staged `json:"staged"`
}

func importKey(token string) string { return "nalar:qimport:" + token }

var importTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// handleImportSubmit membaca berkas Word dari modal Import, menyimpan
// hasilnya sementara, lalu mengarahkan ke halaman Validasi soal. Galat
// dikembalikan sebagai JSON 422 untuk ditampilkan di modal. Word (templat
// per bank) satu-satunya format impor.
func (a *App) handleImportSubmit(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return modalFail(c, "ID bank soal tidak valid")
	}
	if _, err := a.bankByID(c, bankID, service.BankWrite); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return modalFail(c, "Bank soal tidak ditemukan")
		}
		return modalFail(c, bankErrMsg(err))
	}
	sess := importSession{BankID: bankID.String(), UserID: currentUserID(c), CreatedAt: time.Now(), Source: "word"}
	file, ferr := c.FormFile("file")
	if ferr != nil || file == nil || file.Size == 0 {
		return modalFail(c, "Pilih berkas Word (.docx) yang sudah diisi")
	}
	if !strings.HasSuffix(strings.ToLower(file.Filename), ".docx") {
		return modalFail(c, "Berkas harus Word (.docx). Unduh templat Word dari modal ini, isi soalnya, lalu unggah kembali")
	}
	if file.Size > maxSoalImportBytes {
		return modalFail(c, "Ukuran berkas melebihi 10 MB")
	}
	f, err := file.Open()
	if err != nil {
		return modalFail(c, "Berkas tidak dapat dibaca")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if err != nil {
		return modalFail(c, "Berkas tidak dapat dibaca")
	}
	sess.FileName = file.Filename
	sess.Staged = importer.ParseWord(data)
	filled := 0
	for _, q := range sess.Staged.Questions {
		if !q.Empty {
			filled++
		}
	}
	if filled == 0 && len(sess.Staged.Errors) == 0 {
		return modalFail(c, "Belum ada soal yang diisi di berkas ini. Isi teks soal, opsi, dan kunci di tabelnya, lalu unggah lagi")
	}
	token, err := auth.NewID()
	if err != nil {
		return modalFail(c, "Gagal menyiapkan validasi. Coba lagi.")
	}
	body, err := json.Marshal(sess)
	if err != nil {
		return modalFail(c, "Gagal menyiapkan validasi. Coba lagi.")
	}
	if err := a.rdb.Set(c.UserContext(), importKey(token), body, importTTL).Err(); err != nil {
		a.log.Error("simpan sesi impor", "err", err)
		return modalFail(c, "Gagal menyiapkan validasi. Coba lagi.")
	}
	a.audit(c, "bank.import.read", bankID.String(), map[string]any{"file": sess.FileName, "questions": len(sess.Staged.Questions)})
	return createDone(c, paths.Admin+"/banksoal/"+bankID.String()+"/import/validasi/"+token)
}

// loadImportSession mengambil sesi impor milik pengguna ini untuk bank ini.
func (a *App) loadImportSession(c *fiber.Ctx) (*importSession, string, error) {
	token := c.Params("token")
	if !importTokenRe.MatchString(token) {
		return nil, "", fiber.NewError(fiber.StatusNotFound, "hasil impor tidak ditemukan")
	}
	body, err := a.rdb.Get(c.UserContext(), importKey(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, token, fiber.NewError(fiber.StatusNotFound, "hasil impor sudah kedaluwarsa (lebih dari 60 menit) atau sudah disimpan. Unggah berkasnya lagi")
	}
	if err != nil {
		return nil, token, err
	}
	var s importSession
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, token, err
	}
	if s.BankID != c.Params("id") || s.UserID != currentUserID(c) {
		return nil, token, fiber.NewError(fiber.StatusNotFound, "hasil impor tidak ditemukan")
	}
	// Akses dicek ulang: bank bisa dikunci atau dipindah pemilik setelah unggah.
	if _, err := a.bankFor(c, service.BankWrite); err != nil {
		return nil, token, bankPageErr(err)
	}
	return &s, token, nil
}

// importPlan adalah hasil pencocokan soal dari berkas dengan nomor di bank.
type importPlan struct {
	Items    []importPlanItem
	Count    int // jumlah nomor di komposisi
	ByNumber map[int]int
}

type importPlanItem struct {
	importer.StagedQuestion
	Existing *service.Question // soal lama di nomor itu (akan ditimpa)
	SlotType question.Type
}

func (it importPlanItem) status() string {
	switch {
	case len(it.Errors) > 0:
		return "bad"
	case len(it.Warnings) > 0:
		return "warn"
	}
	return "ok"
}

// planImport mencocokkan soal dengan nomor di komposisi bank dan menambah
// galat/pengingat yang bergantung pada bank (tipe nomor, jumlah opsi bawaan,
// soal lama yang ditimpa).
func planImport(bank *service.QuestionBank, slots []questionSlot, s *importSession) importPlan {
	count := 0
	for _, sl := range slots {
		if !sl.Extra {
			count++
		}
	}
	plan := importPlan{Count: count, ByNumber: map[int]int{}}
	for _, sq := range s.Staged.Questions {
		if sq.Empty {
			continue // nomor di templat yang belum dikerjakan
		}
		it := importPlanItem{StagedQuestion: sq}
		it.Errors = append([]importer.QIssue(nil), sq.Errors...)
		it.Warnings = append([]importer.QIssue(nil), sq.Warnings...)
		n := it.Number
		switch {
		case n < 1 || n > count:
			it.Errors = append(it.Errors, importer.QIssue{Where: "baris nomor", Message: fmt.Sprintf("nomor %d tidak ada di komposisi bank (nomor 1 sampai %d)", n, count)})
		default:
			sl := slots[n-1]
			it.SlotType = sl.Type
			if sq.Question.Type != 0 && sl.Type != sq.Question.Type {
				it.Errors = append(it.Errors, importer.QIssue{Where: "baris Tipe", Message: fmt.Sprintf("tipe ditulis %s, tetapi nomor %d di komposisi adalah %s (%s). Ubah baris Tipe, atau ubah komposisi bank", sq.Code, n, codeOf(sl.Type), sl.Type.String())})
			}
			it.Existing = sl.Question
		}
		if len(it.Errors) == 0 {
			switch it.Question.Type {
			case question.TypeSingleChoice, question.TypeMultipleChoice:
				want := service.LimitOptionCount(bank.Limits, int16(it.Question.Type))
				if got := len(it.Question.Payload.Options); got != want {
					it.Warnings = append(it.Warnings, importer.QIssue{Where: "opsi", Message: fmt.Sprintf("berisi %d opsi, bawaan bank %d. Soal tetap disimpan apa adanya", got, want)})
				}
			}
			keepExisting(&it)
		}
		if n > 0 {
			plan.ByNumber[n] = len(plan.Items)
		}
		plan.Items = append(plan.Items, it)
	}
	return plan
}

// keepExisting mempertahankan bagian soal lama yang tidak dibawa Word:
// audio Listening dan posisi titik label gambar.
func keepExisting(it *importPlanItem) {
	old := it.Existing
	q := &it.Question
	if old == nil || old.Type != q.Type {
		return
	}
	switch q.Type {
	case question.TypeListening:
		if q.Payload.AudioID == "" && old.Payload.AudioID != "" {
			q.Payload.AudioID, q.Payload.MaxPlay = old.Payload.AudioID, old.Payload.MaxPlay
			it.Warnings = dropWarning(it.Warnings, "audio")
		}
	case question.TypeImageLabel:
		if len(old.Payload.Labels) == len(q.Payload.Labels) {
			for i := range q.Payload.Labels {
				q.Payload.Labels[i].X, q.Payload.Labels[i].Y = old.Payload.Labels[i].X, old.Payload.Labels[i].Y
			}
			if !strings.HasPrefix(q.Payload.ImageID, "word-img:") && q.Payload.ImageID == old.Payload.ImageID {
				it.Warnings = dropWarning(it.Warnings, "posisi titik")
			}
		}
	}
}

func dropWarning(ws []importer.QIssue, contains string) []importer.QIssue {
	out := ws[:0]
	for _, w := range ws {
		if !strings.Contains(w.Message, contains) {
			out = append(out, w)
		}
	}
	return out
}

func codeOf(t question.Type) string {
	for _, c := range importer.TypeCodes() {
		if tt, _ := importer.TypeFromCode(c); tt == t {
			return c
		}
	}
	return ""
}

// handleImportStagedImage menyajikan gambar dari berkas Word yang belum
// disimpan, untuk pratinjau di halaman validasi.
func (a *App) handleImportStagedImage(c *fiber.Ctx) error {
	s, _, err := a.loadImportSession(c)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(c.Params("n"))
	if err != nil || n < 0 || n >= len(s.Staged.Images) {
		return fiber.ErrNotFound
	}
	img := s.Staged.Images[n]
	c.Set(fiber.HeaderContentType, img.Mime)
	c.Set(fiber.HeaderCacheControl, "private, max-age=600")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(img.Data)
}

// handleImportCancel membuang hasil impor.
func (a *App) handleImportCancel(c *fiber.Ctx) error {
	_, token, err := a.loadImportSession(c)
	if err == nil {
		_ = a.rdb.Del(c.UserContext(), importKey(token)).Err()
	}
	return c.Redirect(paths.Admin+"/banksoal/"+c.Params("id")+"/soal?ok="+url.QueryEscape("Impor dibatalkan. Tidak ada soal yang disimpan."), fiber.StatusSeeOther)
}

// handleImportCommit menyimpan nomor yang valid. Nomor bermasalah dilewati
// dan soal lama di nomor itu tidak berubah.
func (a *App) handleImportCommit(c *fiber.Ctx) error {
	s, token, err := a.loadImportSession(c)
	if err != nil {
		return err
	}
	bankID := uuid.MustParse(s.BankID)
	ctx := c.UserContext()
	bank, slots, err := a.loadQuestionSlots(ctx, bankID)
	if err != nil {
		return err
	}
	plan := planImport(bank, slots, s)
	userID, _ := uuid.Parse(currentUserID(c))
	uploaded := map[int]uuid.UUID{}
	folder := ""
	var saved []int
	var skipped []string
	var failed []string
	for _, it := range plan.Items {
		if it.status() == "bad" {
			if it.Number > 0 {
				skipped = append(skipped, strconv.Itoa(it.Number))
			} else {
				skipped = append(skipped, it.Where)
			}
			continue
		}
		q := it.Question
		// Unggah gambar Word yang dipakai soal ini (sekali per gambar).
		var upErr error
		for _, idx := range importer.WordImagesIn(q) {
			if _, ok := uploaded[idx]; ok || idx >= len(s.Staged.Images) {
				continue
			}
			if folder == "" {
				if folder, upErr = a.importMediaFolder(ctx, bank); upErr != nil {
					break
				}
			}
			img := s.Staged.Images[idx]
			name := fmt.Sprintf("%s-no%d-%s", bank.Code, it.Number, img.Name)
			id, err := a.media.Upload(ctx, folder, name, img.Mime, bytes.NewReader(img.Data), int64(len(img.Data)), userID)
			if err != nil {
				upErr = err
				break
			}
			uploaded[idx] = id
		}
		if upErr != nil {
			a.log.Error("unggah gambar impor", "err", upErr)
			failed = append(failed, strconv.Itoa(it.Number))
			continue
		}
		importer.ResolveWordImages(&q,
			func(i int) string { return paths.Admin + "/media/" + uploaded[i].String() + "/file" },
			func(i int) string { return uploaded[i].String() })
		in := service.QuestionInput{
			Type: q.Type, Payload: q.Payload, AnswerKey: q.AnswerKey,
			AbsoluteEval: q.AbsoluteEval, CaseSensitive: q.CaseSensitive,
			Sequence: int32(it.Number), //nolint:gosec // nomor dibatasi komposisi
		}
		if it.Existing != nil {
			in.AbsoluteEval, in.CaseSensitive, in.CompetenceID = it.Existing.AbsoluteEval, it.Existing.CaseSensitive, it.Existing.CompetenceID
			err = a.questions.Update(ctx, it.Existing.ID, in)
		} else {
			_, err = a.questions.Create(ctx, bankID, in)
		}
		if err != nil {
			a.log.Error("simpan soal impor", "nomor", it.Number, "err", err)
			failed = append(failed, strconv.Itoa(it.Number))
			continue
		}
		saved = append(saved, it.Number)
	}
	if len(saved) > 0 {
		a.invalidatePaket(c, bankID)
	}
	_ = a.rdb.Del(ctx, importKey(token)).Err()
	a.audit(c, "bank.import", bankID.String(), map[string]any{"file": s.FileName, "saved": len(saved), "skipped": len(skipped), "failed": len(failed)})
	msg := fmt.Sprintf("%d soal disimpan.", len(saved))
	if len(skipped) > 0 {
		msg += fmt.Sprintf(" %d dilewati karena bermasalah (nomor %s).", len(skipped), strings.Join(skipped, ", "))
	}
	if len(failed) > 0 {
		msg += fmt.Sprintf(" %d gagal disimpan (nomor %s); coba impor ulang nomor itu.", len(failed), strings.Join(failed, ", "))
	}
	to := paths.Admin + "/banksoal/" + bankID.String() + "/soal"
	if len(saved) > 0 {
		to += "?n=" + strconv.Itoa(saved[0]) + "&ok=" + url.QueryEscape(msg)
	} else {
		to += "?err=" + url.QueryEscape(msg)
	}
	return c.Redirect(to, fiber.StatusSeeOther)
}

// importMediaFolder mencari atau membuat folder Media "Import soal/<kode bank>".
func (a *App) importMediaFolder(ctx context.Context, bank *service.QuestionBank) (string, error) {
	folders, err := a.media.Folders(ctx)
	if err != nil {
		return "", err
	}
	find := func(parent, name string) string {
		for _, f := range folders {
			if f.ParentID == parent && strings.EqualFold(f.Name, name) {
				return f.ID.String()
			}
		}
		return ""
	}
	root := find("", "Import soal")
	if root == "" {
		id, err := a.media.CreateFolder(ctx, "", "Import soal")
		if err != nil {
			return "", err
		}
		root = id.String()
	}
	if sub := find(root, bank.Code); sub != "" {
		return sub, nil
	}
	id, err := a.media.CreateFolder(ctx, root, bank.Code)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// handleImportWordTemplate mengunduh templat Word sesuai komposisi bank,
// berisi soal yang sudah ada.
func (a *App) handleImportWordTemplate(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	bankID := b.ID
	ctx := c.UserContext()
	bank, slots, err := a.loadQuestionSlots(ctx, bankID)
	if err != nil {
		return err
	}
	in := importer.TemplateInput{
		BankName: bank.Name,
		BankCode: bank.Code,
		LoadImage: func(id string) ([]byte, string, error) {
			mid, err := uuid.Parse(id)
			if err != nil {
				return nil, "", err
			}
			rc, m, err := a.media.Open(ctx, mid)
			if err != nil {
				return nil, "", err
			}
			defer rc.Close()
			data, err := io.ReadAll(io.LimitReader(rc, 10<<20))
			return data, m.Mime, err
		},
	}
	for i, sl := range slots {
		if sl.Extra {
			continue
		}
		ts := importer.TemplateSlot{Number: i + 1, Type: sl.Type}
		if sl.Question != nil {
			q := question.Question{Type: sl.Question.Type, Payload: sl.Question.Payload, AnswerKey: sl.Question.AnswerKey}
			ts.Question = &q
		}
		switch sl.Type {
		case question.TypeMultipleChoice:
			ts.OptionCount = service.LimitOptionCount(bank.Limits, int16(question.TypeMultipleChoice))
		default:
			ts.OptionCount = service.LimitOptionCount(bank.Limits, int16(question.TypeSingleChoice))
		}
		in.Slots = append(in.Slots, ts)
	}
	if len(in.Slots) == 0 {
		return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/soal?err="+url.QueryEscape("Atur komposisi soal bank ini dulu; templat Word disusun dari komposisi."), fiber.StatusSeeOther)
	}
	data, err := importer.BuildWordTemplate(in)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "gagal membuat templat Word")
	}
	name := "templat-soal-" + safeFileName(bank.Code) + ".docx"
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+name+`"`)
	return c.Send(data)
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeFileName(s string) string {
	s = strings.Trim(unsafeFileChars.ReplaceAllString(s, "-"), "-")
	if s == "" {
		return "bank"
	}
	return s
}

// handleImportValidation menampilkan halaman Validasi soal.
func (a *App) handleImportValidation(c *fiber.Ctx) error {
	s, token, err := a.loadImportSession(c)
	if err != nil {
		return err
	}
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return nil
	}
	bankID := uuid.MustParse(s.BankID)
	bank, slots, err := a.loadQuestionSlots(c.UserContext(), bankID)
	if err != nil {
		return err
	}
	plan := planImport(bank, slots, s)
	v := web.ImportValidationView{
		BankID:   s.BankID,
		BankName: bank.Name,
		Token:    token,
		FileName: s.FileName,
		Uploaded: s.CreatedAt.Format("15:04"),
	}
	for _, e := range s.Staged.Errors {
		v.FileErrors = append(v.FileErrors, web.ImportIssueView{Where: e.Where, Message: e.Message})
	}
	for _, it := range plan.Items {
		switch it.status() {
		case "bad":
			v.Bad++
		case "warn":
			v.Warn++
		default:
			v.Ready++
		}
		if it.Existing != nil && it.status() != "bad" {
			v.Overwrite++
		}
	}
	v.Filter = c.Query("saring")
	switch v.Filter {
	case "bermasalah", "pengingat", "siap", "semua":
	default:
		v.Filter = "semua"
		if v.Bad > 0 {
			v.Filter = "bermasalah"
		}
	}
	for n := 1; n <= plan.Count; n++ {
		cell := web.ImportMapCell{Number: n, Status: "none", Title: fmt.Sprintf("Nomor %d (%s): tidak ada di berkas", n, slots[n-1].Type.String())}
		if i, ok := plan.ByNumber[n]; ok {
			it := plan.Items[i]
			cell.Status = it.status()
			cell.Title = fmt.Sprintf("Nomor %d (%s): %s", n, slots[n-1].Type.String(), strings.ToLower(importStatusText(it.status())))
		}
		v.Map = append(v.Map, cell)
	}
	base := paths.Admin + "/banksoal/" + s.BankID + "/import/validasi/" + token + "/gambar/"
	var items []importPlanItem
	for _, it := range plan.Items {
		if filterMatch(v.Filter, it.status()) {
			items = append(items, it)
		}
	}
	v.Total, v.PerPage = int64(len(items)), web.ParsePerPage(c.Query("per"), 25)
	items, v.Page = importItemsPage(items, c.QueryInt("page", 1), v.PerPage, c.QueryInt("nomor"))
	for _, it := range items {
		st := it.status()
		iv := web.ImportItemView{
			Number:    it.Number,
			Where:     it.Where,
			TypeName:  typeNameOf(it),
			Status:    st,
			Overwrite: it.Existing != nil && st != "bad",
		}
		for _, e := range it.Errors {
			iv.Errors = append(iv.Errors, web.ImportIssueView{Where: e.Where, Message: e.Message})
		}
		for _, w := range it.Warnings {
			iv.Warnings = append(iv.Warnings, web.ImportIssueView{Where: w.Where, Message: w.Message})
		}
		if it.Question.Type != 0 {
			q := it.Question
			// Gambar Word belum ada di Media: tampilkan dari hasil baca sementara.
			labelImg := ""
			if ref, ok := strings.CutPrefix(q.Payload.ImageID, "word-img:"); ok {
				labelImg = base + ref
			}
			importer.ResolveWordImages(&q, func(i int) string { return base + strconv.Itoa(i) }, func(int) string { return "" })
			if labelImg != "" {
				q.Payload.Text = `<p><img src="` + labelImg + `" alt="Gambar soal"></p>` + q.Payload.Text
			}
			iv.HasPreview = true
			iv.Preview = questionPreviewView(service.Question{Type: q.Type, Payload: q.Payload, AnswerKey: q.AnswerKey}, it.Number)
		}
		v.Items = append(v.Items, iv)
	}
	return renderHTML(c, web.ImportValidationPage(sess, groups, can, v, csrf))
}

// importItemsPage memotong items menjadi satu halaman. number (dari peta nomor)
// membuka halaman yang memuat nomor itu; page di luar jangkauan dipindah ke
// halaman terakhir.
func importItemsPage(items []importPlanItem, page, per, number int) ([]importPlanItem, int) {
	if number > 0 {
		if i := slices.IndexFunc(items, func(it importPlanItem) bool { return it.Number == number }); i >= 0 {
			page = i/per + 1
		}
	}
	page = max(1, min(page, (len(items)+per-1)/per))
	start := min((page-1)*per, len(items))
	return items[start:min(start+per, len(items))], page
}

func importStatusText(s string) string {
	switch s {
	case "bad":
		return "Bermasalah, tidak disimpan"
	case "warn":
		return "Ada pengingat"
	}
	return "Siap"
}

func filterMatch(filter, status string) bool {
	switch filter {
	case "bermasalah":
		return status == "bad"
	case "pengingat":
		return status == "warn"
	case "siap":
		return status == "ok"
	}
	return true
}

func typeNameOf(it importPlanItem) string {
	if it.Question.Type != 0 {
		return it.Question.Type.String()
	}
	if it.SlotType != 0 {
		return it.SlotType.String()
	}
	if it.Code != "" {
		return "Tipe " + it.Code
	}
	return "Tipe belum terbaca"
}
