package tenders

import "math"

// Readiness is how far one tender is from being ready to submit: how much of
// its bid-document checklist is ticked, and whether the earnest money is in
// place. It is deliberately strict — "ready" is a claim a contractor acts on,
// and a false "ready to submit" is exactly the failure this tool must not make.
type Readiness struct {
	Done        int      `json:"done"`
	Total       int      `json:"total"`
	Percent     int      `json:"percent"`
	Outstanding []string `json:"outstanding"`
	// HasChecklist is false when no documents have been listed at all. An empty
	// checklist is never "ready": there is nothing to have completed.
	HasChecklist bool `json:"hasChecklist"`
	// EMDReady is true when the earnest money is in place: furnished (an
	// instrument and a paid date recorded) or not required or exempt.
	EMDReady bool   `json:"emdReady"`
	EMDNote  string `json:"emdNote"`
	// Ready is true only when there IS a checklist, every item is ticked, and
	// the EMD is in place. It does not consider the clock — whether the tender
	// is still open is a separate question the board answers.
	Ready bool `json:"ready"`
}

// ReadinessOf counts one tender's checklist and checks its EMD.
func ReadinessOf(t Tender) Readiness {
	out := Readiness{
		Total:        len(t.Checklist),
		Outstanding:  []string{},
		HasChecklist: len(t.Checklist) > 0,
	}
	for _, item := range t.Checklist {
		if item.Done {
			out.Done++
			continue
		}
		out.Outstanding = append(out.Outstanding, item.Text)
	}
	if out.Total > 0 {
		out.Percent = int(math.Round(float64(out.Done) / float64(out.Total) * 100))
	}

	switch {
	case !t.EMD.Required:
		out.EMDReady, out.EMDNote = true, "no EMD required for this tender"
	case t.EMD.Exempt:
		out.EMDReady, out.EMDNote = true, "claimed exempt (MSE / startup) — attach your proof"
	case t.EMD.PaidOn.Zero() || t.EMD.Instrument == InstrumentNone:
		out.EMDReady, out.EMDNote = false, "EMD required but not yet furnished (record the instrument and paid date)"
	default:
		out.EMDReady, out.EMDNote = true, "EMD furnished"
	}

	out.Ready = out.HasChecklist && out.Done == out.Total && out.EMDReady
	return out
}
