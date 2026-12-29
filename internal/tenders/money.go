package tenders

import (
	"fmt"
	"strings"
)

// Money in this tool is always an integer number of paise. A tender's estimated
// cost (the ABC) and its earnest-money deposit run to lakhs and crores of
// rupees, and pricing a 2%-to-5% bid-security band against them in binary
// floating point would drift; paise as int64 is exact to well past any figure a
// government tender carries.
//
// One rupee is 100 paise. The unit is named in the data model (every money
// field is *Paise), stated in the interface, and never mixed with rupees in
// arithmetic.

// MaxPaise caps a money field at 100,000 crore (one lakh crore), far above any
// real tender and low enough that a slipped digit is caught rather than stored.
const MaxPaise int64 = 100_000 * 1_00_00_000 * 100

// ParseRupees reads a rupee amount typed by a person and returns paise.
//
// It accepts a plain number (1500000 or 1500000.50), an international-grouped
// number (1,500,000.50) and an Indian-grouped number (15,00,000.50), and it
// refuses anything else — including a decimal comma (80,50) or a misplaced
// group (1,00,00) — rather than silently dropping the commas and turning
// 15,00,000 into 1500000 or 80,50 into 8050. Up to two decimal places are
// taken (paise); more is refused rather than rounded away, so no money is lost
// without the typist being told.
func ParseRupees(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	// A leading rupee sign or "Rs"/"INR" is tolerated and dropped.
	s = strings.TrimSpace(strings.TrimPrefix(s, "₹"))
	for _, p := range []string{"INR", "Rs.", "Rs", "rs"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, p))
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is a negative amount; a tender value or deposit cannot be negative", raw)
	}

	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
	}
	if intPart == "" {
		intPart = "0"
	}

	if err := checkGrouping(intPart); err != nil {
		return 0, fmt.Errorf("%q is not a well-formed amount: %w", raw, err)
	}
	digits := strings.ReplaceAll(intPart, ",", "")

	var rupees int64
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%q is not a number", raw)
		}
		rupees = rupees*10 + int64(c-'0')
		if rupees > MaxPaise/100 {
			return 0, fmt.Errorf("%q is larger than this tool holds (up to %s)", raw, FormatRupees(MaxPaise))
		}
	}

	var paise int64
	switch {
	case fracPart == "":
		paise = 0
	case len(fracPart) == 1:
		if fracPart[0] < '0' || fracPart[0] > '9' {
			return 0, fmt.Errorf("%q has a decimal part that is not a number", raw)
		}
		paise = int64(fracPart[0]-'0') * 10
	case len(fracPart) == 2:
		for i := 0; i < 2; i++ {
			if fracPart[i] < '0' || fracPart[i] > '9' {
				return 0, fmt.Errorf("%q has a decimal part that is not a number", raw)
			}
			paise = paise*10 + int64(fracPart[i]-'0')
		}
	default:
		return 0, fmt.Errorf("%q has more than two decimal places; enter rupees and paise only", raw)
	}

	total := rupees*100 + paise
	if total > MaxPaise {
		return 0, fmt.Errorf("%q is larger than this tool holds (up to %s)", raw, FormatRupees(MaxPaise))
	}
	return total, nil
}

// checkGrouping accepts digits with no commas, or digits grouped in exactly one
// recognised style: international (last group and every middle group three
// digits) or Indian (last group three digits, every group before it two). The
// first group is one to three digits. A group of the wrong length — the trap
// that turns 80,50 into 8050 and 1,00,00 into 10000 — is refused.
func checkGrouping(intPart string) error {
	if intPart == "" {
		return fmt.Errorf("it has no digits")
	}
	if !strings.Contains(intPart, ",") {
		return allDigits(intPart)
	}
	groups := strings.Split(intPart, ",")
	n := len(groups)
	for _, g := range groups {
		if err := allDigits(g); err != nil {
			return err
		}
	}
	last := groups[n-1]
	if len(last) != 3 {
		return fmt.Errorf("the last group %q should be three digits", last)
	}
	first := groups[0]
	if len(first) < 1 || len(first) > 3 {
		return fmt.Errorf("the first group %q should be one to three digits", first)
	}
	middle := groups[1 : n-1] // groups between the first and the last
	if len(middle) == 0 {
		// Two groups, e.g. 1,500 or 15,000 — the first-group check above is enough.
		return nil
	}
	allThree, allTwo := true, true
	for _, g := range middle {
		if len(g) != 3 {
			allThree = false
		}
		if len(g) != 2 {
			allTwo = false
		}
	}
	if !allThree && !allTwo {
		return fmt.Errorf("the grouping is neither international (1,000,000) nor Indian (10,00,000)")
	}
	return nil
}

func allDigits(s string) error {
	if s == "" {
		return fmt.Errorf("it has an empty group")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return fmt.Errorf("%q is not all digits", s)
		}
	}
	return nil
}

// FormatRupees renders paise as a rupee amount with Indian digit grouping and a
// rupee sign, e.g. ₹15,00,000.00 — for display only.
func FormatRupees(paise int64) string {
	return "₹" + groupIndian(paise)
}

// FormatPlain renders paise as a plain rupee amount with two decimals and no
// grouping — 1500000.00 — for a form pre-fill or a CSV cell, so the value this
// tool writes reads back through ParseRupees unchanged.
func FormatPlain(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	out := fmt.Sprintf("%d.%02d", paise/100, paise%100)
	if neg {
		out = "-" + out
	}
	return out
}

func groupIndian(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	rupees := paise / 100
	frac := paise % 100
	digits := fmt.Sprintf("%d", rupees)

	var grouped string
	if len(digits) <= 3 {
		grouped = digits
	} else {
		head := digits[:len(digits)-3]
		tail := digits[len(digits)-3:]
		// Group the head in twos, from the right.
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		grouped = strings.Join(parts, ",") + "," + tail
	}
	out := fmt.Sprintf("%s.%02d", grouped, frac)
	if neg {
		out = "-" + out
	}
	return out
}
