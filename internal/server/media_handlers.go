package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

// maxMediaUploadBytes adalah batas keras body upload media (video 200MB + margin).
const maxMediaUploadBytes = 220 << 20

func (a *App) registerMediaRoutes(admin fiber.Router) {
	g := admin.Group("/media", authmw.RequirePerm("media.view"))

	g.Get("/", a.handleMediaList)
	g.Post("/folder", authmw.RequirePerm("media.update"), a.handleMediaFolderCreate)
	g.Post("/folder/hapus", authmw.RequirePerm("media.delete"), a.handleMediaFolderDelete)
	g.Post("/upload", authmw.RequirePerm("media.upload"), a.handleMediaUpload)
	g.Post("/upload.json", authmw.RequirePerm("media.upload"), a.handleMediaUploadJSON)
	g.Get("/pick.json", a.handleMediaPickJSON)
	g.Get("/:id/file", a.handleMediaFile)
	g.Post("/hapus", authmw.RequirePerm("media.delete"), a.handleMediaTrash)
	g.Post("/restore", authmw.RequirePerm("media.delete"), a.handleMediaRestore)
	g.Post("/kosongkan", authmw.RequirePerm("media.delete"), a.handleMediaEmptyTrash)
}

func (a *App) handleMediaList(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "media")
	if !ok {
		return nil
	}
	trashed := c.Query("trashed") == "1"
	page := 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	filter := service.MediaFilter{
		FolderID: c.Query("folder"),
		Q:        c.Query("q"),
		Page:     page,
		PerPage:  web.ParsePerPage(c.Query("per"), 50),
	}
	if trashed {
		t := true
		filter.Trashed = &t
	} else {
		f := false
		filter.Trashed = &f
	}
	items, total, err := a.media.List(c.UserContext(), filter)
	if err != nil {
		return a.mediaError(c, sess, groups, can, csrf, err)
	}
	folders, err := a.media.Folders(c.UserContext())
	if err != nil {
		return a.mediaError(c, sess, groups, can, csrf, err)
	}
	nodes := buildMediaFolderTree(folders)
	views := make([]web.MediaItemView, 0, len(items))
	for _, m := range items {
		views = append(views, web.MediaItemView{
			ID:        m.ID.String(),
			Name:      m.Name,
			Mime:      m.Mime,
			Kind:      m.Kind,
			Size:      humanSize(m.SizeBytes),
			Uploader:  m.UploaderName,
			CreatedAt: m.CreatedAt,
			Trashed:   m.Trashed,
			URL:       "/adm/media/" + m.ID.String() + "/file",
		})
	}
	return renderHTML(c, web.MediaPage(sess, groups, can, nodes, views,
		filter.FolderID, filter.Q, c.Query("ok"), c.Query("err"), csrf, trashed, filter.Page, total, filter.PerPage))
}

func (a *App) handleMediaFolderCreate(c *fiber.Ctx) error {
	parent := c.FormValue("parent_id")
	name := c.FormValue("name")
	if _, err := a.media.CreateFolder(c.UserContext(), parent, name); err != nil {
		return a.mediaRedirect(c, parent, "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, parent, "Folder dibuat.", "")
}

func (a *App) handleMediaFolderDelete(c *fiber.Ctx) error {
	ids := collectFormIDs(c, "ids")
	if len(ids) == 0 {
		return a.mediaRedirect(c, "", "", "Folder belum dipilih.")
	}
	if err := a.media.DeleteFolders(c.UserContext(), ids); err != nil {
		return a.mediaRedirect(c, "", "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, "", "Folder dihapus.", "")
}

func (a *App) handleMediaUpload(c *fiber.Ctx) error {
	folderID := c.FormValue("folder_id")
	fh, err := c.FormFile("file")
	if err != nil {
		return a.mediaRedirect(c, folderID, "", "Berkas belum dipilih.")
	}
	if fh.Size > maxMediaUploadBytes {
		return a.mediaRedirect(c, folderID, "", "Ukuran berkas terlalu besar.")
	}
	f, err := fh.Open()
	if err != nil {
		return a.mediaRedirect(c, folderID, "", "Berkas tidak dapat dibaca.")
	}
	defer f.Close()

	mime := fh.Header.Get("Content-Type")
	if mime == "" || mime == "application/octet-stream" {
		mime = sniffMime(f)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return a.mediaRedirect(c, folderID, "", "Berkas tidak dapat dibaca.")
		}
	}
	uid, err := uuid.Parse(currentUserID(c))
	if err != nil {
		uid = uuid.Nil
	}
	if _, err := a.media.Upload(c.UserContext(), folderID, fh.Filename, mime, f, fh.Size, uid); err != nil {
		return a.mediaRedirect(c, folderID, "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, folderID, "Berkas diunggah.", "")
}

func (a *App) handleMediaFile(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "media tidak ditemukan")
	}
	rc, m, err := a.media.Open(c.UserContext(), id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "media tidak ditemukan")
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "gagal membaca media")
	}
	c.Set(fiber.HeaderContentType, m.Mime)
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	c.Set(fiber.HeaderContentDisposition, "inline; filename=\""+url.PathEscape(m.Name)+"\"")
	return c.Send(data)
}

func (a *App) handleMediaTrash(c *fiber.Ctx) error {
	ids := parseUUIDList(c.FormValue("ids"))
	if len(ids) == 0 {
		ids = collectFormIDs(c, "ids")
	}
	if err := a.media.Trash(c.UserContext(), ids); err != nil {
		return a.mediaRedirect(c, c.FormValue("folder_id"), "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, c.FormValue("folder_id"), "Berkas dipindahkan ke tempat sampah.", "")
}

func (a *App) handleMediaRestore(c *fiber.Ctx) error {
	ids := collectFormIDs(c, "ids")
	if err := a.media.Restore(c.UserContext(), ids); err != nil {
		return a.mediaRedirect(c, "", "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, "", "Berkas dipulihkan.", "")
}

func (a *App) handleMediaEmptyTrash(c *fiber.Ctx) error {
	n, err := a.media.EmptyTrash(c.UserContext())
	if err != nil {
		return a.mediaRedirect(c, "", "", mediaErrMsg(err))
	}
	return a.mediaRedirect(c, "", fmt.Sprintf("%d berkas dihapus permanen.", n), "")
}

func (a *App) mediaRedirect(c *fiber.Ctx, folderID, flash, errMsg string) error {
	u := "/adm/media"
	q := url.Values{}
	if folderID != "" {
		q.Set("folder", folderID)
	}
	if flash != "" {
		q.Set("ok", flash)
	}
	if errMsg != "" {
		q.Set("err", errMsg)
	}
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return c.Redirect(u, fiber.StatusSeeOther)
}

func (a *App) mediaError(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc, csrf string, err error) error {
	return renderHTML(c, web.MediaPage(sess, groups, can, nil, nil, "", "", "", mediaErrMsg(err), csrf, false, 1, 0, 50))
}

func mediaErrMsg(err error) string {
	switch {
	case errors.Is(err, service.ErrMediaTooLarge):
		return "Ukuran berkas melebihi batas."
	case errors.Is(err, service.ErrMediaType):
		return "Tipe berkas tidak diizinkan."
	case errors.Is(err, service.ErrFolderNotEmpty):
		return "Folder masih berisi berkas."
	case errors.Is(err, service.ErrValidation):
		return strings.TrimPrefix(err.Error(), service.ErrValidation.Error()+": ")
	case errors.Is(err, service.ErrNotFound):
		return "Data tidak ditemukan."
	}
	return "Terjadi kesalahan: " + err.Error()
}

// buildMediaFolderTree menyusun folder datar menjadi tree berurutan.
func buildMediaFolderTree(folders []service.MediaFolder) []web.MediaFolderNode {
	children := make(map[string][]service.MediaFolder, len(folders))
	for _, f := range folders {
		children[f.ParentID] = append(children[f.ParentID], f)
	}
	var out []web.MediaFolderNode
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, f := range children[parent] {
			out = append(out, web.MediaFolderNode{ID: f.ID.String(), Name: f.Name, ParentID: f.ParentID, Depth: depth})
			walk(f.ID.String(), depth+1)
		}
	}
	walk("", 0)
	return out
}

// humanSize memformat ukuran byte menjadi string ringkas.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

// sniffMime menebak MIME dari 512 byte pertama.
func sniffMime(r io.Reader) string {
	buf := make([]byte, 512)
	n, err := r.Read(buf)
	if err != nil && n == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(buf[:n])
}

// collectFormIDs mengumpulkan semua nilai field bernama key dari form.
func collectFormIDs(c *fiber.Ctx, key string) []uuid.UUID {
	var out []uuid.UUID
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		if string(k) != key {
			return
		}
		if id, err := uuid.Parse(string(v)); err == nil {
			out = append(out, id)
		}
	})
	return out
}

// handlePesertaMedia menyajikan media soal untuk peserta yang sedang login ujian.
func (a *App) handlePesertaMedia(c *fiber.Ctx) error {
	if _, ok := a.pesertaFromCookie(c); !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "silakan login")
	}
	return a.handleMediaFile(c)
}

// mediaJSON adalah ringkasan media untuk pemilih media di editor soal.
type mediaJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

func toMediaJSON(id, name, mime, kind string) mediaJSON {
	return mediaJSON{ID: id, Name: name, Mime: mime, Kind: kind, URL: "/adm/media/" + id + "/file"}
}

// handleMediaUploadJSON mengunggah satu berkas dari editor soal dan
// mengembalikan JSON {ok, media} alih-alih redirect.
func (a *App) handleMediaUploadJSON(c *fiber.Ctx) error {
	fail := func(msg string) error {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": msg})
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return fail("Berkas belum dipilih.")
	}
	if fh.Size > maxMediaUploadBytes {
		return fail("Ukuran berkas terlalu besar.")
	}
	f, err := fh.Open()
	if err != nil {
		return fail("Berkas tidak dapat dibaca.")
	}
	defer f.Close()
	mime := fh.Header.Get("Content-Type")
	if mime == "" || mime == "application/octet-stream" {
		mime = sniffMime(f)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return fail("Berkas tidak dapat dibaca.")
		}
	}
	if kind := c.FormValue("kind"); kind != "" && !strings.HasPrefix(mime, kind+"/") {
		if kind == "audio" {
			return fail("Berkas harus berupa audio.")
		}
		return fail("Berkas harus berupa gambar.")
	}
	uid, err := uuid.Parse(currentUserID(c))
	if err != nil {
		uid = uuid.Nil
	}
	id, err := a.media.Upload(c.UserContext(), c.FormValue("folder_id"), fh.Filename, mime, f, fh.Size, uid)
	if err != nil {
		return fail(mediaErrMsg(err))
	}
	m, err := a.media.Get(c.UserContext(), id)
	if err != nil {
		return fail(mediaErrMsg(err))
	}
	return c.JSON(fiber.Map{"ok": true, "media": toMediaJSON(m.ID.String(), m.Name, m.Mime, m.Kind)})
}

// handleMediaPickJSON mendaftar media aktif untuk dialog pemilih (filter kind & q).
func (a *App) handleMediaPickJSON(c *fiber.Ctx) error {
	f := false
	page := 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	items, total, err := a.media.List(c.UserContext(), service.MediaFilter{Q: c.Query("q"), Trashed: &f, Page: page, PerPage: 60})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": mediaErrMsg(err)})
	}
	kind := c.Query("kind")
	out := make([]mediaJSON, 0, len(items))
	for _, m := range items {
		if kind != "" && m.Kind != kind {
			continue
		}
		out = append(out, toMediaJSON(m.ID.String(), m.Name, m.Mime, m.Kind))
	}
	return c.JSON(fiber.Map{"ok": true, "items": out, "total": total, "page": page})
}
