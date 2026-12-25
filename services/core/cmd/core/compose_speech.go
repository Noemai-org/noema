package main

import "github.com/Noemai-org/noema/services/core/platform/packload"

// speechThresholdOf is the pack's speech confidence threshold in basis points (AMB-04, A1970, REQ-AMB-007; AGENT-16). The core holds no value of its own. A pack that pins no limits file, or whose trust
// limits state no threshold, gives 0, and the Interpreter then treats no speech as heard well: every spoken turn is asked about. Limits that are pinned and cannot be read are an error (INV-16).
func speechThresholdOf(pack []byte, limits map[string][]byte) (int, error) {
	if len(limits) == 0 {
		return 0, nil
	}
	l, _, err := trustLimitsOf(packload.Pack{Pack: pack, Limits: limits})
	if err != nil {
		return 0, err
	}
	bp, set, err := l.SpeechConfidenceThresholdBP()
	if err != nil || !set {
		return 0, err
	}
	return bp, nil
}
