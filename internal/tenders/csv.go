package tenders

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The register exports and imports as one CSV, because a spreadsheet is where a
// small contractor already keeps a bid tracker, and a printed sheet is what
// goes to the site office. Import is the same shape as export so the file round
// trips. Money is written in plain rupees with two decimals and no grouping, so
// every amount this tool writes reads back through the same parser unchanged.
//
// Checklist ticks are NOT carried as ticks (only their counts, for reading): an
// imported tender comes in with no checklist, and the user re-adds the starter
// list if they want one. This is stated in the import report and the README.

var registerHeader = []string{
	"ref", "portal", "department", "work", "abc_rupees",
	"emd_required", "emd_exempt", "emd_exempt_basis", "emd_rupees",
	"emd_instrument", "emd_instrument_ref", "emd_paid_on", "emd_released_on", "emd_release_ref",
	"prebid_date", "prebid_time", "submission_date", "submission_time",
	"stage", "decided_on", "notes", "checklist_done", "checklist_total",
}

// WriteRegisterCSV writes the whole register.
func WriteRegisterCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	if err := out.Write(registerHeader); err != nil {
		return err
	}
	for _, t := range r.Tenders {
		readiness := ReadinessOf(t)
		row := []string{
			t.Ref,
			string(t.Portal),
			t.Department,
			t.Work,
			FormatPlain(t.ABCPaise),
			yesNo(t.EMD.Required),
			yesNo(t.EMD.Exempt),
			t.EMD.ExemptBasis,
			FormatPlain(t.EMD.AmountPaise),
			string(t.EMD.Instrument),
			t.EMD.InstrumentRef,
			t.EMD.PaidOn.String(),
			t.EMD.ReleasedOn.String(),
			t.EMD.ReleaseRef,
			t.PreBid.Date.String(),
			t.PreBid.TimeString(),
			t.Submission.Date.String(),
			t.Submission.TimeString(),
			string(t.Stage),
			t.DecidedOn.String(),
			t.Notes,
			strconv.Itoa(readiness.Done),
			strconv.Itoa(readiness.Total),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ReadRegisterCSV reads tenders back from the export shape. It returns the
// tenders it could read and a warning for each line it could not, rather than
// refusing the whole file for one bad cell. A file with no "ref" or "work"
// column is refused as not a register export, and a file with no readable row
// is an error, not an empty success — an empty result that read as "nothing to
// import" would be the dangerous kind of silent failure.
func ReadRegisterCSV(src io.Reader) ([]Tender, []string, error) {
	in := csv.NewReader(src)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true

	records, err := in.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("that does not read as a CSV file: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("the file is empty")
	}

	index := map[string]int{}
	for i, name := range records[0] {
		index[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := index["ref"]; !ok {
		if _, ok := index["work"]; !ok {
			return nil, nil, fmt.Errorf("the first line has neither a \"ref\" nor a \"work\" column, so this is not a tender register export")
		}
	}

	field := func(row []string, name string) string {
		i, ok := index[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	var out []Tender
	var warnings []string
	for n, row := range records[1:] {
		line := n + 2
		if isBlank(row) {
			continue
		}

		portal, err := ParsePortal(field(row, "portal"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — filed under Other", line, err))
			portal = PortalOther
		}
		stage, err := ParseStage(field(row, "stage"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — set to live", line, err))
			stage = StageLive
		}
		instrument, err := ParseInstrument(field(row, "emd_instrument"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — instrument left blank", line, err))
			instrument = InstrumentNone
		}

		abc := parseMoneyField(row, field, "abc_rupees", line, &warnings)
		emdAmt := parseMoneyField(row, field, "emd_rupees", line, &warnings)
		preBid := parseDeadlineField(row, field, "prebid_date", "prebid_time", line, &warnings)
		submission := parseDeadlineField(row, field, "submission_date", "submission_time", line, &warnings)
		paidOn := parseDateField(row, field, "emd_paid_on", line, &warnings)
		releasedOn := parseDateField(row, field, "emd_released_on", line, &warnings)
		decidedOn := parseDateField(row, field, "decided_on", line, &warnings)

		t := Tender{
			Ref:        field(row, "ref"),
			Portal:     portal,
			Department: field(row, "department"),
			Work:       field(row, "work"),
			ABCPaise:   abc,
			EMD: EMD{
				Required:      truthy(field(row, "emd_required")),
				Exempt:        truthy(field(row, "emd_exempt")),
				ExemptBasis:   field(row, "emd_exempt_basis"),
				AmountPaise:   emdAmt,
				Instrument:    instrument,
				InstrumentRef: field(row, "emd_instrument_ref"),
				PaidOn:        paidOn,
				ReleasedOn:    releasedOn,
				ReleaseRef:    field(row, "emd_release_ref"),
			},
			PreBid:     preBid,
			Submission: submission,
			Stage:      stage,
			DecidedOn:  decidedOn,
			Notes:      field(row, "notes"),
		}
		t.canonicalise()
		t.clamp()
		if err := t.Validate(); err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d skipped: %v", line, err))
			continue
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, warnings, fmt.Errorf("no tender on that file could be read")
	}
	return out, warnings, nil
}

func parseMoneyField(row []string, field func([]string, string) string, name string, line int, warnings *[]string) int64 {
	raw := field(row, name)
	paise, err := ParseRupees(raw)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("line %d: %v — %s left at 0", line, err, name))
		return 0
	}
	return paise
}

func parseDateField(row []string, field func([]string, string) string, name string, line int, warnings *[]string) Date {
	d, err := ParseDate(field(row, name))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("line %d: %v — %s left empty", line, err, name))
		return Date{}
	}
	return d
}

func parseDeadlineField(row []string, field func([]string, string) string, dateName, timeName string, line int, warnings *[]string) Deadline {
	d, err := ParseDeadline(field(row, dateName), field(row, timeName))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("line %d: %v — %s left empty", line, err, dateName))
		return Deadline{Minute: NoMinute}
	}
	return d
}

func isBlank(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "y", "true", "1":
		return true
	default:
		return false
	}
}
