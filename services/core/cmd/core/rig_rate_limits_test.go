package main

import trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"

// rigPack is the rigs' pack as far as the grant-issue rate count reads it (BEN-39 P7, A1675, A2200; SYNTHETIC): it declares no hourly rate for any capability, which is what the
// stories of these rigs (US18, EXE10) are about. They are a person's writes, which the hard rate does not count (A1726), so the count reads nothing for them either way. The recorder
// is never built without RateLimits (TestARecorderWithoutRateLimitsIsNotBuilt), so each rig gives it one, over this pack.
type rigPack struct{}

var _ trustport.RateLimits = rigPack{}

func (rigPack) RatePerPrincipalPerHour(string) (int, bool) { return 0, false }

// rigRateLimits is the RateLimits every rig of this package gives the recorder.
var rigRateLimits = trustport.OnePackLimits{Pack: rigPack{}}
