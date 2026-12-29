package tenders

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Register is the whole data file: who it belongs to, the editable figures, and
// every tender. It is a working planner the contractor owns and edits, not an
// official register anyone else reads — so a tender can be corrected or removed,
// and the tool makes no claim that its records are tamper-evident.
type Register struct {
	Business Business `json:"business"`
	Settings Settings `json:"settings"`
	Tenders  []Tender `json:"tenders"`
	Seq      int      `json:"seq"`
}

// New starts an empty register with the default settings.
func New() *Register {
	return &Register{Settings: DefaultSettings(), Tenders: []Tender{}}
}

// Normalise tidies a register loaded from disk: repairs settings, tidies and
// clamps every tender, drops one with no identity and no content, assigns an ID
// to any tender that somehow lacks one, and keeps the sequence counter ahead of
// every ID in use so a later Put cannot reissue a live ID.
func (r *Register) Normalise() {
	r.Settings = r.Settings.Normalise()
	if r.Business.Name != "" {
		r.Business.Name = clip(r.Business.Name)
	}
	r.Business.Note = clip(r.Business.Note)

	kept := make([]Tender, 0, len(r.Tenders))
	seen := map[string]bool{}
	for _, t := range r.Tenders {
		t.canonicalise()
		t.clamp()
		if strings.TrimSpace(t.Ref) == "" && strings.TrimSpace(t.Work) == "" {
			continue
		}
		if t.ID == "" || seen[t.ID] {
			t.ID = r.nextID()
		}
		seen[t.ID] = true
		if n := idNumber(t.ID); n > r.Seq {
			r.Seq = n
		}
		kept = append(kept, t)
		if len(kept) >= MaxTenders {
			break
		}
	}
	r.Tenders = kept
	r.sortTenders()
}

func (r *Register) nextID() string {
	r.Seq++
	return "t" + strconv.Itoa(r.Seq)
}

func idNumber(id string) int {
	return atoi(strings.TrimPrefix(id, "t"))
}

// Put saves a tender. A tender with an ID replaces the one of that ID; a tender
// with no ID is added with a fresh one. It validates first, so a rejected save
// changes nothing.
func (r *Register) Put(in Tender) (Tender, error) {
	in.canonicalise()
	if err := in.Validate(); err != nil {
		return Tender{}, err
	}
	if in.ID != "" {
		for i := range r.Tenders {
			if r.Tenders[i].ID == in.ID {
				r.Tenders[i] = in
				r.sortTenders()
				return in, nil
			}
		}
		return Tender{}, fmt.Errorf("no tender with id %q is on the register", in.ID)
	}
	if len(r.Tenders) >= MaxTenders {
		return Tender{}, fmt.Errorf("this register already holds %d tenders, the most this tool keeps", MaxTenders)
	}
	in.ID = r.nextID()
	r.Tenders = append(r.Tenders, in)
	r.sortTenders()
	return in, nil
}

// Remove drops one tender by ID, reporting whether there was one.
func (r *Register) Remove(id string) bool {
	id = strings.TrimSpace(id)
	for i := range r.Tenders {
		if r.Tenders[i].ID == id {
			r.Tenders = append(r.Tenders[:i], r.Tenders[i+1:]...)
			return true
		}
	}
	return false
}

// Find looks one tender up by ID.
func (r *Register) Find(id string) (Tender, bool) {
	id = strings.TrimSpace(id)
	for _, t := range r.Tenders {
		if t.ID == id {
			return t, true
		}
	}
	return Tender{}, false
}

// SetChecklistItem ticks or unticks one line of a tender's checklist.
func (r *Register) SetChecklistItem(id string, index int, done bool) error {
	id = strings.TrimSpace(id)
	for i := range r.Tenders {
		if r.Tenders[i].ID != id {
			continue
		}
		if index < 0 || index >= len(r.Tenders[i].Checklist) {
			return fmt.Errorf("there is no checklist line %d on that tender", index+1)
		}
		r.Tenders[i].Checklist[index].Done = done
		return nil
	}
	return fmt.Errorf("no tender with id %q is on the register", id)
}

// sortTenders orders the register by submission date (soonest first, undated
// last), then by reference, for a stable and readable list.
func (r *Register) sortTenders() {
	sort.SliceStable(r.Tenders, func(i, j int) bool {
		a, b := r.Tenders[i], r.Tenders[j]
		az, bz := a.Submission.Date.Zero(), b.Submission.Date.Zero()
		if az != bz {
			return !az // dated before undated
		}
		if !az && !a.Submission.Date.Equal(b.Submission.Date) {
			return a.Submission.Date.Before(b.Submission.Date)
		}
		if a.Ref != b.Ref {
			return strings.ToLower(a.Ref) < strings.ToLower(b.Ref)
		}
		return idNumber(a.ID) < idNumber(b.ID)
	})
}

// BoardRow is one tender with every verdict worked out as of one moment.
type BoardRow struct {
	Tender      Tender         `json:"tender"`
	Submission  DeadlineStatus `json:"submission"`
	PreBid      DeadlineStatus `json:"preBid"`
	Refund      RefundStatus   `json:"refund"`
	Readiness   Readiness      `json:"readiness"`
	Band        BandCheck      `json:"band"`
	PortalLabel string         `json:"portalLabel"`
	StageLabel  string         `json:"stageLabel"`
	// Submittable is true only when the tender is ready AND still open. It is
	// the only place "you can submit this" is asserted.
	Submittable bool `json:"submittable"`
}

// rowOf works out every verdict for one tender.
func (r *Register) rowOf(t Tender, now time.Time) BoardRow {
	today := DateOf(now)
	row := BoardRow{
		Tender:      t,
		Submission:  StatusOf(t.Submission, now, r.Settings.Tiers),
		PreBid:      StatusOf(t.PreBid, now, r.Settings.Tiers),
		Refund:      RefundOf(t, today, r.Settings.RefundDays),
		Readiness:   ReadinessOf(t),
		Band:        CheckEMDBand(t.EMD, t.ABCPaise, r.Settings.EMDMinBasisPt, r.Settings.EMDMaxBasisPt),
		PortalLabel: PortalLabel(t.Portal),
		StageLabel:  StageLabel(t.Stage),
	}
	row.Submittable = row.Readiness.Ready && !row.Submission.Closed() && row.Submission.Level != DLNone
	return row
}

// submissionRank orders the board worst-first: the things needing action soonest
// at the top, closed tenders at the bottom.
func submissionRank(l DeadlineLevel) int {
	switch l {
	case DLUrgent, DLTimeUnknown:
		return 0
	case DLNone:
		return 1
	case DLWarn:
		return 2
	case DLNotice:
		return 3
	case DLOpen:
		return 4
	case DLClosed:
		return 5
	default:
		return 6
	}
}

// Board is every tender with its verdicts, worst submission first.
func (r *Register) Board(now time.Time) []BoardRow {
	rows := make([]BoardRow, 0, len(r.Tenders))
	for _, t := range r.Tenders {
		rows = append(rows, r.rowOf(t, now))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ra, rb := submissionRank(a.Submission.Level), submissionRank(b.Submission.Level); ra != rb {
			return ra < rb
		}
		if a.Submission.DaysLeft != b.Submission.DaysLeft {
			return a.Submission.DaysLeft < b.Submission.DaysLeft
		}
		return idNumber(a.Tender.ID) < idNumber(b.Tender.ID)
	})
	return rows
}

// WeekView is the single calendar the tool opens on: what closes in the next
// seven days, the pre-bid meetings in that window, and everything that needs a
// decision or a chase. It is assembled so that NOTHING a user must act on can
// be hidden by missing data: a tender with no closing date, a bid whose result
// is not recorded, and an unchased refund each land in a list. "All quiet" is
// reported only when every list is empty.
type WeekView struct {
	AsOf            Date       `json:"asOf"`
	WindowDays      int        `json:"windowDays"`
	ClosingThisWeek []BoardRow `json:"closingThisWeek"`
	PreBidThisWeek  []BoardRow `json:"preBidThisWeek"`
	MissingDeadline []BoardRow `json:"missingDeadline"`
	AwaitingResult  []BoardRow `json:"awaitingResult"`
	RefundsToChase  []BoardRow `json:"refundsToChase"`
	RefundsDueSoon  []BoardRow `json:"refundsDueSoon"`
	Quiet           bool       `json:"quiet"`
}

// Week assembles the this-week view as of a moment.
func (r *Register) Week(now time.Time) WeekView {
	v := WeekView{
		AsOf:            DateOf(now),
		WindowDays:      WeekDays,
		ClosingThisWeek: []BoardRow{},
		PreBidThisWeek:  []BoardRow{},
		MissingDeadline: []BoardRow{},
		AwaitingResult:  []BoardRow{},
		RefundsToChase:  []BoardRow{},
		RefundsDueSoon:  []BoardRow{},
	}
	for _, row := range r.Board(now) {
		relevant := row.Tender.Stage == StageLive || row.Tender.Stage == StageSubmitted

		// Closing this week: open, dated, within the window (or a closing day
		// whose time is unknown, which also demands attention today).
		if relevant {
			switch row.Submission.Level {
			case DLNone:
				v.MissingDeadline = append(v.MissingDeadline, row)
			case DLClosed:
				v.AwaitingResult = append(v.AwaitingResult, row)
			default:
				if row.Submission.DaysLeft <= WeekDays {
					v.ClosingThisWeek = append(v.ClosingThisWeek, row)
				}
			}
		}

		// Pre-bid meetings in the window.
		if relevant && row.PreBid.Level != DLNone && !row.PreBid.Closed() && row.PreBid.DaysLeft <= WeekDays {
			v.PreBidThisWeek = append(v.PreBidThisWeek, row)
		}

		// Refunds.
		switch {
		case row.Refund.Chasing():
			v.RefundsToChase = append(v.RefundsToChase, row)
		case row.Refund.Level == RefundDue && row.Refund.DaysLeft <= WeekDays:
			v.RefundsDueSoon = append(v.RefundsDueSoon, row)
		}
	}
	v.Quiet = len(v.ClosingThisWeek) == 0 && len(v.PreBidThisWeek) == 0 &&
		len(v.MissingDeadline) == 0 && len(v.AwaitingResult) == 0 &&
		len(v.RefundsToChase) == 0 && len(v.RefundsDueSoon) == 0
	return v
}
