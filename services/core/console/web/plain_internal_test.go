package web

// UI-08 (REQ-UI-003; AGENT-13; SR and EL on noema#1774, the same rule on the capabilities text of noema#1828): the words the capabilities screen shows from a pack follow the shared digit-run rule:
// five digits of any script joined by any separators are a run, so a grouped number is not shown. SYNTHETIC.

import "testing"

func TestAPackTextWithAGroupedNumberIsNeverShown(t *testing.T) {
	for name, text := range map[string]string{
		"spaces":       "Pay Card 4111 1111 1111 1111",
		"dashes":       "Pay 4111-1111-1111-1111",
		"dots":         "Pay 4111.1111.1111.1111",
		"arabic-indic": "Pay \u0664\u0661\u0661\u0661 \u0661\u0661\u0661\u0661",
		"fullwidth":    "Pay \uff14\uff11\uff11\uff11\uff11",
	} {
		if got := plain(text, "fallback"); got != "fallback" {
			t.Errorf("%s: %q is shown as %q", name, text, got)
		}
	}
	if got := plain("Adjusts a limit up to 1234", "fallback"); got == "fallback" {
		t.Errorf("a text with four digits is refused")
	}
}
