package modes

// Cap names a source that can hold a mode down.
type Cap string

// The three caps of SoT §39: the pack, the connector qualification tier and Trust policy.
const (
	CapPack   Cap = "PACK"
	CapTier   Cap = "TIER"
	CapPolicy Cap = "POLICY"
)

// Caps are the highest mode each source allows for one capability. The zero value of each is OFF, so a cap nobody gave allows nothing (fail closed): no source is ever read as "no limit".
//
// Hold says why the pack's cap is ASSISTED when that is because nobody can be handed a matter, and PackVersion which pack is loaded (`<pack id>@<version>`).
type Caps struct {
	Pack, Tier, Policy Mode
	Hold               HoldReason
	PackVersion        string
}

// Effective is the mode in force: the lowest of the request and the three caps. The second result names every cap that is below the request, in the order pack, tier, policy, so a cap is never
// silent. A request that is not one of the five modes is OFF.
func Effective(requested Mode, c Caps) (Mode, []Cap) {
	if !valid(requested) {
		requested = Off
	}
	got := requested
	var by []Cap
	for _, s := range [...]struct {
		name Cap
		m    Mode
	}{{CapPack, c.Pack}, {CapTier, c.Tier}, {CapPolicy, c.Policy}} {
		m := s.m
		if !valid(m) {
			m = Off
		}
		if m < requested {
			by = append(by, s.name)
		}
		got = min(got, m)
	}
	return got, by
}

// TierCap is the highest mode a connector's qualification allows (REQ-EXE-010, the tier gate of execution/connector): tier A dispatches autonomously, so GOVERNED; tier B dispatches only after a
// recorded approval, so ASSISTED; tier C never dispatches, and a missing, expired or unknown qualification allows no write, so SHADOW, the highest mode that dispatches none. The tier is the
// qualification record's and never a request's (INV-34); current is whether the record is unexpired at the caller's clock.
func TierCap(tier string, current bool) Mode {
	if !current {
		return Shadow
	}
	switch tier {
	case "A":
		return Governed
	case "B":
		return Assisted
	}
	return Shadow
}
