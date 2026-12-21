package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
)

// AdminSheet adalah satu lembar administrasi ujian: satu jadwal di satu
// ruang dan satu sesi. Berita acara dan daftar hadir dicetak per lembar.
type AdminSheet struct {
	ScheduleID   uuid.UUID
	ScheduleName string
	EventID      uuid.UUID
	EventName    string
	ExamDate     *time.Time
	StartTime    string // jam mulai jadwal, JJ:MM
	RoomID       uuid.UUID
	RoomName     string // kosong = peserta belum punya ruang
	SessionID    uuid.UUID
	SessionName  string
	Roster       []RosterEntry

	sessionPos int
}

// RosterEntry adalah satu peserta pada lembar administrasi.
type RosterEntry struct {
	StudentID   uuid.UUID
	ExamNo      string
	StudentName string
	MajorName   string
	SeatNo      int32
	StartedAt   *time.Time
	SubmittedAt *time.Time
}

// Present: peserta hadir bila attempt-nya sudah dimulai, termasuk yang
// kemudian diblokir (sama dengan hitungan Monitor).
func (r RosterEntry) Present() bool { return r.StartedAt != nil }

// SheetKey menunjuk satu lembar: jadwal, ruang, sesi (uuid.Nil = tanpa).
type SheetKey struct {
	ScheduleID uuid.UUID
	RoomID     uuid.UUID
	SessionID  uuid.UUID
}

// String adalah bentuk kunci di form dan URL: jadwal:ruang:sesi.
func (k SheetKey) String() string {
	return k.ScheduleID.String() + ":" + k.RoomID.String() + ":" + k.SessionID.String()
}

// ParseSheetKey membaca kunci jadwal:ruang:sesi.
func ParseSheetKey(raw string) (SheetKey, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 {
		return SheetKey{}, fmt.Errorf("%w: kunci lembar tidak valid", ErrValidation)
	}
	var ids [3]uuid.UUID
	for i, p := range parts {
		id, err := uuid.Parse(p)
		if err != nil {
			return SheetKey{}, fmt.Errorf("%w: kunci lembar tidak valid", ErrValidation)
		}
		ids[i] = id
	}
	return SheetKey{ScheduleID: ids[0], RoomID: ids[1], SessionID: ids[2]}, nil
}

// Key mengembalikan kunci lembar.
func (s AdminSheet) Key() SheetKey {
	return SheetKey{ScheduleID: s.ScheduleID, RoomID: s.RoomID, SessionID: s.SessionID}
}

// PresentCount menghitung peserta hadir.
func (s AdminSheet) PresentCount() int {
	n := 0
	for _, r := range s.Roster {
		if r.Present() {
			n++
		}
	}
	return n
}

// Absent mengembalikan peserta yang tidak hadir, urut nomor ujian.
func (s AdminSheet) Absent() []RosterEntry {
	out := []RosterEntry{}
	for _, r := range s.Roster {
		if !r.Present() {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExamNo < out[j].ExamNo })
	return out
}

// Started: sudah ada peserta yang mulai mengerjakan.
func (s AdminSheet) Started() bool { return s.FirstStart() != nil }

// FirstStart adalah jam mulai attempt paling awal, nil bila belum ada.
func (s AdminSheet) FirstStart() *time.Time {
	var first *time.Time
	for _, r := range s.Roster {
		if r.StartedAt != nil && (first == nil || r.StartedAt.Before(*first)) {
			first = r.StartedAt
		}
	}
	return first
}

// LastSubmit adalah jam selesai attempt paling akhir. Nil bila belum ada
// yang mulai atau masih ada peserta hadir yang belum selesai: jam selesai
// pelaksanaan belum diketahui.
func (s AdminSheet) LastSubmit() *time.Time {
	var last *time.Time
	for _, r := range s.Roster {
		if !r.Present() {
			continue
		}
		if r.SubmittedAt == nil {
			return nil
		}
		if last == nil || r.SubmittedAt.After(*last) {
			last = r.SubmittedAt
		}
	}
	return last
}

// AdminSheets mengembalikan lembar semua jadwal event, disaring tanggal
// ujian (nil = semua), ruang, dan sesi (uuid.Nil = semua).
func (s *EventService) AdminSheets(ctx context.Context, eventID uuid.UUID, date *time.Time, roomID, sessionID uuid.UUID) ([]AdminSheet, error) {
	schedules, err := s.ListSchedules(ctx, eventID.String())
	if err != nil {
		return nil, err
	}
	out := []AdminSheet{}
	for _, sc := range schedules {
		if date != nil && (sc.ExamDate == nil || !sameDate(*sc.ExamDate, *date)) {
			continue
		}
		rows, err := s.q.ListAdminSheetRoster(ctx, sc.ID)
		if err != nil {
			return nil, err
		}
		for _, sh := range groupRoster(sc, rows) {
			if roomID != uuid.Nil && sh.RoomID != roomID {
				continue
			}
			if sessionID != uuid.Nil && sh.SessionID != sessionID {
				continue
			}
			out = append(out, sh)
		}
	}
	return out, nil
}

// ExamDates mengembalikan tanggal ujian jadwal event, urut, tanpa duplikat.
func (s *EventService) ExamDates(ctx context.Context, eventID uuid.UUID) ([]time.Time, error) {
	schedules, err := s.ListSchedules(ctx, eventID.String())
	if err != nil {
		return nil, err
	}
	out := []time.Time{}
	for _, sc := range schedules {
		if sc.ExamDate == nil {
			continue
		}
		if n := len(out); n > 0 && sameDate(out[n-1], *sc.ExamDate) {
			continue
		}
		out = append(out, *sc.ExamDate)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out, nil
}

// SheetsByKeys mengembalikan lembar untuk kunci terpilih, urut sesuai
// masukan. Kunci yang tidak (lagi) punya peserta dilewati.
func (s *EventService) SheetsByKeys(ctx context.Context, keys []SheetKey) ([]AdminSheet, error) {
	bySchedule := map[uuid.UUID]map[SheetKey]AdminSheet{}
	out := make([]AdminSheet, 0, len(keys))
	for _, k := range keys {
		sheets, ok := bySchedule[k.ScheduleID]
		if !ok {
			sc, err := s.GetSchedule(ctx, k.ScheduleID)
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					bySchedule[k.ScheduleID] = map[SheetKey]AdminSheet{}
					continue
				}
				return nil, err
			}
			rows, err := s.q.ListAdminSheetRoster(ctx, sc.ID)
			if err != nil {
				return nil, err
			}
			sheets = map[SheetKey]AdminSheet{}
			for _, sh := range groupRoster(*sc, rows) {
				sheets[sh.Key()] = sh
			}
			bySchedule[k.ScheduleID] = sheets
		}
		if sh, ok := sheets[k]; ok {
			out = append(out, sh)
		}
	}
	return out, nil
}

// groupRoster membagi peserta satu jadwal per ruang dan sesi. Urutan
// lembar: nama ruang (tanpa ruang paling akhir), lalu urutan sesi. Urutan
// peserta di lembar: nomor kursi, lalu nomor ujian.
func groupRoster(sc Schedule, rows []gen.ListAdminSheetRosterRow) []AdminSheet {
	idx := map[SheetKey]int{}
	out := []AdminSheet{}
	for _, r := range rows {
		k := SheetKey{ScheduleID: sc.ID, RoomID: r.RoomID, SessionID: r.SessionID}
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, AdminSheet{
				ScheduleID:   sc.ID,
				ScheduleName: sc.Name,
				EventID:      sc.EventID,
				EventName:    sc.EventName,
				ExamDate:     sc.ExamDate,
				StartTime:    sc.StartTime,
				RoomID:       r.RoomID,
				RoomName:     r.RoomName,
				SessionID:    r.SessionID,
				SessionName:  r.SessionName,
				sessionPos:   int(r.SessionPosition),
			})
		}
		out[i].Roster = append(out[i].Roster, RosterEntry{
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName,
			SeatNo:      r.SeatNo,
			StartedAt:   timePtr(r.StartedAt),
			SubmittedAt: timePtr(r.SubmittedAt),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.RoomID == uuid.Nil) != (b.RoomID == uuid.Nil) {
			return b.RoomID == uuid.Nil
		}
		if a.RoomName != b.RoomName {
			return a.RoomName < b.RoomName
		}
		if (a.SessionID == uuid.Nil) != (b.SessionID == uuid.Nil) {
			return b.SessionID == uuid.Nil
		}
		return a.sessionPos < b.sessionPos
	})
	for i := range out {
		roster := out[i].Roster
		sort.SliceStable(roster, func(a, b int) bool {
			ra, rb := roster[a], roster[b]
			// Kursi 0 berarti belum diatur: diletakkan setelah yang berkursi.
			if (ra.SeatNo == 0) != (rb.SeatNo == 0) {
				return rb.SeatNo == 0
			}
			if ra.SeatNo != rb.SeatNo {
				return ra.SeatNo < rb.SeatNo
			}
			return ra.ExamNo < rb.ExamNo
		})
	}
	return out
}

func sameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
