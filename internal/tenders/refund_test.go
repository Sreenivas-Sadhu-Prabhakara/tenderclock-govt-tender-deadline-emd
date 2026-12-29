package tenders

import (
	"testing"
)

// Risk 3: the EMD refund clock starts only from the recorded result date, runs
// to +30 days, and a refund is overdue only once that date is past AND the EMD
// has not been released.
func TestRefundClock(t *testing.T) {
	base := Tender{
		Stage:     StageLost,
		DecidedOn: MustParseDate("2026-01-10"),
		EMD: EMD{
			Required:    true,
			AmountPaise: 20000000, // ₹2,00,000
			Instrument:  InstrumentDD,
			PaidOn:      MustParseDate("2026-01-01"),
		},
	}

	// Due by 2026-02-09 (10 Jan + 30 days). On 2026-02-01: due, not overdue.
	s := RefundOf(base, MustParseDate("2026-02-01"), DefaultRefundDays)
	if s.Level != RefundDue {
		t.Fatalf("within window want RefundDue, got %+v", s)
	}
	if s.DueBy != MustParseDate("2026-02-09") {
		t.Errorf("due date want 2026-02-09, got %s", s.DueBy)
	}

	// On the due date itself — still due, not overdue.
	if s := RefundOf(base, MustParseDate("2026-02-09"), DefaultRefundDays); s.Level != RefundDue {
		t.Errorf("on the due date want RefundDue, got %+v", s)
	}
	// The day after — overdue, chasing.
	s = RefundOf(base, MustParseDate("2026-02-10"), DefaultRefundDays)
	if s.Level != RefundOverdue || !s.Chasing() {
		t.Errorf("past the due date want RefundOverdue+chasing, got %+v", s)
	}

	// Released: never overdue, whatever the date.
	released := base
	released.EMD.ReleasedOn = MustParseDate("2026-02-05")
	if s := RefundOf(released, MustParseDate("2026-06-01"), DefaultRefundDays); s.Level != RefundReleased || s.Chasing() {
		t.Errorf("a released EMD must never be overdue, got %+v", s)
	}
}

// The clock must NOT start from the submission date, and must not run before a
// result is recorded.
func TestRefundDoesNotStartBeforeResult(t *testing.T) {
	// Submitted, awaiting result, EMD paid long ago.
	tn := Tender{
		Stage:      StageSubmitted,
		Submission: Deadline{Date: MustParseDate("2025-01-01"), Minute: NoMinute},
		EMD:        EMD{Required: true, AmountPaise: 20000000, Instrument: InstrumentDD, PaidOn: MustParseDate("2024-12-01")},
	}
	if s := RefundOf(tn, MustParseDate("2026-06-01"), DefaultRefundDays); s.Level != RefundAwaiting || s.Chasing() {
		t.Errorf("awaiting a result must not be overdue off the submission date, got %+v", s)
	}
	// Decided but no result date recorded — must surface, not read clear.
	tn.Stage = StageLost
	if s := RefundOf(tn, MustParseDate("2026-06-01"), DefaultRefundDays); s.Level != RefundNeedsDate || !s.Chasing() {
		t.Errorf("decided with no result date want RefundNeedsDate+chasing, got %+v", s)
	}
}

// Risk 3: the MSE/startup exemption must not be auto-applied — an exempt tender
// has no EMD to track; a non-exempt one does.
func TestRefundExemptNotTracked(t *testing.T) {
	tn := Tender{
		Stage:     StageLost,
		DecidedOn: MustParseDate("2026-01-10"),
		EMD:       EMD{Required: true, Exempt: true, AmountPaise: 20000000, PaidOn: MustParseDate("2026-01-01")},
	}
	if s := RefundOf(tn, MustParseDate("2026-06-01"), DefaultRefundDays); s.Level != RefundNone || s.Chasing() {
		t.Errorf("an exempt bidder has no EMD refund to chase, got %+v", s)
	}
}

// Risk 4: EMD-vs-ABC is computed in exact integer basis points, and a value
// outside the 2%–5% band is flagged — never silently accepted, never asserted
// as the required amount.
func TestEMDBandCheck(t *testing.T) {
	abc := int64(1000000000) // ₹1,00,00,000 = 1 crore

	// Exactly 2% — in band, exact integer bp.
	b := CheckEMDBand(EMD{Required: true, AmountPaise: 20000000}, abc, 200, 500)
	if !b.Applicable || b.BasisPoints != 200 || !b.InBand {
		t.Fatalf("2%% of 1cr want 200bp in band, got %+v", b)
	}
	if b.Percent != "2.00%" {
		t.Errorf("percent label want 2.00%%, got %q", b.Percent)
	}
	// 1% — below band, flagged.
	b = CheckEMDBand(EMD{Required: true, AmountPaise: 10000000}, abc, 200, 500)
	if !b.Applicable || b.InBand || b.Note == "" {
		t.Errorf("1%% should be flagged out of band, got %+v", b)
	}
	// 6% — above band, flagged.
	b = CheckEMDBand(EMD{Required: true, AmountPaise: 60000000}, abc, 200, 500)
	if b.InBand || b.Note == "" {
		t.Errorf("6%% should be flagged out of band, got %+v", b)
	}
	// No ABC recorded — not applicable, no false reassurance either way.
	b = CheckEMDBand(EMD{Required: true, AmountPaise: 20000000}, 0, 200, 500)
	if b.Applicable {
		t.Errorf("no ABC means the band cannot be checked, got %+v", b)
	}
	// Exempt — not applicable.
	b = CheckEMDBand(EMD{Required: true, Exempt: true, AmountPaise: 20000000}, abc, 200, 500)
	if b.Applicable {
		t.Errorf("an exempt bidder's EMD is not band-checked, got %+v", b)
	}
}
