package attempt

// RetakeStatus adalah keadaan ulang otomatis attempt yang sudah dinilai
// (docs/spec/ulang-otomatis.md).
type RetakeStatus string

// Keadaan ulang otomatis.
const (
	// RetakePassed: nilai akhir sudah mencapai KKM.
	RetakePassed RetakeStatus = "passed"
	// RetakeCanRetake: di bawah KKM dan kesempatan mengulang masih ada.
	RetakeCanRetake RetakeStatus = "can_retake"
	// RetakeExhausted: di bawah KKM dan kesempatan mengulang habis.
	RetakeExhausted RetakeStatus = "exhausted"
	// RetakeStopped: di bawah KKM, tetapi admin menekan Hentikan ulang.
	RetakeStopped RetakeStatus = "stopped"
)

// Retake adalah hasil RetakeState.
type Retake struct {
	Status RetakeStatus
	// TriesLeft adalah sisa kesempatan mengulang; -1 berarti tanpa batas.
	// Hanya berarti bila Status = RetakeCanRetake.
	TriesLeft int
}

// scoreEpsilon menyerap galat pembulatan float saat membandingkan nilai
// (dua desimal) dengan KKM.
const scoreEpsilon = 1e-9

// RetakeState menentukan keadaan ulang otomatis dari nilai akhir attempt.
// tryNo adalah nomor percobaan yang baru dinilai (mulai 1). maxRetakes
// adalah jumlah maksimal mengulang; 0 berarti tanpa batas, jadi total
// percobaan paling banyak 1 + maxRetakes.
func RetakeState(score, kkm float64, tryNo, maxRetakes int, stopped bool) Retake {
	if score+scoreEpsilon >= kkm {
		return Retake{Status: RetakePassed}
	}
	if stopped {
		return Retake{Status: RetakeStopped}
	}
	if maxRetakes <= 0 {
		return Retake{Status: RetakeCanRetake, TriesLeft: -1}
	}
	if tryNo < 1 {
		tryNo = 1
	}
	if left := maxRetakes - (tryNo - 1); left > 0 {
		return Retake{Status: RetakeCanRetake, TriesLeft: left}
	}
	return Retake{Status: RetakeExhausted}
}
