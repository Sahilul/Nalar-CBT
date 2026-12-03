// Package attempt berisi state machine attempt ujian yang murni tanpa I/O.
package attempt

import (
	"errors"
	"fmt"
	"time"
)

// Status adalah status attempt ujian.
type Status string

const (
	StatusNotStarted Status = "not_started"
	StatusInProgress Status = "in_progress"
	StatusPaused     Status = "paused"
	StatusTransition Status = "transition"
	StatusBlocked    Status = "blocked"
	StatusSubmitted  Status = "submitted"
	StatusGraded     Status = "graded"
)

// ErrInvalidTransition dikembalikan bila transisi tidak diizinkan.
var ErrInvalidTransition = errors.New("transisi status tidak valid")

// ErrMinSubmit dikembalikan (bersama ErrInvalidTransition) bila waktu kerja minimum belum terpenuhi.
var ErrMinSubmit = errors.New("waktu kerja minimum belum terpenuhi")

// ErrLastPart dikembalikan (bersama ErrInvalidTransition) bila part_done
// dikirim di part terakhir; part terakhir ditutup dengan submit.
var ErrLastPart = errors.New("sudah di part terakhir")

// Attempt adalah state attempt ujian.
type Attempt struct {
	Status        Status
	StartedAt     time.Time
	DeadlineAt    time.Time
	PausedTotal   time.Duration
	PausedAt      time.Time
	CurrentPart   int
	BlurCount     int
	Blocked       bool
	SubmittedAt   time.Time
	MinSubmit     time.Duration
	Duration      time.Duration
	AutoBlock     bool
	MaxCounterOut int
	// PartCount adalah jumlah part jadwal; 0 berarti tidak diperiksa.
	PartCount int
}

// Event adalah kejadian yang memicu transisi.
type Event string

const (
	EventStart       Event = "start"
	EventPause       Event = "pause"
	EventResume      Event = "resume"
	EventPartDone    Event = "part_done"
	EventTransition  Event = "transition_done"
	EventBlur        Event = "blur"
	EventUnblock     Event = "unblock"
	EventSubmit      Event = "submit"
	EventTimeout     Event = "timeout"
	EventForceFinish Event = "force_finish"
	EventReset       Event = "reset"
	EventGrade       Event = "grade"
)

// TransitionResult adalah hasil transisi.
type TransitionResult struct {
	Attempt Attempt
	Changed bool
	Reason  string
}

// Apply menerapkan event ke attempt dan mengembalikan state baru.
// now dipakai sebagai sumber waktu; fungsi ini tidak melakukan I/O.
func Apply(a Attempt, ev Event, now time.Time) (Attempt, error) {
	next := a
	switch ev {
	case EventStart:
		if a.Status != StatusNotStarted {
			return a, fmt.Errorf("%w: %s -> start", ErrInvalidTransition, a.Status)
		}
		next.Status = StatusInProgress
		next.StartedAt = now
		if a.Duration > 0 {
			next.DeadlineAt = now.Add(a.Duration)
		}
		next.CurrentPart = 0
	case EventPause:
		// Layar transisi dan attempt yang diblokir ikut dijeda supaya
		// waktunya berhenti bersama peserta lain.
		if a.Status != StatusInProgress && a.Status != StatusTransition && a.Status != StatusBlocked {
			return a, fmt.Errorf("%w: %s -> pause", ErrInvalidTransition, a.Status)
		}
		next.Status = StatusPaused
		next.PausedAt = now
	case EventResume:
		if a.Status != StatusPaused {
			return a, fmt.Errorf("%w: %s -> resume", ErrInvalidTransition, a.Status)
		}
		if !a.PausedAt.IsZero() {
			paused := now.Sub(a.PausedAt)
			next.PausedTotal = a.PausedTotal + paused
			next.DeadlineAt = a.DeadlineAt.Add(paused)
		}
		// Attempt yang diblokir sebelum dijeda tetap diblokir. Attempt dari
		// layar transisi langsung masuk ke part berikutnya.
		next.Status = StatusInProgress
		if a.Blocked {
			next.Status = StatusBlocked
		}
		next.PausedAt = time.Time{}
	case EventPartDone:
		if a.Status != StatusInProgress {
			return a, fmt.Errorf("%w: %s -> part_done", ErrInvalidTransition, a.Status)
		}
		if a.PartCount > 0 && a.CurrentPart+1 >= a.PartCount {
			return a, fmt.Errorf("%w: %w", ErrInvalidTransition, ErrLastPart)
		}
		next.Status = StatusTransition
		next.CurrentPart = a.CurrentPart + 1
	case EventTransition:
		if a.Status != StatusTransition {
			return a, fmt.Errorf("%w: %s -> transition_done", ErrInvalidTransition, a.Status)
		}
		next.Status = StatusInProgress
	case EventBlur:
		if a.Status != StatusInProgress {
			return a, fmt.Errorf("%w: %s -> blur", ErrInvalidTransition, a.Status)
		}
		next.BlurCount = a.BlurCount + 1
		if a.AutoBlock && next.BlurCount > a.MaxCounterOut {
			next.Status = StatusBlocked
			next.Blocked = true
		}
	case EventUnblock:
		if a.Status != StatusBlocked {
			return a, fmt.Errorf("%w: %s -> unblock", ErrInvalidTransition, a.Status)
		}
		next.Status = StatusInProgress
		next.Blocked = false
	case EventSubmit, EventTimeout, EventForceFinish:
		if a.Status != StatusInProgress && a.Status != StatusTransition && a.Status != StatusBlocked {
			return a, fmt.Errorf("%w: %s -> submit", ErrInvalidTransition, a.Status)
		}
		if ev == EventSubmit && a.MinSubmit > 0 && !a.StartedAt.IsZero() {
			if now.Sub(a.StartedAt) < a.MinSubmit {
				return a, fmt.Errorf("%w: %w", ErrInvalidTransition, ErrMinSubmit)
			}
		}
		next.Status = StatusSubmitted
		next.SubmittedAt = now
		next.Blocked = false
	case EventReset:
		if a.Status != StatusSubmitted && a.Status != StatusGraded {
			return a, fmt.Errorf("%w: %s -> reset", ErrInvalidTransition, a.Status)
		}
		next = Attempt{Status: StatusNotStarted, MinSubmit: a.MinSubmit, AutoBlock: a.AutoBlock, MaxCounterOut: a.MaxCounterOut}
	case EventGrade:
		if a.Status != StatusSubmitted {
			return a, fmt.Errorf("%w: %s -> grade", ErrInvalidTransition, a.Status)
		}
		next.Status = StatusGraded
	default:
		return a, fmt.Errorf("%w: event %s tidak dikenal", ErrInvalidTransition, ev)
	}
	return next, nil
}

// Remaining mengembalikan sisa waktu berdasarkan deadline server.
func Remaining(a Attempt, now time.Time) time.Duration {
	if a.DeadlineAt.IsZero() {
		return 0
	}
	d := a.DeadlineAt.Sub(now)
	if d < 0 {
		return 0
	}
	return d
}

// IsExpired melaporkan apakah deadline sudah lewat.
func IsExpired(a Attempt, now time.Time) bool {
	return !a.DeadlineAt.IsZero() && !now.Before(a.DeadlineAt)
}
