package tenders

import (
	"testing"
	"time"
)

func newTender(ref string, subDate, subTime string) Tender {
	dl, _ := ParseDeadline(subDate, subTime)
	return Tender{Ref: ref, Work: "work for " + ref, Submission: dl}
}

func TestPutAssignsStableID(t *testing.T) {
	r := New()
	a, err := r.Put(newTender("A", "2026-02-01", "15:00"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Put(newTender("B", "2026-02-02", "15:00"))
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == "" || a.ID == b.ID {
		t.Fatalf("ids must be present and distinct: %q %q", a.ID, b.ID)
	}
	// Editing by ID replaces, does not duplicate.
	a.Work = "changed"
	if _, err := r.Put(a); err != nil {
		t.Fatal(err)
	}
	if len(r.Tenders) != 2 {
		t.Fatalf("editing by id should not add a row, have %d", len(r.Tenders))
	}
	if got, _ := r.Find(a.ID); got.Work != "changed" {
		t.Errorf("edit did not take, got %q", got.Work)
	}
	// A removed id is gone.
	if !r.Remove(b.ID) || len(r.Tenders) != 1 {
		t.Errorf("remove failed")
	}
}

func TestPutRejectsEmptyTender(t *testing.T) {
	r := New()
	if _, err := r.Put(Tender{}); err == nil {
		t.Error("a tender with neither ref nor work should be refused")
	}
}

// Risk 6: a tender with no closing date must surface in the week view, and the
// "all quiet" flag must be false whenever anything needs attention — so missing
// data can never read as "nothing due".
func TestWeekSurfacesMissingData(t *testing.T) {
	now := time.Date(2026, time.January, 15, 9, 0, 0, 0, ist)
	r := New()

	// A tender with no closing date, still live.
	noDate := Tender{Ref: "NODATE", Work: "road work", Stage: StageLive, Submission: Deadline{Minute: NoMinute}}
	if _, err := r.Put(noDate); err != nil {
		t.Fatal(err)
	}

	v := r.Week(now)
	if len(v.MissingDeadline) != 1 {
		t.Fatalf("a dateless live tender must appear under MissingDeadline, got %d", len(v.MissingDeadline))
	}
	if v.Quiet {
		t.Error("the week must NOT read quiet while a closing date is missing")
	}
}

// A genuinely empty, all-handled register reads quiet — the all-clear is real,
// not an artefact of hidden rows.
func TestWeekQuietOnlyWhenTrulyClear(t *testing.T) {
	now := time.Date(2026, time.January, 15, 9, 0, 0, 0, ist)
	r := New()
	// A far-future tender (closes outside the week) and a finished, released bid.
	if _, err := r.Put(newTender("FUTURE", "2026-06-01", "15:00")); err != nil {
		t.Fatal(err)
	}
	done := Tender{Ref: "DONE", Work: "finished", Stage: StageLost,
		DecidedOn: MustParseDate("2026-01-01"),
		EMD:       EMD{Required: true, AmountPaise: 100, Instrument: InstrumentDD, PaidOn: MustParseDate("2025-12-01"), ReleasedOn: MustParseDate("2026-01-05")}}
	if _, err := r.Put(done); err != nil {
		t.Fatal(err)
	}
	v := r.Week(now)
	if !v.Quiet {
		t.Errorf("nothing is due this week and nothing needs chasing; want quiet, got %+v", v)
	}

	// Now move an overdue refund in — quiet must flip off.
	overdue := Tender{Ref: "OVERDUE", Work: "chase me", Stage: StageLost,
		DecidedOn: MustParseDate("2025-12-01"), // +30 days = 2025-12-31, well past 2026-01-15
		EMD:       EMD{Required: true, AmountPaise: 20000000, Instrument: InstrumentDD, PaidOn: MustParseDate("2025-11-01")}}
	if _, err := r.Put(overdue); err != nil {
		t.Fatal(err)
	}
	v = r.Week(now)
	if v.Quiet || len(v.RefundsToChase) != 1 {
		t.Errorf("an overdue refund must break quiet and be listed, got quiet=%v chase=%d", v.Quiet, len(v.RefundsToChase))
	}
}

// A closed-but-undecided bid must prompt for its result, not vanish.
func TestWeekAwaitingResult(t *testing.T) {
	now := time.Date(2026, time.January, 15, 9, 0, 0, 0, ist)
	r := New()
	closed := Tender{Ref: "CLOSED", Work: "bids shut", Stage: StageSubmitted,
		Submission: Deadline{Date: MustParseDate("2026-01-10"), Minute: 900}} // 15:00, past
	if _, err := r.Put(closed); err != nil {
		t.Fatal(err)
	}
	v := r.Week(now)
	if len(v.AwaitingResult) != 1 {
		t.Errorf("a closed submitted bid must prompt for its result, got %d", len(v.AwaitingResult))
	}
	if v.Quiet {
		t.Error("awaiting a result is not quiet")
	}
}

func TestBoardWorstFirst(t *testing.T) {
	now := time.Date(2026, time.January, 15, 9, 0, 0, 0, ist)
	r := New()
	if _, err := r.Put(newTender("FAR", "2026-03-01", "15:00")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Put(newTender("SOON", "2026-01-16", "15:00")); err != nil {
		t.Fatal(err)
	}
	rows := r.Board(now)
	if rows[0].Tender.Ref != "SOON" {
		t.Errorf("the sooner-closing tender should sort first, got %q", rows[0].Tender.Ref)
	}
}

// Normalise must assign ids to legacy rows and never collide a new id with one
// already in the file.
func TestNormaliseRepairsIDs(t *testing.T) {
	r := &Register{
		Settings: DefaultSettings(),
		Tenders: []Tender{
			{ID: "t5", Ref: "KEEP", Work: "has id"},
			{Ref: "NEW", Work: "no id"},
		},
	}
	r.Normalise()
	if r.Seq < 5 {
		t.Errorf("seq must stay ahead of the highest id in the file, got %d", r.Seq)
	}
	next, err := r.Put(Tender{Ref: "ANOTHER", Work: "added after load"})
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == "t5" {
		t.Errorf("a new tender reused a live id: %q", next.ID)
	}
	seen := map[string]bool{}
	for _, tn := range r.Tenders {
		if tn.ID == "" || seen[tn.ID] {
			t.Errorf("duplicate or empty id after normalise: %q", tn.ID)
		}
		seen[tn.ID] = true
	}
}
