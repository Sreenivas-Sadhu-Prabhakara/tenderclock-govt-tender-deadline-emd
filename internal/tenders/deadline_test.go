package tenders

import (
	"testing"
	"time"
)

var ist = time.FixedZone("IST", 5*3600+1800) // the clock the tool reads is the machine's own

func at(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, ist)
}

// Risk 1: a tender closing at a time of day must read CLOSED once that time has
// passed, not "open / closes today" because the calendar day has not ended.
func TestSubmissionClosedByTimeOfDay(t *testing.T) {
	dl, err := ParseDeadline("2026-01-20", "15:00")
	if err != nil {
		t.Fatal(err)
	}
	tiers := DefaultTiers()

	// 11:00 on the closing day — still open, minutes left.
	s := StatusOf(dl, at(2026, time.January, 20, 11, 0), tiers)
	if s.Closed() || s.Level != DLUrgent || !s.HasMinutes {
		t.Fatalf("at 11:00 want open-with-minutes, got %+v", s)
	}
	if s.MinutesLeft != 240 {
		t.Errorf("want 240 minutes left at 11:00, got %d", s.MinutesLeft)
	}

	// 15:00 exactly — closed (cut-off reached).
	if s := StatusOf(dl, at(2026, time.January, 20, 15, 0), tiers); !s.Closed() {
		t.Errorf("at the cut-off minute want CLOSED, got %+v", s)
	}
	// 15:01 — closed. The dangerous bug is this reading "open".
	if s := StatusOf(dl, at(2026, time.January, 20, 15, 1), tiers); !s.Closed() {
		t.Errorf("one minute after cut-off want CLOSED, got %+v", s)
	}
	// Day before — open.
	if s := StatusOf(dl, at(2026, time.January, 19, 23, 0), tiers); s.Closed() {
		t.Errorf("the evening before want not closed, got %+v", s)
	}
}

// When no closing time was recorded, the closing day is "time unknown" — the
// tool refuses to claim either open or closed, and the day cannot read as clear.
func TestSubmissionTimeUnknown(t *testing.T) {
	dl, _ := ParseDeadline("2026-01-20", "")
	tiers := DefaultTiers()

	if s := StatusOf(dl, at(2026, time.January, 20, 9, 0), tiers); s.Level != DLTimeUnknown || s.Closed() {
		t.Errorf("closing day with no time want DLTimeUnknown (not closed), got %+v", s)
	}
	// A past day with no time IS closed — the whole day is gone.
	if s := StatusOf(dl, at(2026, time.January, 21, 9, 0), tiers); !s.Closed() {
		t.Errorf("the day after, no time, want CLOSED, got %+v", s)
	}
	// A future day, no time — open with days left.
	if s := StatusOf(dl, at(2026, time.January, 10, 9, 0), tiers); s.Closed() || s.Level == DLNone {
		t.Errorf("future day want open, got %+v", s)
	}
}

func TestSubmissionNoDate(t *testing.T) {
	dl, _ := ParseDeadline("", "")
	s := StatusOf(dl, at(2026, time.January, 20, 9, 0), DefaultTiers())
	if s.Level != DLNone {
		t.Errorf("no date want DLNone, got %+v", s)
	}
	if s.Closed() {
		t.Error("a tender with no closing date must not read as closed/finished")
	}
}

// Risk 2: the pre-bid date and the submission date are separate clocks; one
// passing must not move the other.
func TestPreBidAndSubmissionAreSeparate(t *testing.T) {
	preBid, _ := ParseDeadline("2026-01-10", "11:00")
	submission, _ := ParseDeadline("2026-01-20", "15:00")
	now := at(2026, time.January, 12, 10, 0) // after pre-bid, before submission
	tiers := DefaultTiers()

	if ps := StatusOf(preBid, now, tiers); !ps.Closed() {
		t.Errorf("pre-bid on the 10th should be closed on the 12th, got %+v", ps)
	}
	if ss := StatusOf(submission, now, tiers); ss.Closed() {
		t.Errorf("submission on the 20th must still be open on the 12th, got %+v", ss)
	}
}

func TestParseDeadlineValidation(t *testing.T) {
	if _, err := ParseDeadline("2026-01-20", "25:00"); err == nil {
		t.Error("25:00 should be refused")
	}
	if _, err := ParseDeadline("2026-13-01", "10:00"); err == nil {
		t.Error("month 13 should be refused")
	}
	// A time with no date is dropped, not an error.
	dl, err := ParseDeadline("", "15:00")
	if err != nil || !dl.Zero() || dl.HasTime() {
		t.Errorf("time with no date should drop to zero deadline, got %+v err %v", dl, err)
	}
}

func TestTiersNormaliseSorts(t *testing.T) {
	n := Tiers{NoticeDays: 2, WarnDays: 7, UrgentDays: 14}.Normalise()
	if n.NoticeDays != 14 || n.WarnDays != 7 || n.UrgentDays != 2 {
		t.Errorf("tiers should sort widest-first, got %+v", n)
	}
}
