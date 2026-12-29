package tenders

import "fmt"

// BandCheck compares an EMD amount a user typed against the estimated cost and
// the bid-security band (2% to 5% by default, from GFR rule 170). It is a
// sanity check that FLAGS a value outside the band — it never asserts what the
// EMD should be, because the figure that governs is the one printed on the
// tender, and works and state rules commonly use a different band.
type BandCheck struct {
	// Applicable is true only when there is both an estimated cost and an EMD
	// amount to compare, the EMD is required, and no exemption is claimed.
	Applicable  bool   `json:"applicable"`
	BasisPoints int    `json:"basisPoints"`
	Percent     string `json:"percent"`
	InBand      bool   `json:"inBand"`
	MinPercent  string `json:"minPercent"`
	MaxPercent  string `json:"maxPercent"`
	Note        string `json:"note"`
}

// CheckEMDBand works the EMD out as a share of the ABC and compares it to the
// band. Both figures are paise; the ratio is computed in integer basis points,
// never binary floating point.
func CheckEMDBand(emd EMD, abcPaise int64, minBP, maxBP int) BandCheck {
	out := BandCheck{
		MinPercent: basisPointsPercent(minBP),
		MaxPercent: basisPointsPercent(maxBP),
	}
	if !emd.Required || emd.Exempt || emd.AmountPaise <= 0 || abcPaise <= 0 {
		return out
	}
	out.Applicable = true
	// round(emd / abc * 10000) in integer arithmetic.
	bp := (emd.AmountPaise*10000 + abcPaise/2) / abcPaise
	out.BasisPoints = int(bp)
	out.Percent = basisPointsPercent(out.BasisPoints)
	out.InBand = out.BasisPoints >= minBP && out.BasisPoints <= maxBP
	if !out.InBand {
		out.Note = fmt.Sprintf("this EMD is %s of the estimated cost, outside the %s–%s band of GFR rule 170 — check the tender notice (works and state rules differ)",
			out.Percent, out.MinPercent, out.MaxPercent)
	}
	return out
}

func basisPointsPercent(bp int) string {
	neg := bp < 0
	if neg {
		bp = -bp
	}
	s := fmt.Sprintf("%d.%02d%%", bp/100, bp%100)
	if neg {
		s = "-" + s
	}
	return s
}

// RefundLevel is where one tender's EMD stands on the way back to the bidder.
type RefundLevel string

const (
	// RefundNone: no EMD to track (not required, exempted, or nil amount, or a
	// live/submitted bid that has not been paid yet).
	RefundNone RefundLevel = "none"
	// RefundUnpaid: the bid is decided and an EMD was required, but no payment
	// was recorded — a data gap to close before the refund can be chased.
	RefundUnpaid RefundLevel = "unpaid"
	// RefundAwaiting: EMD paid, bid not yet decided — the refund clock has not
	// started, and will start from the result date you record.
	RefundAwaiting RefundLevel = "awaiting"
	// RefundNeedsDate: EMD paid, bid decided, but no result date recorded, so
	// the refund clock cannot be worked out. Surfaced, never treated as clear.
	RefundNeedsDate RefundLevel = "needsDate"
	// RefundDue: EMD paid, bid decided, not released, still within the window.
	RefundDue RefundLevel = "due"
	// RefundOverdue: EMD paid, bid decided, not released, past the window — chase it.
	RefundOverdue RefundLevel = "overdue"
	// RefundReleased: the EMD came back.
	RefundReleased RefundLevel = "released"
)

// RefundStatus is the verdict on one tender's EMD refund as of one day.
type RefundStatus struct {
	Level       RefundLevel `json:"level"`
	AmountPaise int64       `json:"amountPaise"`
	DueBy       Date        `json:"dueBy"`
	// DaysLeft to DueBy: zero on the due day, negative once overdue.
	DaysLeft int    `json:"daysLeft"`
	Label    string `json:"label"`
	Colour   string `json:"colour"`
}

// RefundOf is the whole refund rule, and the only place it is written.
//
// The clock starts ONLY from the result date the user records (the award, or
// the first-stage result in a two-stage bid) — never from the submission date —
// and runs refundDays (30 by default, GFR rule 170 as amended 2022). An EMD is
// overdue only once today is past the due date AND it has not been released; a
// released EMD is never overdue, and a decided bid with no result date surfaces
// as needing one rather than reading clear.
func RefundOf(t Tender, today Date, refundDays int) RefundStatus {
	out := RefundStatus{AmountPaise: t.EMD.AmountPaise, Level: RefundNone, Colour: "grey", Label: "no EMD to track"}
	if !t.EMD.Required || t.EMD.Exempt || t.EMD.AmountPaise <= 0 {
		return out
	}
	if !t.EMD.ReleasedOn.Zero() {
		return RefundStatus{Level: RefundReleased, AmountPaise: t.EMD.AmountPaise, Colour: "green",
			Label: fmt.Sprintf("released on %s", t.EMD.ReleasedOn)}
	}
	if t.EMD.PaidOn.Zero() {
		if t.Stage.Decided() {
			return RefundStatus{Level: RefundUnpaid, AmountPaise: t.EMD.AmountPaise, Colour: "amber",
				Label: "bid decided but no EMD payment recorded — record it to chase the refund"}
		}
		return out // not paid yet on a live/submitted bid: nothing deposited to get back
	}
	if !t.Stage.Decided() {
		return RefundStatus{Level: RefundAwaiting, AmountPaise: t.EMD.AmountPaise, Colour: "grey",
			Label: "EMD paid; refund clock starts when you record the result"}
	}
	if t.DecidedOn.Zero() {
		return RefundStatus{Level: RefundNeedsDate, AmountPaise: t.EMD.AmountPaise, Colour: "amber",
			Label: "record the result date to start the 30-day refund clock"}
	}
	dueBy := AddDays(t.DecidedOn, refundDays)
	left := DaysBetween(today, dueBy)
	if today.After(dueBy) {
		return RefundStatus{Level: RefundOverdue, AmountPaise: t.EMD.AmountPaise, DueBy: dueBy, DaysLeft: left,
			Colour: "red", Label: fmt.Sprintf("refund overdue — was due by %s (%s)", dueBy, agoLabel(-left))}
	}
	return RefundStatus{Level: RefundDue, AmountPaise: t.EMD.AmountPaise, DueBy: dueBy, DaysLeft: left,
		Colour: "amber", Label: fmt.Sprintf("refund due by %s (%s)", dueBy, leftLabelDays(left))}
}

// Chasing reports whether this refund needs the user to act: overdue, or a data
// gap (no payment recorded, no result date) that hides a refund that may be owed.
func (s RefundStatus) Chasing() bool {
	switch s.Level {
	case RefundOverdue, RefundNeedsDate, RefundUnpaid:
		return true
	default:
		return false
	}
}

func agoLabel(days int) string {
	if days == 1 {
		return "1 day ago"
	}
	return fmt.Sprintf("%d days ago", days)
}

func leftLabelDays(days int) string {
	switch {
	case days == 0:
		return "due today"
	case days == 1:
		return "1 day left"
	default:
		return fmt.Sprintf("%d days left", days)
	}
}
