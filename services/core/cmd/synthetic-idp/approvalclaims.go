package main

// The decision-bound claims of the approval token (A1773, A1756; TRU-15's adopted claim list, A1531; REQ-TRU-009; INV-25): the issuer binds a token to one decision and one packet and makes it single use. The
// decision's id, the approval packet's hash and the confirmation request's binding hash are given by the caller, who holds the decision; the `jti` is minted here, fresh for every token. The verifier of
// trust/approval reads all four; nothing calls it yet. Every value is SYNTHETIC.

import (
	"errors"
	"flag"
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

var (
	decisionID = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	sha256Hash = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
)

// jtiPrefix is the prefix of a minted token id (PERD 32.3).
const jtiPrefix = "jti"

// decisionFlags are the three values of one decision. All three are given, or none.
type decisionFlags struct {
	decision, packet, binding *string
}

func addDecisionFlags(fs *flag.FlagSet) decisionFlags {
	return decisionFlags{
		decision: fs.String("decision-id", "", "approval token only: the decision the approval is for (becomes decision_id), with -packet-hash and -binding-hash"),
		packet:   fs.String("packet-hash", "", "approval token only: the hash of the approval packet the approver was shown (becomes packet_hash)"),
		binding:  fs.String("binding-hash", "", "approval token only: the confirmation request's binding hash (becomes binding_hash)"),
	}
}

// given reports whether any of the three was set.
func (d decisionFlags) given() bool { return *d.decision != "" || *d.packet != "" || *d.binding != "" }

// check refuses a partial or malformed set, and any set on a token that is not an approval token.
func (d decisionFlags) check(approver bool) error {
	if !d.given() {
		return nil
	}
	if !approver {
		return errors.New("issue: -decision-id, -packet-hash and -binding-hash belong to the approver audience only")
	}
	if !decisionID.MatchString(*d.decision) || !sha256Hash.MatchString(*d.packet) || !sha256Hash.MatchString(*d.binding) {
		return errors.New("issue: -decision-id (dec_ and 2 to 32 letters or digits), -packet-hash and -binding-hash (sha256: and 64 of 0 to 9 and a to f) are all required together")
	}
	return nil
}

// add puts the four claims on an approval token, minting a fresh jti.
func (d decisionFlags) add(claims map[string]any, clk clock.Clock) error {
	if !d.given() {
		return nil
	}
	jti, err := ids.New(clk, nil).ID(jtiPrefix)
	if err != nil {
		return err
	}
	claims["jti"], claims["decision_id"], claims["packet_hash"], claims["binding_hash"] = jti, *d.decision, *d.packet, *d.binding
	return nil
}
