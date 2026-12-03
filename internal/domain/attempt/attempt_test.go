package attempt

import (
	"errors"
	"testing"
	"time"
)

var base = time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)

func TestStart(t *testing.T) {
	a := Attempt{Status: StatusNotStarted, MinSubmit: 10 * time.Minute, Duration: 90 * time.Minute}
	got, err := Apply(a, EventStart, base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != StatusInProgress {
		t.Fatalf("status = %s, want in_progress", got.Status)
	}
	if !got.StartedAt.Equal(base) {
		t.Fatalf("started_at = %v, want %v", got.StartedAt, base)
	}
	if !got.DeadlineAt.Equal(base.Add(90 * time.Minute)) {
		t.Fatalf("deadline = %v, want %v", got.DeadlineAt, base.Add(90*time.Minute))
	}
}

func TestStartInvalid(t *testing.T) {
	a := Attempt{Status: StatusInProgress}
	if _, err := Apply(a, EventStart, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestPauseResumeExtendsDeadline(t *testing.T) {
	a := Attempt{
		Status:     StatusInProgress,
		StartedAt:  base,
		DeadlineAt: base.Add(90 * time.Minute),
	}
	paused, err := Apply(a, EventPause, base.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("pause: %v", err)
	}
	if paused.Status != StatusPaused {
		t.Fatalf("status = %s, want paused", paused.Status)
	}
	resumed, err := Apply(paused, EventResume, base.Add(15*time.Minute))
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if resumed.Status != StatusInProgress {
		t.Fatalf("status = %s, want in_progress", resumed.Status)
	}
	want := base.Add(95 * time.Minute)
	if !resumed.DeadlineAt.Equal(want) {
		t.Fatalf("deadline = %v, want %v", resumed.DeadlineAt, want)
	}
	if resumed.PausedTotal != 5*time.Minute {
		t.Fatalf("paused_total = %v, want 5m", resumed.PausedTotal)
	}
}

func TestResumeInvalid(t *testing.T) {
	a := Attempt{Status: StatusInProgress}
	if _, err := Apply(a, EventResume, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestPartTransition(t *testing.T) {
	a := Attempt{Status: StatusInProgress, CurrentPart: 0}
	tr, err := Apply(a, EventPartDone, base)
	if err != nil {
		t.Fatalf("part_done: %v", err)
	}
	if tr.Status != StatusTransition || tr.CurrentPart != 1 {
		t.Fatalf("got status=%s part=%d", tr.Status, tr.CurrentPart)
	}
	back, err := Apply(tr, EventTransition, base.Add(time.Minute))
	if err != nil {
		t.Fatalf("transition_done: %v", err)
	}
	if back.Status != StatusInProgress {
		t.Fatalf("status = %s, want in_progress", back.Status)
	}
}

func TestBlurAutoBlock(t *testing.T) {
	a := Attempt{Status: StatusInProgress, AutoBlock: true, MaxCounterOut: 2}
	var cur = a
	for i := 0; i < 2; i++ {
		var err error
		cur, err = Apply(cur, EventBlur, base)
		if err != nil {
			t.Fatalf("blur %d: %v", i, err)
		}
	}
	if cur.Status != StatusInProgress {
		t.Fatalf("status = %s, want in_progress after 2 blurs", cur.Status)
	}
	cur, err := Apply(cur, EventBlur, base)
	if err != nil {
		t.Fatalf("blur 3: %v", err)
	}
	if cur.Status != StatusBlocked || !cur.Blocked {
		t.Fatalf("status = %s blocked=%v, want blocked", cur.Status, cur.Blocked)
	}
	unblocked, err := Apply(cur, EventUnblock, base)
	if err != nil {
		t.Fatalf("unblock: %v", err)
	}
	if unblocked.Status != StatusInProgress || unblocked.Blocked {
		t.Fatalf("status = %s blocked=%v, want in_progress", unblocked.Status, unblocked.Blocked)
	}
}

func TestBlurNoAutoBlock(t *testing.T) {
	a := Attempt{Status: StatusInProgress, AutoBlock: false, MaxCounterOut: 1}
	cur := a
	for i := 0; i < 5; i++ {
		var err error
		cur, err = Apply(cur, EventBlur, base)
		if err != nil {
			t.Fatalf("blur %d: %v", i, err)
		}
	}
	if cur.Status != StatusInProgress {
		t.Fatalf("status = %s, want in_progress", cur.Status)
	}
	if cur.BlurCount != 5 {
		t.Fatalf("blur_count = %d, want 5", cur.BlurCount)
	}
}

func TestSubmitMinTime(t *testing.T) {
	a := Attempt{
		Status:    StatusInProgress,
		StartedAt: base,
		MinSubmit: 10 * time.Minute,
	}
	if _, err := Apply(a, EventSubmit, base.Add(5*time.Minute)); !errors.Is(err, ErrInvalidTransition) || !errors.Is(err, ErrMinSubmit) {
		t.Fatalf("err = %v, want ErrInvalidTransition + ErrMinSubmit", err)
	}
	ok, err := Apply(a, EventSubmit, base.Add(11*time.Minute))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if ok.Status != StatusSubmitted {
		t.Fatalf("status = %s, want submitted", ok.Status)
	}
}

func TestTimeoutFromBlocked(t *testing.T) {
	a := Attempt{Status: StatusBlocked, Blocked: true}
	got, err := Apply(a, EventTimeout, base)
	if err != nil {
		t.Fatalf("timeout: %v", err)
	}
	if got.Status != StatusSubmitted || got.Blocked {
		t.Fatalf("status = %s blocked=%v", got.Status, got.Blocked)
	}
}

func TestReset(t *testing.T) {
	a := Attempt{Status: StatusSubmitted, MinSubmit: 5 * time.Minute}
	got, err := Apply(a, EventReset, base)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got.Status != StatusNotStarted {
		t.Fatalf("status = %s, want not_started", got.Status)
	}
	if got.MinSubmit != 5*time.Minute {
		t.Fatalf("min_submit = %v, want 5m", got.MinSubmit)
	}
}

func TestResetInvalid(t *testing.T) {
	a := Attempt{Status: StatusInProgress}
	if _, err := Apply(a, EventReset, base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestGrade(t *testing.T) {
	a := Attempt{Status: StatusSubmitted}
	got, err := Apply(a, EventGrade, base)
	if err != nil {
		t.Fatalf("grade: %v", err)
	}
	if got.Status != StatusGraded {
		t.Fatalf("status = %s, want graded", got.Status)
	}
}

func TestRemainingAndExpired(t *testing.T) {
	a := Attempt{DeadlineAt: base.Add(30 * time.Minute)}
	if got := Remaining(a, base); got != 30*time.Minute {
		t.Fatalf("remaining = %v, want 30m", got)
	}
	if got := Remaining(a, base.Add(40*time.Minute)); got != 0 {
		t.Fatalf("remaining = %v, want 0", got)
	}
	if IsExpired(a, base) {
		t.Fatal("should not be expired")
	}
	if !IsExpired(a, base.Add(31*time.Minute)) {
		t.Fatal("should be expired")
	}
}

func TestUnknownEvent(t *testing.T) {
	a := Attempt{Status: StatusInProgress}
	if _, err := Apply(a, Event("bogus"), base); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestPauseFromTransitionAndBlocked(t *testing.T) {
	dl := base.Add(90 * time.Minute)
	tr := Attempt{Status: StatusTransition, CurrentPart: 1, DeadlineAt: dl}
	p, err := Apply(tr, EventPause, base)
	if err != nil {
		t.Fatalf("pause transisi: %v", err)
	}
	r, err := Apply(p, EventResume, base.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("resume transisi: %v", err)
	}
	if r.Status != StatusInProgress || r.CurrentPart != 1 || !r.DeadlineAt.Equal(dl.Add(5*time.Minute)) {
		t.Fatalf("resume transisi: status=%s part=%d deadline=%v", r.Status, r.CurrentPart, r.DeadlineAt)
	}

	bl := Attempt{Status: StatusBlocked, Blocked: true, DeadlineAt: dl}
	p, err = Apply(bl, EventPause, base)
	if err != nil {
		t.Fatalf("pause blokir: %v", err)
	}
	r, err = Apply(p, EventResume, base.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("resume blokir: %v", err)
	}
	if r.Status != StatusBlocked || !r.Blocked {
		t.Fatalf("attempt diblokir harus tetap diblokir setelah jeda, dapat %s", r.Status)
	}
	// Dibuka pengawas selama jeda: lanjut sebagai in_progress.
	p.Blocked = false
	r, err = Apply(p, EventResume, base.Add(5*time.Minute))
	if err != nil || r.Status != StatusInProgress {
		t.Fatalf("resume setelah unblock: status=%s err=%v", r.Status, err)
	}
}

func TestPartDoneLastPart(t *testing.T) {
	a := Attempt{Status: StatusInProgress, CurrentPart: 1, PartCount: 2}
	_, err := Apply(a, EventPartDone, base)
	if !errors.Is(err, ErrInvalidTransition) || !errors.Is(err, ErrLastPart) {
		t.Fatalf("part_done di part terakhir: err = %v", err)
	}
	a.CurrentPart = 0
	if got, err := Apply(a, EventPartDone, base); err != nil || got.CurrentPart != 1 {
		t.Fatalf("part_done part 0 dari 2: part=%d err=%v", got.CurrentPart, err)
	}
}
