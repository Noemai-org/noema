package main

import "encoding/json"

// settledFlags gives the ambiguity flags a person's choice of a reference settles, from the pack that declares the intent (A1969): the ones the pack's Understanding raises when its ranking could not
// settle the reference (`understanding.state_flags`). A pack that states none settles none, so the question is asked again, never skipped. No flag is named here (INV-14).
func settledFlags(packs *packRegistry) func(tenantID, intentNode string) []string {
	return func(tenantID, intentNode string) []string {
		parts, ok := packs.PartsOf(tenantID, intentNode)
		if !ok {
			return nil
		}
		var pack struct {
			Understanding struct {
				StateFlags map[string]string `json:"state_flags"`
			} `json:"understanding"`
		}
		if json.Unmarshal(parts.Pack, &pack) != nil {
			return nil
		}
		flags := make([]string, 0, len(pack.Understanding.StateFlags))
		for _, f := range pack.Understanding.StateFlags {
			flags = append(flags, f)
		}
		return flags
	}
}
