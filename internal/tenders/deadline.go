package tenders

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Deadline is a tender event that has a cut-off: a submission closing or a
// pre-bid meeting. It is a calendar day and, where known, a time of day on that
// day. A government tender closes at a stated minute — "bids open until 15:00
// on 20 January" — and treating that as end-of-day is how a contractor is told
// a tender is still open on the afternoon it actually shut. So the time is kept
// separate and the closing instant is formed from both.
//
// When the time is NOT recorded, the tool refuses to pretend: on the closing
// day it reports that the closing time is unknown and tells the user to check
// the portal, rather than showing a confident countdown or a confident "closed".
type Deadline struct {
	Date Date `json:"date"`
	// Minute is minutes past midnight local time (0..1439), or -1 when no time
	// was recorded. Kept as minutes, not a string, so comparison is unambiguous.
	Minute int `json:"minute"`
}

// NoMinute marks a deadline whose time of day was not recorded.
const NoMinute = -1

// NewDeadline builds a deadline from a date and an "HH:MM" time, treating an
// empty time as not recorded.
func ParseDeadline(dateRaw, timeRaw string) (Deadline, error) {
	d, err := ParseDate(dateRaw)
	if err != nil {
		return Deadline{}, err
	}
	m, err := parseMinute(timeRaw)
	if err != nil {
		return Deadline{}, err
	}
	if d.Zero() {
		// No date: the time alone means nothing and is dropped.
		return Deadline{Minute: NoMinute}, nil
	}
	return Deadline{Date: d, Minute: m}, nil
}

func parseMinute(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return NoMinute, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 || allDigits(parts[0]) != nil || allDigits(parts[1]) != nil {
		return NoMinute, fmt.Errorf("%q is not a time in HH:MM form", raw)
	}
	h, m := atoi(parts[0]), atoi(parts[1])
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return NoMinute, fmt.Errorf("%q is not a time of day (use 00:00 to 23:59)", raw)
	}
	return h*60 + m, nil
}

// HasTime reports whether a time of day was recorded.
func (d Deadline) HasTime() bool { return d.Minute >= 0 && d.Minute <= 1439 }

// Zero reports whether no date was recorded.
func (d Deadline) Zero() bool { return d.Date.Zero() }

// TimeString renders the time of day as HH:MM, or "" when none was recorded.
func (d Deadline) TimeString() string {
	if !d.HasTime() {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", d.Minute/60, d.Minute%60)
}

// Instant is the closing moment in the given location, and whether it is known.
// It is known only when both the date and the time of day were recorded.
func (d Deadline) Instant(loc *time.Location) (time.Time, bool) {
	if d.Zero() || !d.HasTime() {
		return time.Time{}, false
	}
	return time.Date(d.Date.Year, d.Date.Month, d.Date.Day, d.Minute/60, d.Minute%60, 0, 0, loc), true
}

// DeadlineLevel is how a submission deadline stands as of a moment.
type DeadlineLevel string

const (
	// DLNone: no date recorded. Not safe to treat as anything; surfaces loudly.
	DLNone DeadlineLevel = "none"
	// DLClosed: the cut-off has passed.
	DLClosed DeadlineLevel = "closed"
	// DLTimeUnknown: the closing day is today but no closing time was recorded,
	// so the tool can say neither "open" nor "closed" with confidence.
	DLTimeUnknown DeadlineLevel = "timeUnknown"
	DLUrgent      DeadlineLevel = "urgent"
	DLWarn        DeadlineLevel = "warn"
	DLNotice      DeadlineLevel = "notice"
	DLOpen        DeadlineLevel = "open"
)

// DeadlineStatus is the verdict on one deadline as of one moment.
type DeadlineStatus struct {
	Level    DeadlineLevel `json:"level"`
	DaysLeft int           `json:"daysLeft"`
	// MinutesLeft is set only when the deadline is today and its time is known;
	// it is how many minutes remain to the cut-off.
	MinutesLeft int    `json:"minutesLeft"`
	HasMinutes  bool   `json:"hasMinutes"`
	Label       string `json:"label"`
	Colour      string `json:"colour"`
}

// Tiers are the escalating day thresholds before a deadline.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultTiers is 14, 7 and 2 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Normalise clamps each tier into range and sorts them widest-first, so a user
// who types 2, 7, 14 means the same as 14, 7, 2 and no reminder is lost.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the tiers widest-first, for the interface.
func (t Tiers) Days() []int {
	n := t.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// StatusOf is the whole deadline rule, and the only place it is written.
//
// The cut-off is an instant: a tender is open up to the stated minute of the
// closing day and closed from that minute on. Where no closing time was
// recorded, a past day is closed (the whole day is gone) but the closing day
// itself is "time unknown" — the tool will not guess the minute in either
// direction. Where no date was recorded at all, the deadline is "none" and the
// board shows it as needing a date, never as nothing-to-do.
func StatusOf(d Deadline, now time.Time, tiers Tiers) DeadlineStatus {
	if d.Zero() {
		return DeadlineStatus{Level: DLNone, Label: "closing date not recorded", Colour: "amber"}
	}
	t := tiers.Normalise()
	today := DateOf(now)

	if instant, ok := d.Instant(now.Location()); ok {
		if !now.Before(instant) {
			return DeadlineStatus{Level: DLClosed, DaysLeft: DaysBetween(today, d.Date), Label: "closed", Colour: "red"}
		}
		if d.Date.Equal(today) {
			mins := int(instant.Sub(now).Minutes())
			return DeadlineStatus{
				Level: DLUrgent, DaysLeft: 0, MinutesLeft: mins, HasMinutes: true,
				Label: closingTodayLabel(mins, d.TimeString()), Colour: "red",
			}
		}
	} else {
		// No closing time recorded.
		if d.Date.Before(today) {
			return DeadlineStatus{Level: DLClosed, DaysLeft: DaysBetween(today, d.Date), Label: "closed (its day has passed)", Colour: "red"}
		}
		if d.Date.Equal(today) {
			return DeadlineStatus{Level: DLTimeUnknown, DaysLeft: 0, Label: "closes today — closing time not recorded, check the portal", Colour: "red"}
		}
	}

	left := DaysBetween(today, d.Date)
	switch {
	case left <= t.UrgentDays:
		return DeadlineStatus{Level: DLUrgent, DaysLeft: left, Label: leftLabel(left), Colour: "red"}
	case left <= t.WarnDays:
		return DeadlineStatus{Level: DLWarn, DaysLeft: left, Label: leftLabel(left), Colour: "amber"}
	case left <= t.NoticeDays:
		return DeadlineStatus{Level: DLNotice, DaysLeft: left, Label: leftLabel(left), Colour: "amber"}
	default:
		return DeadlineStatus{Level: DLOpen, DaysLeft: left, Label: leftLabel(left), Colour: "green"}
	}
}

// Closed reports whether a deadline has certainly passed. A closing day with no
// recorded time is NOT certainly closed, so it returns false — the tool must
// not drop a tender as finished on a guess.
func (s DeadlineStatus) Closed() bool { return s.Level == DLClosed }

func closingTodayLabel(mins int, hhmm string) string {
	switch {
	case mins >= 120:
		return fmt.Sprintf("closes today at %s (%d hours left)", hhmm, mins/60)
	case mins >= 60:
		return fmt.Sprintf("closes today at %s (just over an hour left)", hhmm)
	case mins > 1:
		return fmt.Sprintf("closes today at %s (%d minutes left)", hhmm, mins)
	default:
		return fmt.Sprintf("closes today at %s (under a minute left)", hhmm)
	}
}

func leftLabel(days int) string {
	switch {
	case days == 0:
		return "closes today"
	case days == 1:
		return "closes tomorrow (1 day)"
	default:
		return fmt.Sprintf("%d days left", days)
	}
}
