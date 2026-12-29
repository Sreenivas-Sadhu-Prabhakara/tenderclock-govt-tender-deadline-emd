package tenders

// Every statutory figure this tool uses lives in this one file, is labelled
// with the rule it comes from, and is overridable inside the tool. A tender's
// own documents always win: the bid-security percentage, the deposit amount and
// the refund deadline are read from the notice you are bidding, and the figures
// here are only defaults and sanity bands so the tool is useful before you have
// typed a single one in.
//
// The two figures that CARRY A CITATION (the bid-security band and the
// thirty-day refund clock) are the central-government goods-tender rule under
// the General Financial Rules. State-government tenders and works contracts set
// their own, so even these are editable and are labelled "central-government
// default — check your tender".

// ---------- bid security (earnest-money deposit) ----------
//
// General Financial Rules 2017, rule 170: the bid security (EMD) is to be
// between two per cent and five per cent of the estimated value of the goods to
// be procured. Micro and small enterprises and recognised startups are exempt
// on furnishing proof; medium enterprises are not. (The rule 170 ceiling was
// restated by OM F.1/2/2022-PPD of 1 April 2022, which also set the refund
// clock below.)
//
// These are the band used to SANITY-CHECK an EMD amount you type in against the
// ABC you type in — never to assert what your EMD should be. Works contracts
// and state rules commonly differ, so the band is editable.
const (
	// DefaultEMDMinBasisPoints is 2% expressed in basis points (200 = 2.00%).
	DefaultEMDMinBasisPoints = 200
	// DefaultEMDMaxBasisPoints is 5% expressed in basis points (500 = 5.00%).
	DefaultEMDMaxBasisPoints = 500
)

// ---------- refund of bid security ----------
//
// GFR 2017 rule 170 as amended by OM F.1/2/2022-PPD of 1 April 2022: the bid
// security of unsuccessful bidders is to be returned at the earliest after
// expiry of the final bid validity and latest on or before the thirtieth day
// after the award of the contract; in a two-packet or two-stage procurement,
// within thirty days of the result of the first stage. The winning bidder's
// EMD is ordinarily returned or adjusted on furnishing the performance
// security.
//
// DefaultRefundDays is that outer limit. It is editable because state and works
// rules set their own period, and the user records the result date that the
// clock runs from.
const DefaultRefundDays = 30

// ---------- reminder tiers for a submission deadline ----------
//
// Days before a tender closes at which it escalates on the board. A public
// tender's notice period is short — often one to three weeks — so the defaults
// are tighter than a licence-renewal tool's. These are this tool's own
// convention, not a rule of any kind, and the user sets their own.
const (
	DefaultNoticeDays = 14
	DefaultWarnDays   = 7
	DefaultUrgentDays = 2
)

// MaxTierDays caps a tier so a mistyped figure cannot swallow the board.
const MaxTierDays = 3650

// WeekDays is the width of the "closes this week" window, inclusive of today.
const WeekDays = 7

// ---------- sanity caps ----------
const (
	// MaxTextLen caps every free-text field, so a pasted document cannot bloat
	// the data file.
	MaxTextLen = 1000
	// MaxChecklistItems caps one tender's bid-document checklist.
	MaxChecklistItems = 80
	// MaxTenders caps the register so a broken import cannot fill the disk.
	MaxTenders = 5000
	// MaxRefundDays caps the editable refund period at ten years.
	MaxRefundDays = 3650
	// MaxBasisPoints caps an editable band at 100% (10000 bp).
	MaxBasisPoints = 10000
)
