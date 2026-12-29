package tenders

// StarterChecklist is a generic list of documents an e-tender bid commonly
// asks for, offered as a STARTING POINT the user edits for the tender in front
// of them. It is not a prescribed list and not specific to any portal: every
// tender's notice-inviting-tender sets its own requirements, and the user adds,
// removes and renames these to match. Nothing here carries a legal value.
func StarterChecklist() []string {
	return []string{
		"Earnest money deposit (EMD) furnished / exemption proof attached",
		"Tender fee / document cost paid",
		"Bid form and declarations signed",
		"GST registration certificate",
		"PAN card",
		"Udyam / MSME registration (if claiming exemption or preference)",
		"Firm / incorporation documents (partnership deed, GST, etc.)",
		"Past-experience / completion certificates",
		"Turnover and financial statements / CA certificate",
		"Technical specifications compliance sheet",
		"Price bid / BOQ filled",
		"Digital signature certificate (DSC) ready",
		"No-deviation / integrity declaration",
	}
}

// NewStarterChecklist builds the starter list as unticked checklist items.
func NewStarterChecklist() []ChecklistItem {
	src := StarterChecklist()
	out := make([]ChecklistItem, 0, len(src))
	for _, text := range src {
		out = append(out, ChecklistItem{Text: text})
	}
	return out
}
