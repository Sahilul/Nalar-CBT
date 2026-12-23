package web

import "strings"

// auditActions adalah kalimat untuk aksi yang bentuknya khusus.
var auditActions = map[string]string{ //nolint:gosec // kalimat untuk layar, bukan sandi
	"auth.login": "Masuk", "auth.logout": "Keluar", "setup.done": "Pemasangan awal selesai",
	"backup.bank.export": "Unduh backup bank soal", "backup.bank.restore": "Pulihkan bank soal",
	"backup.system.export": "Unduh backup sistem", "backup.system.restore": "Pulihkan backup sistem",
	"bank.key": "Kunci atau buka kunci bank soal", "bank.import.read": "Baca berkas soal",
	"device.verify": "Verifikasi perangkat", "hasil.regrade": "Nilai ulang",
	"event.room.create": "Tambah ruang", "event.room.delete": "Hapus ruang",
	"event.room.member.add": "Tambah peserta ruang", "event.room.member.remove": "Keluarkan peserta ruang",
	"event.room.member.upload": "Impor peserta ruang",
	"group.member_add":         "Tambah anggota group", "group.member_remove": "Keluarkan anggota group",
	"jadwal.delete_all": "Hapus semua jadwal", "jadwal.session_bulk": "Buka atau tutup banyak sesi",
	"jadwal.session_open": "Buka sesi jadwal", "jadwal.session_close": "Tutup sesi jadwal",
	"jadwal.transfer": "Pindah jadwal ke event lain", "monitor.pause": "Jeda jadwal", "monitor.resume": "Lanjutkan jadwal",
	"kartu.print": "Cetak kartu ujian", "koreksi.ai": "Kirim jawaban ke Koreksi AI", "koreksi.save": "Simpan nilai koreksi",
	"monitor.broadcast": "Kirim pesan ke peserta", "monitor.extend": "Tambah waktu",
	"monitor.force_finish": "Selesaikan paksa", "monitor.finish": "Selesaikan paksa", "monitor.reset": "Reset ujian peserta",
	"monitor.reset_login": "Reset login peserta", "monitor.stop_retake": "Hentikan ulangan",
	"monitor.unblock": "Buka blokir", "purge.transaction": "Hapus data transaksi",
	"setting.ai.resume": "Lanjutkan antrean Koreksi AI", "setting.ai.save": "Ubah Koreksi AI",
	"setting.hak_akses": "Ubah hak akses", "setting.logo": "Ganti logo", "setting.save": "Ubah setting instansi",
	"setting.shortcut.create": "Tambah shortcut", "setting.shortcut.delete": "Hapus shortcut",
	"student.photo_upload": "Unggah foto peserta", "student.set_active": "Aktifkan atau nonaktifkan peserta",
	"student.regenerate_password": "Buat ulang password peserta",
	"summary.generate":            "Hitung analisis soal", "token.create": "Buat token baru", "token.revoke": "Cabut token",
	"user.profile": "Ubah profil sendiri",
}

var auditVerbs = map[string]string{
	"create": "Tambah", "update": "Ubah", "delete": "Hapus", "import": "Impor", "export": "Unduh",
	"duplicate": "Duplikat", "transfer": "Pindah pemilik",
}

var auditThings = map[string]string{
	"bank": "bank soal", "device": "perangkat", "event": "event", "group": "group", "jadwal": "jadwal",
	"schedule": "jadwal", "major": "jurusan", "matpel": "matpel", "subject": "matpel", "peserta": "peserta",
	"student": "peserta", "question": "soal", "religion": "agama", "sesi": "sesi", "support": "referensi", "user": "pengguna",
}

// auditLabel mengubah kode aksi menjadi kalimat pendek; kode yang belum
// dikenal tampil apa adanya.
func auditLabel(code string) string {
	if s, ok := auditActions[code]; ok {
		return s
	}
	thing, verb, _ := strings.Cut(code, ".")
	if v, t := auditVerbs[verb], auditThings[thing]; v != "" && t != "" {
		return v + " " + t
	}
	if rest, ok := strings.CutPrefix(code, "monitor.bulk_"); ok {
		if s, ok := auditActions["monitor."+rest]; ok {
			return s + " (banyak peserta)"
		}
	}
	return code
}
