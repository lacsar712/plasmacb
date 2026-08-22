package matcher

func BankIDs(banks map[string]*CapBank) []string {
	out := make([]string, 0, len(banks))
	for id := range banks {
		out = append(out, id)
	}
	return out
}
