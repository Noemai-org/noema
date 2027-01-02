package recorder

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
)

// ErrPacket is a request whose approval packet cannot be built or stored. The decision then fails whole (record first, EC-E16): no CONFIRM is recorded without the packet its approver must be
// shown, so no approval can ever be given for a packet nobody built (A1337; REQ-TRU-015; INV-25).
var ErrPacket = errors.New("recorder: the approval packet cannot be built")

// builtPacket is a packet as it is stored: the exact text that was hashed (the RFC 8785 form) and its hash, which is the ninth value of the binding.
type builtPacket struct {
	JSON string
	Hash string
}

// buildPacket builds the packet of a request that is about to be written, in the request's own transaction. The request ID and the decision ID are already minted, the deadline is the
// DATABASE's clock plus the request's TTL (taken in this transaction, so it is the same `now()` the request's own expiry uses, and the same ttl, read once by the caller), cut down to whole
// seconds so that it is never later than the request's. The packet holds the request's own bound hashes, so the database's check of 0053 agrees; it is hashed here and the hash is bound before the request is inserted (A1337).
func (w *Writer) buildPacket(ctx context.Context, tx pgx.Tx, r Request, requestID, decisionID string, ttl int64) (builtPacket, error) {
	c := r.ConfirmationRequest
	s := c.Packet
	if ttl < 1 {
		return builtPacket{}, fmt.Errorf("%w: the request does not expire after now", ErrPacket)
	}
	var expires time.Time
	if err := tx.QueryRow(ctx, `SELECT date_trunc('second', now() + ($1::bigint * interval '1 second'))`, ttl).Scan(&expires); err != nil {
		return builtPacket{}, fmt.Errorf("%sread the database clock for the packet: %w", errPrefix, err)
	}
	in := approvalpacket.Input{
		TenantID: r.TenantID, CorrelationID: r.CorrelationID, ConfirmationRequestID: requestID, DecisionID: decisionID,
		CapabilityID: c.CapabilityID, Summary: s.Summary, Target: c.TargetRef,
		ReasonCode: s.ReasonCode, PolicyVersion: c.PolicyVersion, SlotStatus: s.SlotStatus, ConnectorTier: s.ConnectorTier, RiskSignals: s.RiskSignals,
		OnApprove: s.OnApprove, OnDecline: s.OnDecline,
		IntentHash: c.IntentHash, ParamsHash: c.ParamsHash, PlanHash: c.PlanHash, EvidenceSetHash: c.ConfirmationBindingEvidenceHash,
		ExpiresAt: expires.UTC(),
	}
	if s.NonMonetary {
		if s.AmountMinor != 0 || s.Currency != "" || s.ExecutedParam != "" {
			return builtPacket{}, fmt.Errorf("%w: a packet with no value carries no amount", ErrPacket)
		}
		pkt, err := approvalpacket.BuildNonMonetary(in)
		if err != nil {
			return builtPacket{}, fmt.Errorf("%w: %v", ErrPacket, err)
		}
		return sealPacket(pkt)
	}
	if s.AmountMinor < 0 {
		return builtPacket{}, fmt.Errorf("%w: the amount", ErrPacket)
	}
	amount := contracts.MoneyV2Money{AmountMinor: contracts.MoneyV2MinorAmount(s.AmountMinor), Currency: contracts.MoneyV2CurrencyCode(s.Currency)}
	in.BoundParams = map[string]contracts.MoneyV2Money{s.ExecutedParam: amount}
	in.ExecutedParam = s.ExecutedParam
	in.Parts = []approvalpacket.Part{{Label: s.DerivationLabel, Amount: amount, Op: approvalpacket.OpAdd}}
	pkt, err := approvalpacket.Build(in)
	if err != nil {
		return builtPacket{}, fmt.Errorf("%w: %v", ErrPacket, err)
	}
	return sealPacket(pkt)
}

// sealPacket gives the exact text that is hashed (the RFC 8785 form) and its hash, for a packet of any version.
func sealPacket[P contracts.ApprovalPacketV2 | contracts.ApprovalPacketV3 | contracts.ApprovalPacketV4](pkt P) (builtPacket, error) {
	canon, err := crypto.CanonicalJSON(pkt)
	if err != nil {
		return builtPacket{}, fmt.Errorf("%w: canonical form: %v", ErrPacket, err)
	}
	hash, err := approvalpacket.Hash(pkt)
	if err != nil {
		return builtPacket{}, fmt.Errorf("%w: %v", ErrPacket, err)
	}
	return builtPacket{JSON: string(canon), Hash: hash}, nil
}

// storePacket writes the packet beside its request, in the same transaction. The database recomputes the hash of the text and refuses a packet that disagrees with its request, with the hash
// its request names, or with a later deadline (0053, 0071).
func (w *Writer) storePacket(ctx context.Context, tx pgx.Tx, tenant, requestID string, p builtPacket) error {
	if _, err := tx.Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`, tenant, requestID, p.Hash, p.JSON); err != nil {
		return fmt.Errorf("%sstore the approval packet: %w", errPrefix, err)
	}
	return nil
}
