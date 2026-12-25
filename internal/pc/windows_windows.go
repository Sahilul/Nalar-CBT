package pc

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	layananDB    = "NalarDB"
	layananNalar = "NalarCBT"
	aturanApi    = "Nalar CBT"
)

func perintah(ctx context.Context, nama string, args ...string) error {
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", nama), args...) //nolint:gosec // program bawaan Windows
	aturProses(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", nama, err, strings.TrimSpace(string(out)))
	}
	return nil
}

const (
	sidAdmin  = "S-1-5-32-544"
	sidSistem = "S-1-5-18"
)

// izin mengganti izin folder: hanya admin, sistem, dan daftar tambahan.
func izin(ctx context.Context, dir string, tambahan ...string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	args := []string{dir, "/inheritance:r", "/grant:r", "*" + sidAdmin + ":(OI)(CI)F", "*" + sidSistem + ":(OI)(CI)F"}
	for _, t := range tambahan {
		args = append(args, "*"+t)
	}
	return perintah(ctx, "icacls.exe", append(args, "/Q")...)
}

// siapkanFolder membuat folder data. Tiap layanan hanya bisa menulis di folder
// miliknya; pengaturan dan program tidak bisa diubah oleh layanan.
func (f Folder) siapkanFolder(ctx context.Context) error {
	nalar, db := sidLayanan(layananNalar), sidLayanan(layananDB)
	if err := izin(ctx, f.Data, nalar+":(OI)(CI)RX"); err != nil {
		return err
	}
	for _, d := range []string{f.redis(), f.media(), f.cadangan(), f.log()} {
		if err := izin(ctx, d, nalar+":(OI)(CI)M"); err != nil {
			return err
		}
	}
	if f.dbAda() {
		return izin(ctx, f.db(), db+":(OI)(CI)F")
	}
	// initdb melepas hak admin, jadi pengguna yang memasang perlu izin sendiri
	// selama database dibuat.
	u, err := user.Current()
	if err != nil {
		return err
	}
	if err := izin(ctx, f.db(), db+":(OI)(CI)F", u.Uid+":(OI)(CI)F"); err != nil {
		return err
	}
	return izin(ctx, f.db()+"-sandi", u.Uid+":(OI)(CI)F")
}

// kunciFolderDB mencabut izin sementara dari siapkanFolder.
func (f Folder) kunciFolderDB(ctx context.Context) error {
	u, err := user.Current()
	if err != nil {
		return err
	}
	if u.Uid == sidSistem {
		return nil
	}
	return perintah(ctx, "icacls.exe", f.db(), "/remove:g", "*"+u.Uid, "/Q")
}

// izinkanSalinan memberi layanan Nalar izin menulis di folder salinan cadangan.
// Drive FAT tidak mengenal izin, jadi kegagalannya diperiksa dengan menulis.
func izinkanSalinan(ctx context.Context, dir string) error {
	_ = perintah(ctx, "icacls.exe", dir, "/grant", "*"+sidLayanan(layananNalar)+":(OI)(CI)M", "/Q")
	uji := filepath.Join(dir, ".nalar-uji")
	if err := os.WriteFile(uji, []byte("uji"), 0o600); err != nil {
		return err
	}
	return os.Remove(uji)
}

func daftarkan(m *mgr.Mgr, nama, exe string, c mgr.Config, args ...string) error {
	c.StartType = mgr.StartAutomatic
	c.ErrorControl = mgr.ErrorNormal
	c.ServiceStartName = `NT SERVICE\` + nama
	s, err := m.OpenService(nama)
	if err == nil {
		bagian := []string{windows.EscapeArg(exe)}
		for _, a := range args {
			bagian = append(bagian, windows.EscapeArg(a))
		}
		c.ServiceType = windows.SERVICE_WIN32_OWN_PROCESS
		c.BinaryPathName = strings.Join(bagian, " ")
		err = s.UpdateConfig(c)
	} else {
		s, err = m.CreateService(nama, exe, c, args...)
	}
	if err != nil {
		return fmt.Errorf("daftarkan layanan %s: %w", nama, err)
	}
	defer func() { _ = s.Close() }()
	ulang := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	lambat := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 30 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{ulang, ulang, lambat}, 3600); err != nil {
		return err
	}
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}

func (f Folder) pasangLayanan(ctx context.Context) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("buka pengelola layanan Windows: %w", err)
	}
	defer func() { _ = m.Disconnect() }()
	if err := daftarkan(m, layananDB, f.pg("pg_ctl"), mgr.Config{
		DisplayName: "Nalar CBT - Database",
		Description: "Database PostgreSQL milik Nalar CBT.",
	}, "runservice", "-N", layananDB, "-D", f.db(), "-w", "-t", "300"); err != nil {
		return err
	}
	if err := daftarkan(m, layananNalar, f.nalar(), mgr.Config{
		DisplayName:  "Nalar CBT",
		Description:  "Server ujian Nalar CBT untuk jaringan sekolah.",
		Dependencies: []string{layananDB},
	}, "layanan"); err != nil {
		return err
	}
	if err := izinkanMenyalakan(layananDB, sidLayanan(layananNalar)); err != nil {
		return fmt.Errorf("izin menyalakan database: %w", err)
	}
	_ = perintah(ctx, "netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+aturanApi)
	return perintah(ctx, "netsh.exe", "advfirewall", "firewall", "add", "rule", "name="+aturanApi,
		"dir=in", "action=allow", "protocol=TCP", "profile=any", "program="+f.nalar())
}

// izinkanMenyalakan memberi akun izin menyalakan satu layanan, tanpa izin
// mematikan atau mengubahnya.
func izinkanMenyalakan(layanan, akun string) error {
	sid, err := windows.StringToSid(akun)
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(layanan, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	lama, _, err := sd.DACL()
	if err != nil {
		return err
	}
	baru, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.SERVICE_START | windows.SERVICE_QUERY_STATUS,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, lama)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(layanan, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, baru, nil)
}

// nyalakanDB menyalakan layanan database dengan izin dari izinkanMenyalakan.
// mulaiLayanan tidak bisa dipakai di sini karena membutuhkan hak admin.
func nyalakanDB() error {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseServiceHandle(h) }()
	n, err := windows.UTF16PtrFromString(layananDB)
	if err != nil {
		return err
	}
	s, err := windows.OpenService(h, n, windows.SERVICE_START)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	if err := windows.StartService(s, 0, nil); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return nil
}

func (f Folder) copotLayanan(ctx context.Context) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	for _, nama := range []string{layananNalar, layananDB} {
		s, err := m.OpenService(nama)
		if err != nil {
			continue
		}
		err = s.Delete()
		_ = s.Close()
		if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
			return err
		}
	}
	_ = perintah(ctx, "netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+aturanApi)
	return nil
}

func keadaanLayanan(nama string) string {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return KeadaanTanya
	}
	defer func() { _ = windows.CloseServiceHandle(h) }()
	n, err := windows.UTF16PtrFromString(nama)
	if err != nil {
		return KeadaanTanya
	}
	s, err := windows.OpenService(h, n, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return KeadaanKosong
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s, &st); err != nil {
		return KeadaanTanya
	}
	switch st.CurrentState {
	case windows.SERVICE_RUNNING:
		return KeadaanMenyala
	case windows.SERVICE_STOPPED:
		return KeadaanMati
	default:
		return KeadaanBeralih
	}
}

func mulaiLayanan(ctx context.Context, nama string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(nama)
	if err != nil {
		return fmt.Errorf("layanan %s: %w", nama, err)
	}
	defer func() { _ = s.Close() }()
	for {
		st, err := s.Query()
		if err != nil {
			return err
		}
		switch st.State {
		case svc.Running:
			return nil
		case svc.Stopped:
			if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
				return fmt.Errorf("mulai layanan %s: %w", nama, err)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if st, err := s.Query(); err == nil && st.State == svc.Stopped && st.Win32ExitCode != 0 {
			return fmt.Errorf("layanan %s langsung berhenti (kode %d)", nama, st.Win32ExitCode)
		}
	}
}

func hentikanLayanan(ctx context.Context, nama string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(nama)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ctx, batal := context.WithTimeout(ctx, 90*time.Second)
	defer batal()
	for {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == svc.Stopped {
			return nil
		}
		if st.State == svc.Running {
			if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) &&
				!errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
				return fmt.Errorf("hentikan layanan %s: %w", nama, err)
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("layanan %s belum berhenti: %w", nama, ctx.Err())
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// Layanan dijalankan oleh Windows, bukan oleh orang.
func Layanan(f Folder, versi string) error {
	return svc.Run(layananNalar, &pelayan{f: f, versi: versi})
}

type pelayan struct {
	f     Folder
	versi string
}

func (l *pelayan) Execute(_ []string, masuk <-chan svc.ChangeRequest, keluar chan<- svc.Status) (bool, uint32) {
	const terima = svc.AcceptStop | svc.AcceptPreShutdown
	keluar <- svc.Status{State: svc.StartPending}
	ctx, henti := context.WithCancel(context.Background())
	defer henti()
	usai := make(chan error, 1)
	go func() { usai <- Jalankan(ctx, l.f, l.versi, nil) }()
	keluar <- svc.Status{State: svc.Running, Accepts: terima}
	for {
		select {
		case err := <-usai:
			keluar <- svc.Status{State: svc.StopPending}
			if err != nil {
				return true, 1
			}
			return false, 0
		case c := <-masuk:
			switch c.Cmd {
			case svc.Interrogate:
				keluar <- c.CurrentStatus
			case svc.Stop, svc.PreShutdown, svc.Shutdown:
				henti()
				for i := uint32(1); ; i++ {
					keluar <- svc.Status{State: svc.StopPending, CheckPoint: i, WaitHint: 10_000}
					select {
					case <-usai:
						return false, 0
					case <-time.After(3 * time.Second):
					}
				}
			}
		}
	}
}

// DariWindows melaporkan apakah proses ini dijalankan sebagai layanan.
func DariWindows() bool {
	ya, err := svc.IsWindowsService()
	return err == nil && ya
}

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	setExecState     = kernel32.NewProc("SetThreadExecutionState")
	globalMemStatus  = kernel32.NewProc("GlobalMemoryStatusEx")
	esTerus          = uintptr(0x80000000)
	esSistemDipakai  = uintptr(0x00000001)
	ukuranMemStatus  = uint32(64)
	letakTotalMemori = 8
)

// cegahTidur menahan Windows supaya tidak tidur sendiri sampai ctx selesai.
// Status ini milik satu thread, jadi goroutine-nya dikunci.
func cegahTidur(ctx context.Context) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = setExecState.Call(esTerus | esSistemDipakai)
		<-ctx.Done()
		_, _, _ = setExecState.Call(esTerus)
	}()
}

func memoriMB() int {
	b := make([]byte, ukuranMemStatus)
	binary.LittleEndian.PutUint32(b, ukuranMemStatus)
	if r, _, _ := globalMemStatus.Call(uintptr(unsafe.Pointer(&b[0]))); r == 0 { //nolint:gosec // struktur Win32
		return 4096
	}
	return int(binary.LittleEndian.Uint64(b[letakTotalMemori:]) >> 20) //nolint:gosec // ukuran memori muat di int
}

func sisaDiskMB(dir string) uint64 {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0
	}
	var sisa uint64
	if err := windows.GetDiskFreeSpaceEx(p, &sisa, nil, nil); err != nil {
		return 0
	}
	return sisa >> 20
}
