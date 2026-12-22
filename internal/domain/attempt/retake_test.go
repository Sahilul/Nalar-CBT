package attempt

import "testing"

func TestRetakeState(t *testing.T) {
	cases := []struct {
		name       string
		score, kkm float64
		tryNo, max int
		stopped    bool
		want       Retake
	}{
		{"lulus pas KKM", 75, 75, 1, 3, false, Retake{Status: RetakePassed}},
		{"lulus di atas KKM", 90, 75, 2, 3, false, Retake{Status: RetakePassed}},
		{"lulus walau dihentikan", 80, 75, 1, 3, true, Retake{Status: RetakePassed}},
		{"galat float", 74.99999999999, 75, 1, 3, false, Retake{Status: RetakePassed}},
		{"percobaan 1 dari 4", 60, 75, 1, 3, false, Retake{Status: RetakeCanRetake, TriesLeft: 3}},
		{"percobaan 3 dari 4", 60, 75, 3, 3, false, Retake{Status: RetakeCanRetake, TriesLeft: 1}},
		{"percobaan 4 dari 4", 60, 75, 4, 3, false, Retake{Status: RetakeExhausted}},
		{"maksimal 1", 60, 75, 1, 1, false, Retake{Status: RetakeCanRetake, TriesLeft: 1}},
		{"maksimal 1 habis", 60, 75, 2, 1, false, Retake{Status: RetakeExhausted}},
		{"tanpa batas", 10, 75, 40, 0, false, Retake{Status: RetakeCanRetake, TriesLeft: -1}},
		{"tanpa batas dihentikan", 10, 75, 40, 0, true, Retake{Status: RetakeStopped}},
		{"dihentikan", 60, 75, 1, 3, true, Retake{Status: RetakeStopped}},
		{"try_no 0 dianggap 1", 60, 75, 0, 2, false, Retake{Status: RetakeCanRetake, TriesLeft: 2}},
		{"KKM 0 selalu lulus", 0, 0, 1, 3, false, Retake{Status: RetakePassed}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RetakeState(c.score, c.kkm, c.tryNo, c.max, c.stopped)
			if got != c.want {
				t.Fatalf("RetakeState(%v, %v, %d, %d, %v) = %+v; ingin %+v", c.score, c.kkm, c.tryNo, c.max, c.stopped, got, c.want)
			}
		})
	}
}
