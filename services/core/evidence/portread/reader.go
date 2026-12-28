package portread

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
)

const prefix = "portread: "

var (
	recordRefRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	resourceKindRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	principalRe    = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	packIDRe       = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	sensitivityRe  = regexp.MustCompile(`^S[0-9]_[a-z][a-z0-9_]*$`)
	readByAllowed  = map[string]bool{"TRUST": true, "OUTCOME": true, "RESOLUTION": true, "EXECUTION_REVALIDATION": true}
)

// Source is what the pack's evidence-source descriptor says about one source, handed in by the caller. Nothing here comes from adapter code (SoT 14).
type Source struct {
	ID           string          // the PackId of the evidence-source
	Fact         string          // the fact the source is authoritative or corroborating for; empty only for Authority NONE
	Authority    layer.Authority // from the descriptor
	Limit        time.Duration   // freshness_sla_seconds
	Sensitivity  string          // from the descriptor, for example S3_financial_pii
	ResourceKind string          // the pack's resource kind for the thing read, <vertical>.<kind>
	// ReadCapability is the pack's read capability this source is read through, whose circuit guards the read (CAP-01, A1548). Required when the reader has Circuits.
	ReadCapability string
}

// Sources are the sources one transaction is read from. Finality is the source of the item made from the destination's answer, with no port of its own (A1250); with none the reader records
// no such item, and the composition refuses to start without one.
type Sources struct{ Primary, Switch, Destination, Finality Source }

// Recorder is the part of layer.Builder the reader uses.
type Recorder interface {
	Record(ctx context.Context, o layer.Observation) (layer.Item, error)
}

func (s Source) check() error {
	switch {
	case !packIDRe.MatchString(s.ID):
		return fmt.Errorf("%ssource id %q is not a pack id", prefix, s.ID)
	case !resourceKindRe.MatchString(s.ResourceKind):
		return fmt.Errorf("%ssource %s has resource kind %q, want <vertical>.<kind>", prefix, s.ID, s.ResourceKind)
	case !sensitivityRe.MatchString(s.Sensitivity):
		return fmt.Errorf("%ssource %s has sensitivity %q", prefix, s.ID, s.Sensitivity)
	case s.Limit <= 0:
		return fmt.Errorf("%ssource %s has no positive freshness window", prefix, s.ID)
	}
	switch s.Authority {
	case layer.AuthAuthoritative, layer.AuthCorroborating:
		if s.Fact == "" {
			return fmt.Errorf("%ssource %s is authoritative or corroborating for no fact", prefix, s.ID)
		}
	case layer.AuthNone:
	default:
		return fmt.Errorf("%ssource %s has unknown authority %q", prefix, s.ID, s.Authority)
	}
	return nil
}

func authorityClass(s Source) string {
	switch s.Authority {
	case layer.AuthAuthoritative:
		return "AUTHORITATIVE_FOR:" + s.Fact
	case layer.AuthCorroborating:
		return "CORROBORATING_FOR:" + s.Fact
	}
	return "NONE"
}
