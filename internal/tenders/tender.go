package tenders

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Portal is where a tender was found. It is a label only; the tool contacts no
// portal and asserts nothing about any of them.
type Portal string

const (
	PortalGeM       Portal = "gem"
	PortalCPWD      Portal = "cpwd"
	PortalPWD       Portal = "pwd"
	PortalMunicipal Portal = "municipal"
	PortalRailway   Portal = "railway"
	PortalOther     Portal = "other"
)

// PortalLabel is how a portal reads in the interface.
func PortalLabel(p Portal) string {
	switch p {
	case PortalGeM:
		return "GeM"
	case PortalCPWD:
		return "CPWD"
	case PortalPWD:
		return "State PWD"
	case PortalMunicipal:
		return "Municipal / ULB"
	case PortalRailway:
		return "Railways / IREPS"
	case PortalOther:
		return "Other"
	default:
		return string(p)
	}
}

// AllPortals lists the portals in interface order.
func AllPortals() []Portal {
	return []Portal{PortalGeM, PortalCPWD, PortalPWD, PortalMunicipal, PortalRailway, PortalOther}
}

// ParsePortal reads a portal code, defaulting a blank one to Other.
func ParsePortal(raw string) (Portal, error) {
	p := Portal(strings.ToLower(strings.TrimSpace(raw)))
	if p == "" {
		return PortalOther, nil
	}
	for _, known := range AllPortals() {
		if p == known {
			return p, nil
		}
	}
	return "", fmt.Errorf("%q is not a portal this tool knows: use gem, cpwd, pwd, municipal, railway or other", raw)
}

// Instrument is how the earnest money was furnished.
type Instrument string

const (
	InstrumentNone   Instrument = ""
	InstrumentDD     Instrument = "dd"
	InstrumentBG     Instrument = "bg"
	InstrumentFDR    Instrument = "fdr"
	InstrumentOnline Instrument = "online"
	InstrumentOther  Instrument = "other"
)

// InstrumentLabel is how an instrument reads in the interface.
func InstrumentLabel(i Instrument) string {
	switch i {
	case InstrumentNone:
		return "not recorded"
	case InstrumentDD:
		return "demand draft"
	case InstrumentBG:
		return "bank guarantee"
	case InstrumentFDR:
		return "fixed-deposit receipt"
	case InstrumentOnline:
		return "online / NEFT / portal"
	case InstrumentOther:
		return "other"
	default:
		return string(i)
	}
}

// AllInstruments lists the instruments in interface order.
func AllInstruments() []Instrument {
	return []Instrument{InstrumentDD, InstrumentBG, InstrumentFDR, InstrumentOnline, InstrumentOther}
}

// ParseInstrument reads an instrument, defaulting a blank one to none.
func ParseInstrument(raw string) (Instrument, error) {
	i := Instrument(strings.ToLower(strings.TrimSpace(raw)))
	switch i {
	case InstrumentNone, InstrumentDD, InstrumentBG, InstrumentFDR, InstrumentOnline, InstrumentOther:
		return i, nil
	default:
		return "", fmt.Errorf("%q is not an instrument: use dd, bg, fdr, online or other", raw)
	}
}

// Stage is where a tender stands in its own lifecycle. It is what decides
// whether the EMD refund clock has started: it starts only once the bid has
// been decided (won, lost or cancelled).
type Stage string

const (
	// StageLive: still deciding whether/what to bid, or preparing the bid.
	StageLive Stage = "live"
	// StageSubmitted: bid submitted, awaiting the result.
	StageSubmitted Stage = "submitted"
	// StageWon: contract awarded to us.
	StageWon Stage = "won"
	// StageLost: not selected.
	StageLost Stage = "lost"
	// StageCancelled: tender cancelled or retendered by the authority.
	StageCancelled Stage = "cancelled"
	// StageNoBid: we decided not to bid.
	StageNoBid Stage = "nobid"
)

// StageLabel is how a stage reads in the interface.
func StageLabel(s Stage) string {
	switch s {
	case StageLive:
		return "live — deciding / preparing"
	case StageSubmitted:
		return "submitted — awaiting result"
	case StageWon:
		return "won"
	case StageLost:
		return "lost"
	case StageCancelled:
		return "cancelled / retendered"
	case StageNoBid:
		return "not bidding"
	default:
		return string(s)
	}
}

// AllStages lists the stages in interface order.
func AllStages() []Stage {
	return []Stage{StageLive, StageSubmitted, StageWon, StageLost, StageCancelled, StageNoBid}
}

// ParseStage reads a stage, defaulting a blank one to live.
func ParseStage(raw string) (Stage, error) {
	s := Stage(strings.ToLower(strings.TrimSpace(raw)))
	if s == "" {
		return StageLive, nil
	}
	for _, known := range AllStages() {
		if s == known {
			return s, nil
		}
	}
	return "", fmt.Errorf("%q is not a stage this tool knows", raw)
}

// Decided reports whether the bid's result is in, so the refund clock runs.
func (s Stage) Decided() bool {
	switch s {
	case StageWon, StageLost, StageCancelled:
		return true
	default:
		return false
	}
}

// ChecklistItem is one bid document to gather.
type ChecklistItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// EMD is the earnest-money deposit for one tender: whether it is required, the
// amount the notice asks for, how and when it was furnished, and whether and
// when it came back.
//
// AmountPaise is always paise. It is the amount READ FROM THE TENDER, never a
// figure this tool computes: the tool only sanity-checks it against the ABC and
// the 2%-to-5% band and flags a value outside the band — it never asserts what
// the EMD should be.
type EMD struct {
	Required      bool       `json:"required"`
	Exempt        bool       `json:"exempt"`
	ExemptBasis   string     `json:"exemptBasis"`
	AmountPaise   int64      `json:"amountPaise"`
	Instrument    Instrument `json:"instrument"`
	InstrumentRef string     `json:"instrumentRef"`
	PaidOn        Date       `json:"paidOn"`
	ReleasedOn    Date       `json:"releasedOn"`
	ReleaseRef    string     `json:"releaseRef"`
}

// Tender is one government tender a contractor is bidding or has bid.
type Tender struct {
	// ID is assigned by the register and never changes. The tender reference
	// the user types (Ref) can be mistyped or repeated, so it is not identity.
	ID string `json:"id"`

	Ref        string `json:"ref"`
	Portal     Portal `json:"portal"`
	Department string `json:"department"`
	Work       string `json:"work"`

	// ABCPaise is the advertised / approximate / estimated bid cost, in paise.
	// Zero means not recorded.
	ABCPaise int64 `json:"abcPaise"`

	EMD EMD `json:"emd"`

	PreBid     Deadline `json:"preBid"`
	Submission Deadline `json:"submission"`

	Stage Stage `json:"stage"`
	// DecidedOn is the date the result that starts the refund clock was
	// declared: the award date, or the first-stage result in a two-packet or
	// two-stage bid. Separate from any user-asserted event.
	DecidedOn Date `json:"decidedOn"`

	Notes      string          `json:"notes"`
	Checklist  []ChecklistItem `json:"checklist"`
	FromPreset bool            `json:"fromPreset"`
}

// Business is who the register belongs to. Only ever shown back to the owner.
type Business struct {
	Name string `json:"name"`
	// MSE records whether the business is a micro or small enterprise or a
	// recognised startup — the classes GFR rule 170 exempts from bid security.
	// It is only a default for a new tender's exemption flag; the tool never
	// decides eligibility, which rests on the business's own Udyam / DPIIT
	// registration.
	MSE  bool   `json:"mse"`
	Note string `json:"note"`
}

// Settings are the editable statutory and convention figures.
type Settings struct {
	Tiers         Tiers  `json:"tiers"`
	RefundDays    int    `json:"refundDays"`
	EMDMinBasisPt int    `json:"emdMinBasisPoints"`
	EMDMaxBasisPt int    `json:"emdMaxBasisPoints"`
	Currency      string `json:"currency"`
}

// DefaultSettings are the central-government goods-tender defaults.
func DefaultSettings() Settings {
	return Settings{
		Tiers:         DefaultTiers(),
		RefundDays:    DefaultRefundDays,
		EMDMinBasisPt: DefaultEMDMinBasisPoints,
		EMDMaxBasisPt: DefaultEMDMaxBasisPoints,
		Currency:      "INR",
	}
}

// Normalise clamps the settings into usable ranges.
func (s Settings) Normalise() Settings {
	s.Tiers = s.Tiers.Normalise()
	if s.RefundDays < 0 {
		s.RefundDays = 0
	}
	if s.RefundDays > MaxRefundDays {
		s.RefundDays = MaxRefundDays
	}
	if s.EMDMinBasisPt < 0 {
		s.EMDMinBasisPt = 0
	}
	if s.EMDMaxBasisPt < 0 {
		s.EMDMaxBasisPt = 0
	}
	if s.EMDMinBasisPt > MaxBasisPoints {
		s.EMDMinBasisPt = MaxBasisPoints
	}
	if s.EMDMaxBasisPt > MaxBasisPoints {
		s.EMDMaxBasisPt = MaxBasisPoints
	}
	if s.EMDMaxBasisPt < s.EMDMinBasisPt {
		s.EMDMinBasisPt, s.EMDMaxBasisPt = s.EMDMaxBasisPt, s.EMDMinBasisPt
	}
	if strings.TrimSpace(s.Currency) == "" {
		s.Currency = "INR"
	}
	return s
}

// canonicalise tidies a tender without losing meaning: trims text, fills a
// blank portal/stage/instrument with its default, drops a time attached to an
// absent date. Safe on the way in from a form.
func (t *Tender) canonicalise() {
	t.ID = strings.TrimSpace(t.ID)
	t.Ref = clip(t.Ref)
	t.Department = clip(t.Department)
	t.Work = clip(t.Work)
	t.Notes = clip(t.Notes)
	if t.Portal == "" {
		t.Portal = PortalOther
	}
	if t.Stage == "" {
		t.Stage = StageLive
	}
	t.EMD.ExemptBasis = clip(t.EMD.ExemptBasis)
	t.EMD.InstrumentRef = clip(t.EMD.InstrumentRef)
	t.EMD.ReleaseRef = clip(t.EMD.ReleaseRef)
	if t.EMD.Instrument == "" {
		t.EMD.Instrument = InstrumentNone
	}
	if t.PreBid.Date.Zero() {
		t.PreBid.Minute = NoMinute
	}
	if t.Submission.Date.Zero() {
		t.Submission.Minute = NoMinute
	}
	for i := range t.Checklist {
		t.Checklist[i].Text = clip(t.Checklist[i].Text)
	}
}

// clamp is the lossy half, for the load path only: it forces a value into range
// rather than refusing it, so a hand-edited data file stays usable. A tender
// from a form is validated and refused instead, so the user is told.
func (t *Tender) clamp() {
	if t.ABCPaise < 0 {
		t.ABCPaise = 0
	}
	if t.ABCPaise > MaxPaise {
		t.ABCPaise = MaxPaise
	}
	if t.EMD.AmountPaise < 0 {
		t.EMD.AmountPaise = 0
	}
	if t.EMD.AmountPaise > MaxPaise {
		t.EMD.AmountPaise = MaxPaise
	}
	if t.Submission.Minute < NoMinute || t.Submission.Minute > 1439 {
		t.Submission.Minute = NoMinute
	}
	if t.PreBid.Minute < NoMinute || t.PreBid.Minute > 1439 {
		t.PreBid.Minute = NoMinute
	}
	if len(t.Checklist) > MaxChecklistItems {
		t.Checklist = t.Checklist[:MaxChecklistItems]
	}
	if _, err := ParsePortal(string(t.Portal)); err != nil {
		t.Portal = PortalOther
	}
	if _, err := ParseStage(string(t.Stage)); err != nil {
		t.Stage = StageLive
	}
	if _, err := ParseInstrument(string(t.EMD.Instrument)); err != nil {
		t.EMD.Instrument = InstrumentNone
	}
}

// Validate refuses a tender the user is trying to save, telling them what is
// wrong rather than quietly changing it.
func (t Tender) Validate() error {
	if strings.TrimSpace(t.Work) == "" && strings.TrimSpace(t.Ref) == "" {
		return fmt.Errorf("a tender needs at least a reference number or a description of the work")
	}
	if _, err := ParsePortal(string(t.Portal)); err != nil {
		return err
	}
	if _, err := ParseStage(string(t.Stage)); err != nil {
		return err
	}
	if _, err := ParseInstrument(string(t.EMD.Instrument)); err != nil {
		return err
	}
	if t.ABCPaise < 0 || t.ABCPaise > MaxPaise {
		return fmt.Errorf("the estimated cost is out of range")
	}
	if t.EMD.AmountPaise < 0 || t.EMD.AmountPaise > MaxPaise {
		return fmt.Errorf("the EMD amount is out of range")
	}
	if len(t.Checklist) > MaxChecklistItems {
		return fmt.Errorf("%d checklist lines is more than this tool keeps (limit %d)", len(t.Checklist), MaxChecklistItems)
	}
	// A submission that both closes and was decided cannot have the decision
	// before bids even closed, where both dates are known.
	if !t.DecidedOn.Zero() && !t.Submission.Date.Zero() && t.DecidedOn.Before(t.Submission.Date) {
		return fmt.Errorf("the result date %s is before the submission closing date %s", t.DecidedOn, t.Submission.Date)
	}
	if !t.EMD.ReleasedOn.Zero() && !t.EMD.PaidOn.Zero() && t.EMD.ReleasedOn.Before(t.EMD.PaidOn) {
		return fmt.Errorf("the EMD release date %s is before it was paid on %s", t.EMD.ReleasedOn, t.EMD.PaidOn)
	}
	return nil
}

// clip trims a free-text field, folds whitespace and control characters, and
// cuts to the field cap on a rune boundary.
func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= MaxTextLen {
		return s
	}
	return string([]rune(s)[:MaxTextLen])
}

func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
