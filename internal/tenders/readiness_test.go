package tenders

import "testing"

// Risk 5: "ready to submit" is a strict claim. An empty checklist is never
// ready; an unticked item is never ready; and a required-but-unfurnished EMD is
// never ready — even when every document is ticked.
func TestReadinessIsStrict(t *testing.T) {
	// Empty checklist: not ready, and not 100%.
	r := ReadinessOf(Tender{EMD: EMD{Required: false}})
	if r.Ready || r.HasChecklist || r.Percent == 100 {
		t.Errorf("empty checklist must not be ready, got %+v", r)
	}

	// One item, unticked: not ready.
	r = ReadinessOf(Tender{Checklist: []ChecklistItem{{Text: "bid form"}}, EMD: EMD{Required: false}})
	if r.Ready {
		t.Errorf("an unticked item must not be ready, got %+v", r)
	}

	// All ticked, no EMD required: ready.
	r = ReadinessOf(Tender{Checklist: []ChecklistItem{{Text: "bid form", Done: true}}, EMD: EMD{Required: false}})
	if !r.Ready || r.Percent != 100 {
		t.Errorf("all ticked + no EMD want ready, got %+v", r)
	}

	// All documents ticked, but EMD required and not furnished: NOT ready.
	r = ReadinessOf(Tender{
		Checklist: []ChecklistItem{{Text: "bid form", Done: true}},
		EMD:       EMD{Required: true, AmountPaise: 20000000}, // no instrument, no paid date
	})
	if r.Ready || r.EMDReady {
		t.Errorf("required-but-unfurnished EMD must block ready, got %+v", r)
	}

	// EMD furnished: ready.
	r = ReadinessOf(Tender{
		Checklist: []ChecklistItem{{Text: "bid form", Done: true}},
		EMD:       EMD{Required: true, AmountPaise: 20000000, Instrument: InstrumentDD, PaidOn: MustParseDate("2026-01-01")},
	})
	if !r.Ready || !r.EMDReady {
		t.Errorf("furnished EMD + all ticked want ready, got %+v", r)
	}

	// Exempt EMD counts as in place.
	r = ReadinessOf(Tender{
		Checklist: []ChecklistItem{{Text: "bid form", Done: true}},
		EMD:       EMD{Required: true, Exempt: true},
	})
	if !r.Ready || !r.EMDReady {
		t.Errorf("exempt EMD + all ticked want ready, got %+v", r)
	}
}
