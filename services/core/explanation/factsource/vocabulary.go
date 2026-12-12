package factsource

// The pack's explanation vocabulary (A1151; pack data, schema packs/schemas/explanation_vocabulary.v1.json) gives the fact kinds, the unit the amount is told in and the word before an
// identifier's last digits. With the pack's units and locale formats (frompack.go) it makes a whole Config. A pack that lacks a part makes none, and the part is named. REQ-TST-006.

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The parts a pack can lack, as a GapError names them.
const (
	GapVocabulary    = "explanation_vocabulary"
	GapUnits         = "units"
	GapLocaleFormats = "locale_formats"
	GapSuffixWord    = "identifier_suffix_word"
)

// GapError says which part the pack does not have for the locale. It is an ErrConfig: no Config is made.
type GapError struct{ Gap string }

func (e *GapError) Error() string { return ErrConfig.Error() + ": the pack lacks " + e.Gap }

// Unwrap makes errors.Is(err, ErrConfig) true.
func (e *GapError) Unwrap() error { return ErrConfig }

// PackData is what a Config is made from: the verified bytes of the pack's vocabulary (nil when the manifest lists none), the pack's units and locale formats, and what the deployment
// and the pack's routing say about the zone and the team names. PackID is the loaded pack's, and the vocabulary must be its own.
type PackData struct {
	PackID        string
	Vocabulary    []byte
	Units         []contracts.PackV3UnitsItem
	LocaleFormats []contracts.PackV3LocaleFormatsItem
	Zone          *time.Location
	OwnerQueues   map[string]string
}

const maxWord = 40 // identifier_suffix_word of the schema

// ConfigFromPack makes the Config of one locale. Nothing is defaulted: a missing part is a GapError and anything else that does not hold is ErrConfig.
func ConfigFromPack(locale string, d PackData) (Config, error) {
	if len(d.Vocabulary) == 0 {
		return Config{}, &GapError{GapVocabulary}
	}
	var v contracts.ExplanationVocabularyV1
	if err := json.Unmarshal(d.Vocabulary, &v); err != nil || d.PackID == "" || v.PackId != d.PackID {
		return Config{}, ErrConfig
	}
	kinds, unit, err := kindsOf(v.FactKinds)
	if err != nil {
		return Config{}, err
	}
	if len(d.LocaleFormats) == 0 {
		return Config{}, &GapError{GapLocaleFormats}
	}
	formats, err := FormatsFromPack(locale, d.LocaleFormats)
	if err != nil {
		return Config{}, err
	}
	language, _, _ := strings.Cut(locale, "-")
	word, found := v.IdentifierSuffixWord[locale]
	if !found {
		word, found = v.IdentifierSuffixWord[language]
	}
	if !found {
		return Config{}, &GapError{GapSuffixWord}
	}
	if strings.TrimSpace(word) == "" || utf8.RuneCountInString(word) > maxWord {
		return Config{}, ErrConfig
	}
	formats.Suffix = word + " {digits}" // Validate refuses a word that holds a digit or a brace
	c := Config{Formats: formats, Kinds: kinds, Zone: d.Zone, OwnerQueues: d.OwnerQueues}
	if kinds.Amount != "" {
		if len(d.Units) == 0 {
			return Config{}, &GapError{GapUnits}
		}
		units, err := UnitsFromPack(d.Units)
		if err != nil {
			return Config{}, err
		}
		told, ok := units[unit]
		if !ok {
			return Config{}, ErrConfig
		}
		c.Units = map[string]Unit{unit: told} // an amount in another unit is not told
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// kindsOf puts each fact kind in its place. A place used twice, or a unit anywhere but on the amount, or an amount with none, is ErrConfig; Kinds.usable refuses a place left empty.
func kindsOf(items []contracts.ExplanationVocabularyV1FactKindsItem) (Kinds, string, error) {
	var k Kinds
	unit := ""
	places := map[contracts.ExplanationVocabularyV1FactKindsItemGrouping]*string{
		contracts.ExplanationVocabularyV1FactKindsItemGroupingSubjectAmount:           &k.Amount,
		contracts.ExplanationVocabularyV1FactKindsItemGroupingSubjectIdentifierSuffix: &k.Suffix,
		contracts.ExplanationVocabularyV1FactKindsItemGroupingSubjectTime:             &k.Time,
		contracts.ExplanationVocabularyV1FactKindsItemGroupingCaseReference:           &k.CaseRef,
		contracts.ExplanationVocabularyV1FactKindsItemGroupingCaseTeam:                &k.CaseTeam,
		contracts.ExplanationVocabularyV1FactKindsItemGroupingCaseCommittedTime:       &k.CaseClock,
	}
	for _, it := range items {
		place, known := places[it.Grouping]
		amount := it.Grouping == contracts.ExplanationVocabularyV1FactKindsItemGroupingSubjectAmount
		if !known || *place != "" || it.Id == "" || amount != (it.UnitRef != nil && *it.UnitRef != "") || (!amount && it.UnitRef != nil) {
			return Kinds{}, "", ErrConfig
		}
		*place = it.Id
		if amount {
			unit = *it.UnitRef
		}
	}
	if !k.usable() {
		return Kinds{}, "", ErrConfig
	}
	return k, unit, nil
}
