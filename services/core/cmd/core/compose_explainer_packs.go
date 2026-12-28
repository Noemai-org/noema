package main

// The explainer's facts for the packs of a tenant's set other than the one the explainer was configured from (A1649). The facts of an outcome use the fact kinds of the pack that owns the
// outcome: the configured pack's source answers its own outcomes, and a source built here from each other pack's own vocabulary answers that pack's (the vocabulary, the locale formats and the
// outcome ids are the pack's data and nothing here names a pack, a kind or an outcome, INV-14). A decision's outcome that no source owns is blocked by the explainer as before.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// vocabularyMember is the name of a verified pack's explanation vocabulary among the members of its set (A1151).
const vocabularyMember = "explanation_vocabulary"

// subjectIdentifier gives the facts of a resolved subject that no candidate read holds: the identifier suffix of the subject's own reference, as the pack's vocabulary names and words it. The
// reference is the one the admitted intent resolved and Trust verified for the session's principal, so the fact is KNOWN; no amount and no time is made from it (they are unknowns).
type subjectIdentifier struct {
	cfg   factsource.Config
	label string
	clk   clock.Clock
}

var _ rowreader.Movements = subjectIdentifier{}

func (s subjectIdentifier) MovementFacts(_ context.Context, _ string, ref contracts.CommonV1ResourceRef) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error) {
	_, id, found := cutLast(string(ref), ':')
	if !found {
		id = string(ref)
	}
	f, u := factsource.MovementFacts(s.cfg, factsource.Movement{AccountRef: id, Status: contracts.EnumsV1FactStatusKNOWN}, s.clk.Now(), s.label)
	return f, u, nil
}

func cutLast(s string, sep byte) (string, string, bool) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == sep {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// extraSources builds one facts source for each pack of the tenants' sets whose pack id is not primaryID and that carries an explanation vocabulary. A pack with none adds none. Each pack is
// read once, from the members the loader verified (never read a second time), under the ref it is bound by.
func extraSources(sets map[string]packset.Set, primaryID, locale string, zone *time.Location, base rowreader.Config, reader rowreader.RowsReader, locales rowreader.Locales, clk clock.Clock) ([]explanation.FactsSource, error) {
	owner := map[string]packset.Set{}
	var refs []string
	for _, set := range sets {
		for _, l := range set.Loaded() {
			if _, seen := owner[l.Ref]; !seen {
				owner[l.Ref] = set
				refs = append(refs, l.Ref)
			}
		}
	}
	sort.Strings(refs)
	var out []explanation.FactsSource
	for _, ref := range refs {
		set := owner[ref]
		vocab, ok := set.Member(ref, vocabularyMember)
		if !ok {
			continue
		}
		raw, ok := set.Member(ref, "pack")
		if !ok {
			return nil, errors.New("cmd/core: a pack of a set has no pack document")
		}
		var doc struct {
			PackID        string                              `json:"pack_id"`
			Units         []contracts.PackV3UnitsItem         `json:"units"`
			LocaleFormats []contracts.PackV3LocaleFormatsItem `json:"locale_formats"`
			Outcomes      []struct {
				ID string `json:"outcome_id"`
			} `json:"outcome_definitions"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("cmd/core: a pack of a set cannot be read")
		}
		if doc.PackID == "" || doc.PackID == primaryID {
			continue
		}
		cfg, err := factsource.ConfigFromPack(locale, factsource.PackData{PackID: doc.PackID, Vocabulary: vocab, Units: doc.Units, LocaleFormats: doc.LocaleFormats, Zone: zone, OwnerQueues: map[string]string{}})
		if err != nil {
			return nil, errors.New("cmd/core: the fact kinds or locale formats of a pack of a set cannot be used")
		}
		advice, err := adviceOfPack(raw) // REQ-RES-003: the pack's own; a pack that lists none advises nothing
		if err != nil {
			return nil, err
		}
		opens, err := archetypesOf(raw)
		if err != nil {
			return nil, err
		}
		c := rowreader.Config{Facts: cfg, Advice: advice, Label: base.Label, CaseCapability: opens[opensTarget], OpensNoTarget: opens[opensTarget] == "", QueueParam: base.QueueParam, Locales: base.Locales, ExplainsByVerdict: base.ExplainsByVerdict, Outcomes: map[string]bool{}}
		for _, o := range doc.Outcomes {
			c.Outcomes[o.ID] = true
		}
		src, err := rowreader.NewSource(c, reader, subjectIdentifier{cfg: cfg, label: base.Label, clk: clk}, locales, clk)
		if err != nil {
			return nil, errors.New("cmd/core: the facts source of a pack of a set is not configured")
		}
		out = append(out, src)
	}
	return out, nil
}

// routedFacts asks each source in turn and takes the first that does not say the outcome is another pack's. The first source also answers the REJECT question (the configured pack's).
type routedFacts []explanation.FactsSource

var (
	_ explanation.FactsSource  = routedFacts(nil)
	_ explanation.RejectFacts  = routedFacts(nil)
	_ explanation.VerdictFacts = routedFacts(nil)
)

func (r routedFacts) Facts(ctx context.Context, s explanation.Subject, decisionID string) (contracts.ExplanationFactsV3, error) {
	f, _, err := r.FactsAndVerdicts(ctx, s, decisionID)
	return f, err
}

// FactsAndVerdicts is Facts with the verdicts of the same read. A source that gives none answers with no verdict, so nothing is said to be verified on its word.
func (r routedFacts) FactsAndVerdicts(ctx context.Context, s explanation.Subject, decisionID string) (f contracts.ExplanationFactsV3, vs []contracts.EnumsV1Verdict, err error) {
	err = rowreader.ErrOtherOutcome
	for _, src := range r {
		if with, ok := src.(explanation.VerdictFacts); ok {
			f, vs, err = with.FactsAndVerdicts(ctx, s, decisionID)
		} else {
			vs = nil
			f, err = src.Facts(ctx, s, decisionID)
		}
		if !errors.Is(err, rowreader.ErrOtherOutcome) {
			return f, vs, err
		}
	}
	return contracts.ExplanationFactsV3{}, nil, err
}

func (r routedFacts) ExplainsReject(ctx context.Context, s explanation.Subject, decisionID string) (bool, error) {
	if len(r) == 0 {
		return false, nil
	}
	asker, ok := r[0].(explanation.RejectFacts)
	if !ok {
		return false, nil
	}
	return asker.ExplainsReject(ctx, s, decisionID)
}
