package main

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/labeller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// errLabelFormat is the one refusal of a pack whose times and amounts cannot be written locally. It names no value.
var errLabelFormat = errors.New("cmd/core: the pack states no usable zone, locale format or unit pattern")

// labelLocalOf reads how a candidate label writes a time and an amount from the pack (AMB-02; A1972; REQ-AMB-004; INV-14, AGENT-16): the pack's zone, its locale format and its units, with the
// parser the explanations use, so a question and an answer write the same figure the same way. A pack with more than one locale format is refused, as no locale is bound where the labels are
// made and a first one is never taken; so is a pack that lacks any of the three.
func labelLocalOf(pack []byte, clk clock.Clock) (labeller.Local, error) {
	var doc struct {
		Zone          string                              `json:"tenant_zone"`
		Units         []contracts.PackV3UnitsItem         `json:"units"`
		LocaleFormats []contracts.PackV3LocaleFormatsItem `json:"locale_formats"`
	}
	if json.Unmarshal(pack, &doc) != nil || doc.Zone == "" || len(doc.LocaleFormats) != 1 || clk == nil {
		return labeller.Local{}, errLabelFormat
	}
	zone, err := time.LoadLocation(doc.Zone)
	if err != nil {
		return labeller.Local{}, errLabelFormat
	}
	parts, err := factsource.PartsFromPack(doc.LocaleFormats[0].Locale, doc.LocaleFormats)
	if err != nil {
		return labeller.Local{}, errLabelFormat
	}
	units, err := factsource.UnitsFromPack(doc.Units)
	if err != nil {
		return labeller.Local{}, errLabelFormat
	}
	marks := make(map[string]string, len(units))
	for code, u := range units {
		marks[code] = u.MinorMark()
	}
	return labeller.Local{Zone: zone, Day: parts.Day, DayOtherYear: parts.DayOtherYear, Clock: parts.Clock, GroupSeparator: parts.GroupSeparator, GroupSize: parts.GroupSize, MinorMark: marks, Now: clk.Now}, nil
}
