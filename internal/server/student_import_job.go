package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/http/authmw"
	"nalar/internal/importer"
	"nalar/internal/paths"
)

// Import peserta tiga langkah: cek berkas (token), mulai (job di background),
// progres (SSE). Status job disimpan di Redis agar bisa dibaca node mana pun.
const (
	impFileTTL   = 30 * time.Minute
	impJobTTL    = 2 * time.Hour
	impMaxErrors = 500
)

type importJob struct {
	Status  string           `json:"status"` // jalan | selesai | gagal
	Total   int              `json:"total"`
	Done    int              `json:"done"`
	Created int              `json:"created"`
	Failed  int              `json:"failed"`
	Errors  []importer.Issue `json:"errors"`
	Message string           `json:"message,omitempty"`
	// Passwords adalah jumlah password yang dibuat sistem (kolom Password
	// kosong). PasswordURL mengunduh daftarnya sekali sebagai xlsx.
	Passwords   int        `json:"passwords,omitempty"`
	PasswordURL string     `json:"password_url,omitempty"`
	Started     time.Time  `json:"started"`
	Ended       *time.Time `json:"ended,omitempty"`
}

func impKey(c *fiber.Ctx, kind, token string) string {
	sess, _ := authmw.SessionFrom(c)
	return "imp:peserta:" + kind + ":" + sess.UserID + ":" + token
}

func newImportToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func readUpload(c *fiber.Ctx) ([]byte, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, fmt.Errorf("berkas wajib diunggah")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("berkas tidak dapat dibaca")
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, 10<<20))
}

// handleStudentImportCheck memeriksa berkas tanpa menyimpan peserta.
func (a *App) handleStudentImportCheck(c *fiber.Ctx) error {
	data, err := readUpload(c)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas wajib diunggah")
	}
	rep, err := importer.NewStudentImporter(a.students).Check(c.UserContext(), data, studentImportColumns)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "IMPORT", "Berkas bukan Excel .xlsx yang valid")
	}
	token := ""
	if len(rep.Issues) == 0 && rep.Valid > 0 {
		token = newImportToken()
		if err := a.rdb.Set(c.UserContext(), impKey(c, "file", token), data, impFileTTL).Err(); err != nil {
			return err
		}
	}
	return apiOK(c, fiber.Map{"token": token, "report": rep})
}

// handleStudentImportStart menjalankan import dari berkas yang sudah dicek.
func (a *App) handleStudentImportStart(c *fiber.Ctx) error {
	token := c.FormValue("token")
	if token == "" {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Token import kosong")
	}
	data, err := a.rdb.GetDel(c.UserContext(), impKey(c, "file", token)).Bytes()
	if err != nil {
		return apiErr(c, fiber.StatusGone, "EXPIRED", "Berkas kedaluwarsa, unggah ulang")
	}
	imp := importer.NewStudentImporter(a.students)
	rep, err := imp.Check(c.UserContext(), data, studentImportColumns)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "IMPORT", "Berkas tidak valid")
	}
	if len(rep.Issues) > 0 {
		return apiErr(c, fiber.StatusConflict, "CHANGED", "Data berubah sejak dicek, periksa ulang berkas")
	}

	jobKey := impKey(c, "job", token)
	job := &importJob{Status: "jalan", Total: rep.Valid, Started: time.Now()}
	a.saveImportJob(c.UserContext(), jobKey, job)

	sess, _ := authmw.SessionFrom(c)
	ip, ua := c.IP(), c.Get(fiber.HeaderUserAgent)
	pw := pwStash{key: impKey(c, "pw", token), url: paths.Admin + "/peserta/import/password?job=" + token}
	go a.runStudentImport(imp, rep, jobKey, job, pw, sess.UserID, sess.Username, ip, ua)
	return apiOK(c, fiber.Map{"job": token, "total": rep.Valid})
}

// pwStash adalah tempat daftar password hasil import disimpan di Redis dan
// alamat unduhnya.
type pwStash struct{ key, url string }

func (a *App) runStudentImport(imp *importer.StudentImporter, rep *importer.CheckReport, key string, job *importJob, pw pwStash, uid, uname, ip, ua string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	last := time.Time{}
	_, creds, err := imp.ImportRows(ctx, rep.Rows(), func(done, created int, fail *importer.Issue) {
		job.Done, job.Created = done, created
		if fail != nil {
			job.Failed++
			if len(job.Errors) < impMaxErrors {
				job.Errors = append(job.Errors, *fail)
			}
		}
		if time.Since(last) > 150*time.Millisecond || fail != nil {
			a.saveImportJob(ctx, key, job)
			last = time.Now()
		}
	})
	if len(creds) > 0 {
		if serr := a.stashCredentials(context.Background(), pw.key, creds); serr != nil {
			a.log.Error("simpan daftar password import gagal", "err", serr)
		} else {
			job.Passwords, job.PasswordURL = len(creds), pw.url
		}
	}
	now := time.Now()
	job.Ended, job.Status = &now, "selesai"
	if err != nil {
		job.Status, job.Message = "gagal", "Import terhenti: "+err.Error()
		a.log.Error("impor peserta gagal", "err", err)
	}
	a.saveImportJob(context.Background(), key, job)

	var u pgtype.UUID
	if id, err := uuid.Parse(uid); err == nil {
		u = pgtype.UUID{Bytes: id, Valid: true}
	}
	detail, _ := json.Marshal(map[string]any{"created": job.Created, "errors": job.Failed, "total": job.Total})
	_ = gen.New(a.pool).InsertAuditLog(context.Background(), gen.InsertAuditLogParams{
		UserID: u, Username: uname, Action: "peserta.import", Entity: "users",
		Detail: detail, Ip: ip, UserAgent: ua,
	})
}

func (a *App) saveImportJob(ctx context.Context, key string, job *importJob) {
	b, _ := json.Marshal(job)
	if err := a.rdb.Set(ctx, key, b, impJobTTL).Err(); err != nil {
		a.log.Error("simpan status import gagal", "err", err)
	}
}

// handleStudentImportProgress mengalirkan status job lewat Server-Sent Events.
// Stream ditutup tiap ~20 dtk (di bawah WriteTimeout); EventSource menyambung ulang sendiri.
func (a *App) handleStudentImportProgress(c *fiber.Ctx) error {
	key := impKey(c, "job", c.Query("job"))
	if n, _ := a.rdb.Exists(c.UserContext(), key).Result(); n == 0 {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Job import tidak ditemukan")
	}
	c.Set(fiber.HeaderContentType, "text/event-stream")
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set("X-Accel-Buffering", "no")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		ctx := context.Background()
		deadline := time.Now().Add(20 * time.Second)
		prev, idle := "", 0
		_, _ = fmt.Fprint(w, "retry: 1000\n\n")
		for time.Now().Before(deadline) {
			raw, err := a.rdb.Get(ctx, key).Result()
			if err != nil {
				_, _ = fmt.Fprint(w, "event: gone\ndata: {}\n\n")
				_ = w.Flush()
				return
			}
			if raw != prev {
				var j importJob
				_ = json.Unmarshal([]byte(raw), &j)
				ev := "progress"
				if j.Status != "jalan" {
					ev = "done"
				}
				_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, raw)
				if err := w.Flush(); err != nil || ev == "done" {
					return
				}
				prev = raw
				idle = 0
			} else if idle++; idle%20 == 0 {
				_, _ = fmt.Fprint(w, ": ping\n\n")
				if err := w.Flush(); err != nil {
					return
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
	})
	return nil
}
