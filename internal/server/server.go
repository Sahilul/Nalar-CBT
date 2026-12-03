// Package server merangkai dependency dan menjalankan server HTTP.
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"nalar/internal/paths"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"nalar/internal/auth"
	"nalar/internal/config"
	"nalar/internal/db"
	"nalar/internal/db/gen"
	"nalar/internal/exam"
	"nalar/internal/http/authmw"
	"nalar/internal/http/middleware"
	"nalar/internal/metrics"
	"nalar/internal/monitor"
	"nalar/internal/service"
	"nalar/internal/storage"
	"nalar/internal/web"
)

// App membungkus dependency runtime.
type App struct {
	// setupDone bernilai true setelah ada pengguna; halaman setup awal tidak
	// perlu dicek lagi (lihat needsSetup).
	setupDone atomic.Bool
	cfg       config.Config
	log       *slog.Logger
	pool      *pgxpool.Pool
	replica   *pgxpool.Pool
	rdb       *redis.Client
	met       *metrics.Metrics
	auth      *service.AuthService
	users     *service.UserService
	perms     *service.PermissionService
	audits    *service.AuditService
	master    *service.MasterService
	students  *service.StudentService
	banks     *service.BankService
	questions *service.QuestionService
	supports  *service.SupportService
	media     *service.MediaService
	events    *service.EventService
	tokens    *service.TokenService
	exams     *service.ExamService
	examStore *exam.Store
	loginGate *exam.LoginGate
	// pesertaLimiter membatasi tebakan password per nomor ujian (bukan per IP:
	// satu lab sekolah umumnya berbagi satu IP NAT).
	pesertaLimiter *auth.LoginLimiter
	monitors       *service.MonitorService
	devices        *service.DeviceService
	corrections    *service.CorrectionService
	results        *service.ResultService
	ledgers        *service.LedgerService
	statistics     *service.StatisticService
	backups        *service.BackupService
	sysbackups     *service.SystemBackupService
	purges         *service.PurgeService
	settings       *service.SettingService
	hub            *monitor.Hub
	store          storage.Storage
	fiber          *fiber.App
}

// New membuat App lengkap dengan koneksi DB dan Redis.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	// Dev: baca aset dari disk agar edit JS/CSS langsung terlihat tanpa rebuild.
	if !cfg.IsProduction() && web.UseDiskStatic("internal/web/static") {
		log.Info("aset statis dibaca dari disk (dev)")
	}
	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:            cfg.Postgres.URL,
		MaxConns:       cfg.Postgres.MaxConns,
		MinConns:       cfg.Postgres.MinConns,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, err
	}

	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	if err := ensureAdmin(ctx, pool, cfg.Admin, log); err != nil {
		pool.Close()
		return nil, err
	}

	// Pool replika dipakai untuk query laporan/hasil (F6S.2). Bila
	// DATABASE_REPLICA_URL kosong, laporan memakai pool utama.
	var replica *pgxpool.Pool
	if cfg.Postgres.ReplicaURL != "" {
		replica, err = db.NewPool(ctx, db.PoolConfig{
			URL:            cfg.Postgres.ReplicaURL,
			MaxConns:       cfg.Postgres.MaxConns,
			MinConns:       cfg.Postgres.MinConns,
			ConnectTimeout: 5 * time.Second,
		})
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("koneksi replika: %w", err)
		}
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		pool.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	met := metrics.New()

	sessStore := auth.NewSessionStore(rdb, 12*time.Hour)
	// Login admin: 15 kali salah per 15 menit per (username, IP).
	limiter := auth.NewLoginLimiter(rdb, 15, 15*time.Minute)
	authSvc := service.NewAuthService(pool, sessStore, limiter)
	userSvc := service.NewUserService(pool)
	permSvc := service.NewPermissionService(pool)
	auditSvc := service.NewAuditService(pool)
	masterSvc := service.NewMasterService(pool)
	studentSvc := service.NewStudentService(pool)
	bankSvc := service.NewBankService(pool)
	questionSvc := service.NewQuestionService(pool)
	supportSvc := service.NewSupportService(pool)
	store, err := newStorage(ctx, cfg)
	if err != nil {
		pool.Close()
		_ = rdb.Close()
		return nil, err
	}

	app := &App{cfg: cfg, log: log, pool: pool, replica: replica, rdb: rdb, met: met, auth: authSvc, users: userSvc, perms: permSvc, audits: auditSvc, master: masterSvc, students: studentSvc, banks: bankSvc, questions: questionSvc, supports: supportSvc, media: service.NewMediaService(pool, store), events: service.NewEventService(pool), store: store}
	app.examStore = exam.NewStore(rdb)
	app.loginGate = exam.NewLoginGate(rdb, 2000, time.Second)
	app.pesertaLimiter = auth.NewLoginLimiter(rdb, 10, 5*time.Minute)
	app.exams = service.NewExamService(pool, app.examStore)
	app.monitors = service.NewMonitorService(gen.New(pool))
	// Setiap perubahan status peserta langsung dikirim ke Monitor.
	app.exams.SetNotifier(app.publishAttemptRow)
	app.devices = service.NewDeviceService(gen.New(pool))
	app.corrections = service.NewCorrectionService(gen.New(pool))
	app.results = service.NewResultService(gen.New(readPool(pool, replica)))
	app.ledgers = service.NewLedgerService(gen.New(readPool(pool, replica)))
	app.statistics = service.NewStatisticService(gen.New(readPool(pool, replica)))
	app.backups = service.NewBackupService(pool, store)
	app.sysbackups = service.NewSystemBackupService(pool, store)
	app.purges = service.NewPurgeService(pool)
	app.settings = service.NewSettingService(gen.New(pool))
	app.tokens = service.NewTokenService(pool, func(ctx context.Context) int {
		v, err := app.settings.Get(ctx, "security.token_interval_min")
		if err != nil || strings.TrimSpace(v) == "" {
			return 15
		}
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	})
	app.hub = monitor.NewHub()
	app.hub.SetPublisher(redisPublisher{rdb: rdb})
	app.startMonitorFanout(ctx)
	app.fiber = app.buildFiber()
	return app, nil
}

func (a *App) buildFiber() *fiber.App {
	f := fiber.New(fiber.Config{
		AppName:               "nalar",
		DisableStartupMessage: true,
		ReadTimeout:           a.cfg.HTTP.ReadTimeout,
		WriteTimeout:          a.cfg.HTTP.WriteTimeout,
		IdleTimeout:           a.cfg.HTTP.IdleTimeout,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			var fe *fiber.Error
			if errors.As(err, &fe) {
				code = fe.Code
			}
			return a.renderError(c, code, err)
		},
	})

	f.Use(middleware.RequestID())
	f.Use(middleware.Logger())
	f.Use(middleware.Recover())
	f.Use(a.met.Middleware())

	f.Get("/healthz", a.handleHealthz)
	f.Get("/pub/logo", a.handlePublicLogo)
	f.Get("/readyz", a.handleReadyz)
	f.Get("/metrics", a.metricsGuard(), a.met.Handler())

	f.Get("/static/*", func(c *fiber.Ctx) error {
		name := strings.TrimPrefix(c.Params("*"), "/")
		if name == "" || strings.Contains(name, "..") {
			return fiber.ErrNotFound
		}
		data, err := fs.ReadFile(web.StaticFS(), name)
		if err != nil {
			return fiber.ErrNotFound
		}
		c.Set(fiber.HeaderContentType, contentTypeFor(name))
		if web.DiskStatic() {
			c.Set(fiber.HeaderCacheControl, "no-store")
		} else {
			c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
		}
		return c.Send(data)
	})

	f.Get("/", func(c *fiber.Ctx) error {
		if a.needsSetup(c.UserContext()) {
			return c.Redirect(setupPath, fiber.StatusFound)
		}
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return renderHTML(c, web.ExamApp())
	})

	a.registerSetupRoutes(f)
	a.registerAuthRoutes(f)
	a.registerPesertaRoutes(f)

	// Area admin: wajib login, izin dimuat per request.
	admin := f.Group(paths.Admin, authmw.RequireAuth(a.auth.SessionStore()), authmw.CSRF(), a.loadPermissions)
	a.registerAdminRoutes(admin)
	a.registerUserRoutes(admin)
	a.registerHakAksesRoutes(admin)
	a.registerProfileRoutes(admin)
	a.registerAuditRoutes(admin)
	a.registerMasterRoutes(admin)
	a.registerSessionRoutes(admin)
	a.registerStudentRoutes(admin)
	a.registerPhotoRoutes(admin)
	a.registerGroupRoutes(admin)
	a.registerMasterExcelRoutes(admin)
	a.registerBankRoutes(admin)
	a.registerImportRoutes(admin)
	a.registerEventRoutes(admin)
	a.registerScheduleRoutes(admin)
	a.registerQuestionRoutes(admin)
	a.registerSupportRoutes(admin)
	a.registerMediaRoutes(admin)
	a.registerStyleguideRoutes(admin)
	a.registerMonitorRoutes(admin)
	a.registerDeviceRoutes(admin)
	a.registerQRRoutes(admin)
	a.registerCorrectionRoutes(admin)
	a.registerResultRoutes(admin)
	a.registerLedgerRoutes(admin)
	a.registerExportRoutes(admin)
	a.registerResultPrintRoutes(admin)
	a.registerSummaryRoutes(admin)
	a.registerBackupRoutes(admin)
	a.registerSystemBackupRoutes(admin)
	a.registerPurgeRoutes(admin)
	a.registerSettingRoutes(admin)

	// Gambar di soal lama ditulis dengan alamat /adm/media/...; alamat admin
	// sekarang paths.Admin. Hanya alamat berkas media yang diteruskan.
	f.Get("/adm/media/:id/file", func(c *fiber.Ctx) error {
		return c.Redirect(paths.Admin+"/media/"+url.PathEscape(c.Params("id"))+"/file", fiber.StatusMovedPermanently)
	})

	// Alamat lain yang tidak dikenal dibuka di browser: arahkan ke login
	// peserta. Login admin hanya lewat authmw.LoginPath.
	f.Use(func(c *fiber.Ctx) error {
		if isUnknownPageVisit(c) {
			return c.Redirect("/", fiber.StatusFound)
		}
		return fiber.ErrNotFound
	})
	return f
}

// isUnknownPageVisit: GET/HEAD halaman oleh browser di luar /api, area admin, dan
// /static. Area admin tetap memakai halaman 404 agar admin tahu alamatnya salah.
func isUnknownPageVisit(c *fiber.Ctx) bool {
	if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
		return false
	}
	p := c.Path()
	for _, pre := range []string{"/api/", paths.Admin, "/static/"} {
		if strings.HasPrefix(p, pre) {
			return false
		}
	}
	return !strings.Contains(c.Get(fiber.HeaderAccept), fiber.MIMEApplicationJSON)
}

// readPool mengembalikan pool replika bila tersedia, selain itu pool utama.
// Dipakai service laporan/hasil yang hanya membaca (F6S.2).
func readPool(primary, replica *pgxpool.Pool) *pgxpool.Pool {
	if replica != nil {
		return replica
	}
	return primary
}

// loadPermissions memuat izin role sesi ke context request.
func (a *App) loadPermissions(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	perms, err := a.auth.Permissions(c.UserContext(), sess.RoleCode)
	if err != nil {
		a.log.Error("muat izin gagal", "err", err, "role", sess.RoleCode)
		return err
	}
	authmw.WithPerms(c, perms)
	return c.Next()
}

func contentTypeFor(name string) string {
	switch {
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	case strings.HasSuffix(name, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(name, ".woff"):
		return "font/woff"
	case strings.HasSuffix(name, ".ttf"):
		return "font/ttf"
	default:
		return fiber.MIMEOctetStream
	}
}

// Handler mengembalikan handler Fiber (untuk test).
func (a *App) Handler() *fiber.App { return a.fiber }

// Run menjalankan server sampai ctx dibatalkan, lalu graceful shutdown.
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		if err := a.fiber.Listen(a.cfg.HTTP.Addr()); err != nil {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := a.fiber.ShutdownWithContext(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	a.log.Info("server berhenti")
	return nil
}

// Close menutup semua koneksi.
func (a *App) Close() {
	if a.pool != nil {
		a.pool.Close()
	}
	if a.replica != nil {
		a.replica.Close()
	}
	if a.rdb != nil {
		_ = a.rdb.Close()
	}
}

func (a *App) handleHealthz(c *fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
	defer cancel()

	status := fiber.Map{"status": "ok", "checks": fiber.Map{}}
	checks := status["checks"].(fiber.Map)
	code := fiber.StatusOK

	if err := a.pool.Ping(ctx); err != nil {
		checks["postgres"] = "error"
		code = fiber.StatusServiceUnavailable
	} else {
		checks["postgres"] = "ok"
	}

	if err := a.rdb.Ping(ctx).Err(); err != nil {
		checks["redis"] = "error"
		code = fiber.StatusServiceUnavailable
	} else {
		checks["redis"] = "ok"
	}

	if code != fiber.StatusOK {
		status["status"] = "degraded"
	}
	return c.Status(code).JSON(status)
}

func (a *App) handleReadyz(c *fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
	defer cancel()
	if err := a.pool.Ping(ctx); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "not ready"})
	}
	return c.JSON(fiber.Map{"status": "ready"})
}

// renderError menulis galat sebagai JSON untuk API, atau halaman HTML untuk browser.
func (a *App) renderError(c *fiber.Ctx, code int, err error) error {
	path := c.Path()
	if strings.HasPrefix(path, "/api/") || strings.Contains(c.Get(fiber.HeaderAccept), fiber.MIMEApplicationJSON) {
		return c.Status(code).JSON(fiber.Map{"error": http.StatusText(code)})
	}
	title, msg := "Terjadi kesalahan", "Silakan coba lagi beberapa saat lagi."
	switch code {
	case fiber.StatusNotFound:
		title, msg = "Halaman tidak ditemukan", "Halaman atau data yang dicari tidak ada, mungkin sudah dihapus atau alamatnya salah."
	case fiber.StatusForbidden:
		title, msg = "Akses ditolak", "Kamu tidak memiliki izin untuk membuka halaman ini."
	case fiber.StatusUnauthorized:
		title, msg = "Belum masuk", "Silakan masuk terlebih dahulu."
	case fiber.StatusBadRequest:
		title, msg = "Permintaan tidak valid", "Data yang dikirim tidak dapat diproses."
	case fiber.StatusMethodNotAllowed:
		title, msg = "Metode tidak diizinkan", "Aksi ini tidak tersedia untuk alamat tersebut."
	}
	// Pesan khusus dari handler (mis. "bank soal tidak ditemukan") lebih informatif,
	// kecuali untuk 5xx dan pesan bawaan Fiber.
	var fe *fiber.Error
	if code < 500 && errors.As(err, &fe) && fe.Message != "" && fe.Message != http.StatusText(code) && !strings.HasPrefix(fe.Message, "Cannot ") {
		msg = strings.ToUpper(fe.Message[:1]) + fe.Message[1:] + "."
	}
	home := "/"
	if strings.HasPrefix(path, paths.Admin) {
		home = paths.Admin + "/"
	}
	c.Status(code)
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return web.ErrorPage(code, title, msg, home).Render(c.UserContext(), c.Response().BodyWriter())
}

// newStorage membuka penyimpanan file sesuai STORAGE_DRIVER: folder lokal
// (satu server, tanpa MinIO) atau S3/MinIO.
func newStorage(ctx context.Context, cfg config.Config) (storage.Storage, error) {
	if cfg.Storage.Driver == "local" {
		return storage.NewLocal(cfg.Storage.Dir)
	}
	return storage.NewS3(ctx, storage.S3Config{
		Endpoint:  cfg.S3.Endpoint,
		AccessKey: cfg.S3.AccessKey,
		SecretKey: cfg.S3.SecretKey,
		Bucket:    cfg.S3.Bucket,
		UseSSL:    cfg.S3.UseSSL,
		Region:    cfg.S3.Region,
	})
}
