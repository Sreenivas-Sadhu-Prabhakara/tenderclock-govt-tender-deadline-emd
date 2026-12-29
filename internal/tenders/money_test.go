package tenders

import "testing"

func TestParseRupees(t *testing.T) {
	ok := []struct {
		in    string
		paise int64
	}{
		{"", 0},
		{"0", 0},
		{"1500000", 150000000},
		{"1500000.50", 150000050},
		{"1500000.5", 150000050},
		{"1500000.05", 150000005},
		{"1,500,000", 150000000},    // international grouping
		{"15,00,000", 150000000},    // Indian grouping, same value
		{"1,00,00,000", 1000000000}, // one crore
		{"1,000,000.00", 100000000}, // international with decimals
		{"₹15,00,000", 150000000},   // rupee sign tolerated
		{"Rs 2,00,000", 20000000},   // Rs prefix tolerated
		{"100", 10000},
		{"1,500", 150000}, // two groups, thousands
	}
	for _, c := range ok {
		got, err := ParseRupees(c.in)
		if err != nil {
			t.Errorf("ParseRupees(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.paise {
			t.Errorf("ParseRupees(%q) = %d paise, want %d", c.in, got, c.paise)
		}
	}
}

// TestParseRupeesRejectsMalformed covers trap 25: a comma must be a well-formed
// thousands/lakh separator, never silently stripped. 80,50 is not 8050.
func TestParseRupeesRejectsMalformed(t *testing.T) {
	bad := []string{
		"80,50",       // decimal comma / wrong last group — must NOT become 8050
		"1,00,00",     // last group two digits — must NOT become 10000
		"1,5",         // last group one digit
		"1,2345",      // last group four digits
		"15,0,000",    // middle group one digit
		"1,500,00",    // last group two digits
		"-5000",       // negative
		"1500000.123", // three decimal places
		"abc",
		"1,00,00,00", // last group two digits (would be mistaken for crore)
		"12,,000",    // empty group
	}
	for _, in := range bad {
		if got, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) should have been refused, got %d paise", in, got)
		}
	}
}

func TestMoneyRoundTrip(t *testing.T) {
	// Every amount the tool writes with FormatPlain must read back unchanged —
	// the round-trip trap: a pre-fill the tool's own parser then rejects.
	for _, paise := range []int64{0, 5, 50, 100, 150000050, 1000000000, 123456789} {
		got, err := ParseRupees(FormatPlain(paise))
		if err != nil {
			t.Fatalf("FormatPlain(%d)=%q did not round-trip: %v", paise, FormatPlain(paise), err)
		}
		if got != paise {
			t.Errorf("round-trip of %d paise via %q gave %d", paise, FormatPlain(paise), got)
		}
	}
	// And a grouped display value also parses back (Indian grouping).
	got, err := ParseRupees(FormatRupees(1000000000)[len("₹"):])
	if err != nil || got != 1000000000 {
		t.Errorf("FormatRupees display did not round-trip: got %d err %v", got, err)
	}
}

func TestFormatRupeesIndianGrouping(t *testing.T) {
	cases := map[int64]string{
		0:          "₹0.00",
		10000:      "₹100.00",
		150000000:  "₹15,00,000.00",
		1000000000: "₹1,00,00,000.00",
		150000050:  "₹15,00,000.50",
	}
	for paise, want := range cases {
		if got := FormatRupees(paise); got != want {
			t.Errorf("FormatRupees(%d) = %q, want %q", paise, got, want)
		}
	}
}
