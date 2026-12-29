package tenders

import (
	"strings"
	"testing"
)

func TestCSVRoundTrip(t *testing.T) {
	r := New()
	tn := Tender{
		Ref: "GEM/2026/B/123", Portal: PortalGeM, Department: "PWD Div 2",
		Work:     "supply of bitumen",
		ABCPaise: 1000000000, // ₹1 crore
		EMD: EMD{
			Required: true, AmountPaise: 20000000, Instrument: InstrumentDD,
			InstrumentRef: "DD-998", PaidOn: MustParseDate("2026-01-01"),
		},
		Submission: Deadline{Date: MustParseDate("2026-01-20"), Minute: 900}, // 15:00
		PreBid:     Deadline{Date: MustParseDate("2026-01-10"), Minute: 660}, // 11:00
		Stage:      StageSubmitted,
	}
	if _, err := r.Put(tn); err != nil {
		t.Fatal(err)
	}

	var buf strings.Builder
	if err := WriteRegisterCSV(&buf, r); err != nil {
		t.Fatal(err)
	}

	got, warnings, err := ReadRegisterCSV(strings.NewReader(buf.String()))
	if err != nil {
		t.Fatalf("re-read failed: %v (warnings %v)", err, warnings)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 tender back, got %d", len(got))
	}
	g := got[0]
	if g.ABCPaise != 1000000000 {
		t.Errorf("ABC did not round-trip: got %d", g.ABCPaise)
	}
	if g.EMD.AmountPaise != 20000000 {
		t.Errorf("EMD amount did not round-trip: got %d", g.EMD.AmountPaise)
	}
	if g.Submission.TimeString() != "15:00" || g.PreBid.TimeString() != "11:00" {
		t.Errorf("deadline times did not round-trip: sub %q prebid %q", g.Submission.TimeString(), g.PreBid.TimeString())
	}
	if g.Portal != PortalGeM || g.Stage != StageSubmitted {
		t.Errorf("portal/stage did not round-trip: %q %q", g.Portal, g.Stage)
	}
}

// A damaged file must be refused loudly, not read as an empty register.
func TestCSVRefusesDamaged(t *testing.T) {
	if _, _, err := ReadRegisterCSV(strings.NewReader("")); err == nil {
		t.Error("an empty file should be refused")
	}
	if _, _, err := ReadRegisterCSV(strings.NewReader("foo,bar\n1,2\n")); err == nil {
		t.Error("a file with no ref/work column should be refused as not a register")
	}
	// Right header, but no readable row — an error, not a silent empty success.
	if _, _, err := ReadRegisterCSV(strings.NewReader("ref,work\n,\n")); err == nil {
		t.Error("a header with only blank rows should be an error, not empty success")
	}
}

// The money comma round-trip under import: a grouped amount in a cell parses,
// and a malformed one is warned about and does not silently become a wrong
// number (trap 25 at the import boundary).
func TestCSVMoneyParsing(t *testing.T) {
	good := "ref,work,abc_rupees,emd_rupees\nX,bid,\"15,00,000\",\"80,50\"\n"
	got, warnings, err := ReadRegisterCSV(strings.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ABCPaise != 150000000 {
		t.Errorf("grouped ABC should parse to 15,00,000 = 150000000 paise, got %d", got[0].ABCPaise)
	}
	// "80,50" is malformed: it must NOT become 805000 paise; it is warned and left 0.
	if got[0].EMD.AmountPaise != 0 {
		t.Errorf("malformed 80,50 must not be accepted as money, got %d paise", got[0].EMD.AmountPaise)
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "emd_rupees") {
			found = true
		}
	}
	if !found {
		t.Error("the malformed EMD amount should have produced a warning")
	}
}
