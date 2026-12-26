package packdoc

import "slices"

// readMinors are the minors of pack.v3 the core reads (AGENT-15; contracts/README.md): 3.0, and 3.1 with `handoff` and DELIVER_HANDOFF. The contract's pattern admits any number; a pack of another
// minor may mean something this core does not know, so every read refuses it, whatever its members. A new minor is added here with the code that reads it.
var readMinors = []string{noHandoffMinor, "3.1"}

func checkMinor(schemaVersion string) error {
	if !slices.Contains(readMinors, schemaVersion) {
		return errVersion
	}
	return nil
}
