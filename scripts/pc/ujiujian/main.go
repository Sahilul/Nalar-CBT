// Command ujiujian menjalankan ujian simulasi terhadap Nalar CBT yang sudah
// dipasang installer di PC Windows ini: setup awal, ujian dengan gangguan di
// tengah jalan, lalu pemeriksaan nilai tiap siswa di database.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"nalar/internal/auth"
)

const (
	jumlahSoal  = 20
	sandiSiswa  = "ujian123"
	namaSekolah = "SMP Uji Coba"
)

type uji struct {
	situs string
	db    string
	siswa int
}

func main() {
	data := flag.String("data", filepath.Join(os.Getenv("ProgramData"), "Nalar CBT"), "folder data Nalar")
	siswa := flag.Int("siswa", 40, "jumlah siswa")
	flag.Parse()
	u, err := buka(*data, *siswa)
	if err == nil {
		switch flag.Arg(0) {
		case "setup":
			err = u.setup()
		case "ujian":
			err = u.ujian()
		case "periksa":
			err = u.periksa(context.Background())
		default:
			err = errors.New("pilihan: setup, ujian, periksa")
		}
	}
	if err != nil {
		fmt.Println("GAGAL:", err)
		os.Exit(1)
	}
}

func buka(data string, siswa int) (*uji, error) {
	b, err := os.ReadFile(filepath.Join(data, "pengaturan.json")) //nolint:gosec // alat uji
	if err != nil {
		return nil, err
	}
	var p struct {
		Port   int    `json:"port"`
		PortDB int    `json:"port_db"`
		Sandi  string `json:"sandi_db"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &uji{
		situs: fmt.Sprintf("http://127.0.0.1:%d", p.Port),
		db:    fmt.Sprintf("postgres://nalar:%s@127.0.0.1:%d/nalar?sslmode=disable", p.Sandi, p.PortDB),
		siswa: siswa,
	}, nil
}

func klien() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 15 * time.Second}
}

func minta(c *http.Client, metode, alamat, jenis string, badan io.Reader) (int, string, error) {
	req, err := http.NewRequestWithContext(context.Background(), metode, alamat, badan)
	if err != nil {
		return 0, "", err
	}
	if jenis != "" {
		req.Header.Set("Content-Type", jenis)
	}
	res, err := c.Do(req) //nolint:gosec // server di PC ini sendiri
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, string(b), err
}

var (
	polaCSRF   = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)
	polaAlamat = regexp.MustCompile(`https?://[0-9A-Za-z.:\-]+/`)
)

// setup mengisi halaman setup awal lewat localhost, lalu memastikan alamat
// untuk siswa memakai IP jaringan.
func (u *uji) setup() error {
	c := klien()
	kode, html, err := minta(c, http.MethodGet, u.situs+"/", "", nil)
	if err != nil {
		return err
	}
	m := polaCSRF.FindStringSubmatch(html)
	if m == nil {
		return fmt.Errorf("halaman setup tidak terbuka (kode %d)", kode)
	}
	kode, html, err = minta(c, http.MethodPost, u.situs+"/setup", "application/x-www-form-urlencoded", strings.NewReader(url.Values{
		"_csrf": {m[1]}, "school_name": {namaSekolah}, "school_city": {"Bandung"},
		"admin_name": {"Admin Uji"}, "username": {"penguji"}, "password": {"rahasia-uji-1"}, "password_confirm": {"rahasia-uji-1"},
	}.Encode()))
	if err != nil {
		return err
	}
	if kode != http.StatusOK || !strings.Contains(html, "/dapur") {
		return fmt.Errorf("setup awal ditolak (kode %d)", kode)
	}
	for _, a := range polaAlamat.FindAllString(html, -1) {
		h, err := url.Parse(a)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(h.Hostname()); ip != nil && !ip.IsLoopback() {
			fmt.Println("setup awal selesai, alamat untuk siswa", a)
			return nil
		}
	}
	return errors.New("halaman selesai setup tidak menampilkan alamat jaringan untuk siswa")
}

func (u *uji) isiData(ctx context.Context) (jadwal string, err error) {
	c, err := pgx.Connect(ctx, u.db)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close(ctx) }()
	hash, err := auth.HashPassword(sandiSiswa)
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		var mapel, bank, acara, sesi, grup string
		langkah := []struct {
			ke  *string
			sql string
			arg []any
		}{
			{&mapel, `INSERT INTO subjects (code, name) VALUES ('UJI-PC', 'Uji PC') RETURNING id`, nil},
			{&bank, `INSERT INTO question_banks (code, name, subject_id, author_id)
				VALUES ('UJI-PC', 'Bank uji PC', (SELECT id FROM subjects WHERE code = 'UJI-PC'), (SELECT id FROM users ORDER BY created_at LIMIT 1)) RETURNING id`, nil},
			{&acara, `INSERT INTO events (code, name, starts_on, ends_on, is_active)
				VALUES ('UJI-PC', 'Uji PC', CURRENT_DATE - 1, CURRENT_DATE + 2, true) RETURNING id`, nil},
			{&sesi, `INSERT INTO exam_sessions (code, name, position) VALUES ('UJI', 'Sesi uji', 99) RETURNING id`, nil},
			{&grup, `INSERT INTO groups (name) VALUES ('Uji PC') RETURNING id`, nil},
			{&jadwal, `INSERT INTO exam_schedules (event_id, exam_date, start_time, open_session_id, name, duration_min, min_submit_min, use_token, show_result)
				SELECT e.id, CURRENT_DATE, '00:01', s.id, 'Uji PC', 120, 0, false, true
				FROM events e, exam_sessions s WHERE e.code = 'UJI-PC' AND s.code = 'UJI' RETURNING id`, nil},
		}
		for _, l := range langkah {
			if err := tx.QueryRow(ctx, l.sql, l.arg...).Scan(l.ke); err != nil {
				return fmt.Errorf("%.60s: %w", l.sql, err)
			}
		}
		for i := range jumlahSoal {
			if _, err := tx.Exec(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence) VALUES ($1, 1, $2::jsonb, '{"choice":"B"}', $3)`,
				bank, fmt.Sprintf(`{"text":"<p>Soal %d</p>","options":[{"key":"A","text":"satu"},{"key":"B","text":"dua"},{"key":"C","text":"tiga"}]}`, i+1), i+1); err != nil {
				return err
			}
		}
		for i := range u.siswa {
			if _, err := tx.Exec(ctx, `WITH s AS (INSERT INTO students (exam_no, name, password_hash, session_id) VALUES ($1, $2, $3, $4) RETURNING id)
				INSERT INTO group_members (group_id, student_id) SELECT $5, id FROM s`, nomor(i), fmt.Sprintf("Siswa %d", i), hash, sesi, grup); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO exam_schedule_parts (schedule_id, bank_id, position) VALUES ($1, $2, 1)`, jadwal, bank); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO exam_schedule_groups (schedule_id, group_id) VALUES ($1, $2)`, jadwal, grup)
		return err
	})
	return jadwal, err
}

func nomor(i int) string { return fmt.Sprintf("UJI%03d", i) }

// benar adalah jumlah jawaban benar yang dibuat siswa ke-i.
func benar(i int) int { return i % (jumlahSoal + 1) }

type jawaban struct {
	OK     bool   `json:"ok"`
	Code   string `json:"code"`
	Error  string `json:"error"`
	WaitMS int    `json:"wait_ms"`
	Parts  []struct {
		Questions []struct {
			ID string `json:"id"`
		} `json:"questions"`
	} `json:"parts"`
}

// kirim mengulang permintaan sampai server menjawab, seperti halaman ujian di
// HP siswa saat koneksinya putus.
func (u *uji) kirim(c *http.Client, metode, alamat string, badan any, batas time.Time) (jawaban, error) {
	b, err := json.Marshal(badan)
	if err != nil {
		return jawaban{}, err
	}
	akhir := errors.New("waktu habis")
	for ulang := false; time.Now().Before(batas); ulang = true {
		kode, teks, err := minta(c, metode, u.situs+"/api/peserta/"+alamat, "application/json", bytes.NewReader(b))
		var j jawaban
		if err == nil && json.Unmarshal([]byte(teks), &j) == nil && j.OK {
			return j, nil
		}
		switch {
		case err != nil:
			akhir = err
		// Kiriman sebelumnya sudah tersimpan, hanya balasannya yang hilang.
		case ulang && j.Code == "STALE":
			return j, nil
		case j.Code == "QUEUED":
			time.Sleep(time.Duration(max(j.WaitMS, 200)) * time.Millisecond)
			continue
		case kode < 500:
			return j, fmt.Errorf("%s: %d %s %s", alamat, kode, j.Code, j.Error)
		default:
			akhir = fmt.Errorf("%s: %d %s", alamat, kode, j.Error)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return jawaban{}, akhir
}

func (u *uji) ujian() error {
	ctx := context.Background()
	jadwal, err := u.isiData(ctx)
	if err != nil {
		return fmt.Errorf("isi data uji: %w", err)
	}
	batas := time.Now().Add(6 * time.Minute)
	var terkirim atomic.Int64
	total := int64(u.siswa * jumlahSoal)
	galat := make(chan error, u.siswa)
	var wg sync.WaitGroup
	for i := range u.siswa {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := u.kerjakan(i, jadwal, batas, &terkirim); err != nil {
				galat <- fmt.Errorf("%s: %w", nomor(i), err)
			}
		}()
	}
	usai := make(chan struct{})
	go func() { wg.Wait(); close(usai) }()

	// Hanya Redis, lalu semua proses sekaligus, lalu hanya database.
	for _, g := range []struct {
		pada   int64
		proses []string
	}{
		{total / 4, []string{"redis-server.exe"}},
		{total / 2, []string{"nalar-pc.exe", "redis-server.exe", "postgres.exe", "pg_ctl.exe"}},
		{total * 3 / 4, []string{"postgres.exe"}},
	} {
		for terkirim.Load() < g.pada {
			select {
			case <-usai:
				return errors.Join(errors.New("ujian berakhir sebelum gangguan"), kumpul(galat))
			case <-time.After(20 * time.Millisecond):
			}
		}
		args := []string{"/F"}
		for _, p := range g.proses {
			args = append(args, "/IM", p)
		}
		out, err := exec.Command("taskkill", args...).CombinedOutput() //nolint:gosec // alat uji
		fmt.Printf("dimatikan paksa setelah %d jawaban: %s (%v)\n", terkirim.Load(), strings.Join(g.proses, ", "), err)
		if err != nil {
			fmt.Println(strings.TrimSpace(string(out)))
		}
	}
	<-usai
	if err := kumpul(galat); err != nil {
		return err
	}
	fmt.Printf("%d siswa selesai, %d jawaban dikonfirmasi server\n", u.siswa, terkirim.Load())
	return u.periksa(ctx)
}

func kumpul(ch chan error) error {
	var semua []error
	for {
		select {
		case e := <-ch:
			if len(semua) < 5 {
				semua = append(semua, e)
			}
		default:
			return errors.Join(semua...)
		}
	}
}

func (u *uji) kerjakan(i int, jadwal string, batas time.Time, terkirim *atomic.Int64) error {
	c := klien()
	if _, err := u.kirim(c, http.MethodPost, "login", map[string]string{"exam_no": nomor(i), "password": sandiSiswa}, batas); err != nil {
		return err
	}
	if _, err := u.kirim(c, http.MethodPost, "mulai", map[string]string{"schedule_id": jadwal}, batas); err != nil {
		return err
	}
	paket, err := u.kirim(c, http.MethodGet, "soal", nil, batas)
	if err != nil {
		return err
	}
	n := 0
	for _, p := range paket.Parts {
		for _, q := range p.Questions {
			pilih := "A"
			if n < benar(i) {
				pilih = "B"
			}
			if _, err := u.kirim(c, http.MethodPost, "jawab", map[string]any{
				"question_id": q.ID, "answer": map[string]string{"choice": pilih}, "version": time.Now().UnixMilli(), "try_no": 1,
			}, batas); err != nil {
				return err
			}
			n++
			terkirim.Add(1)
			time.Sleep(400 * time.Millisecond)
		}
	}
	if n != jumlahSoal {
		return fmt.Errorf("hanya menerima %d soal", n)
	}
	_, err = u.kirim(c, http.MethodPost, "selesai", map[string]any{}, batas)
	return err
}

// batasPeriksa menunggu jawaban yang tertunda. Bila database mati saat jawaban
// dipindahkan dari Redis, worker baru mencobanya lagi setelah satu menit
// (Autosave.minIdle dan reclaimEvery).
const batasPeriksa = 150 * time.Second

// periksa membandingkan jawaban dan nilai di database dengan yang dikirim.
func (u *uji) periksa(ctx context.Context) error {
	c, err := pgx.Connect(ctx, u.db)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(ctx) }()
	var pesan string
	mulai := time.Now()
	for time.Since(mulai) < batasPeriksa {
		pesan = ""
		rows, err := c.Query(ctx, `SELECT st.exam_no, a.status, COALESCE(a.score, -1)::float8,
				(SELECT count(DISTINCT x.question_id) FROM attempt_answers x WHERE x.attempt_id = a.id)
			FROM exam_attempts a JOIN students st ON st.id = a.student_id
			WHERE st.exam_no LIKE 'UJI%' ORDER BY st.exam_no`)
		if err != nil {
			return err
		}
		n := 0
		for rows.Next() {
			var no, status string
			var nilai float64
			var jml, i int
			if err := rows.Scan(&no, &status, &nilai, &jml); err != nil {
				return err
			}
			if _, err := fmt.Sscanf(no, "UJI%d", &i); err != nil {
				return err
			}
			mau := float64(benar(i)) * 100 / jumlahSoal
			if (jml != jumlahSoal || status != "graded" || nilai < mau-0.01 || nilai > mau+0.01) && pesan == "" {
				pesan = fmt.Sprintf("%s: status %s, %d jawaban, nilai %.2f, seharusnya %d jawaban dan nilai %.2f", no, status, jml, nilai, jumlahSoal, mau)
			}
			n++
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if n != u.siswa && pesan == "" {
			pesan = fmt.Sprintf("hanya ada %d dari %d siswa", n, u.siswa)
		}
		if pesan == "" {
			fmt.Printf("%d siswa diperiksa: semua jawaban ada dan semua nilai tepat, lengkap di database setelah %.0f detik\n", n, time.Since(mulai).Seconds())
			return nil
		}
		time.Sleep(time.Second)
	}
	return errors.New(pesan)
}
