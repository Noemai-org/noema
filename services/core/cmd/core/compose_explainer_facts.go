package main

// The explainer's facts source, made from the pack (A1151, A1152, A1173; REQ-EXP-002; INV-14, AGENT-04, AGENT-16): the fact kinds and the suffix word are the vocabulary the manifest pins,
// the units and the locale formats are the pack document's own, and the zone is the explainer's setting. Nothing here names a kind, a unit or a word. A part the pack does not carry is a
// named gap (factsGapOf), never an error and never a stand-in.

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// factsFromVerified is explainerSeams.Facts over the one verified load of the pack. The locale is the pack's default one (firstLocaleOfPack) until the tenant's bound locale is read
// (A1174); the team names are not in the pack yet, so a case's team is an unknown that says so (OwnerQueues is empty).
func factsFromVerified(src VerifiedSource) func(Env, []byte, *time.Location) (factsource.Config, error) {
	return func(env Env, pack []byte, zone *time.Location) (factsource.Config, error) {
		if src == nil {
			return factsource.Config{}, &factsource.GapError{Gap: factsource.GapVocabulary}
		}
		v, err := src(env)
		if err != nil {
			return factsource.Config{}, factsource.ErrConfig
		}
		locale, ok := firstLocaleOfPack(pack)
		if !ok {
			return factsource.Config{}, factsource.ErrConfig
		}
		var doc struct {
			PackID        string                              `json:"pack_id"`
			Units         []contracts.PackV2UnitsItem         `json:"units"`
			LocaleFormats []contracts.PackV2LocaleFormatsItem `json:"locale_formats"`
		}
		if json.Unmarshal(pack, &doc) != nil { // a pack document of another major carries neither member in this shape: both are then named gaps
			return factsource.Config{}, factsource.ErrConfig
		}
		return factsource.ConfigFromPack(locale, factsource.PackData{PackID: doc.PackID, Vocabulary: v.ExplanationVocabulary, Units: doc.Units, LocaleFormats: doc.LocaleFormats,
			Zone: zone, OwnerQueues: map[string]string{}})
	}
}

// factsGapOf is the /readyz line of a part the pack lacks: fixed text with no value.
func factsGapOf(err error) (string, bool) {
	var g *factsource.GapError
	if errors.As(err, &g) {
		return "explainer: the pack lacks " + g.Gap, true
	}
	return "", false
}
