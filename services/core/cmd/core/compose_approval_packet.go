package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// compose_approval_packet.go composes the approval packet route (A1336, A1337; REQ-TRU-015, REQ-UI-001; INV-11, INV-12): the stored packet is read for the session's tenant only, over that
// tenant's own Trust login (the table is Trust's to read, 0053), and every code is shown with the label the pack's packet labels file gives it.

// ErrPacketLabelsFile is a packet labels file that holds no usable label of a kind.
var ErrPacketLabelsFile = errors.New("cmd/core: the pack's packet labels file is not usable")

// packetRows reads the stored packet of one request in the tenant's own login; a tenant with no login finds nothing.
type packetRows map[string]*pgxpool.Pool

func (r packetRows) Packet(ctx context.Context, tenant, confirmationRequestID string) (approvalPacketRow, bool, error) {
	pool, ok := r[tenant]
	if !ok {
		return approvalPacketRow{}, false, nil
	}
	var row approvalPacketRow
	err := pool.QueryRow(ctx, `SELECT packet_hash, packet_json FROM approval_packet WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenant, confirmationRequestID).Scan(&row.Hash, &row.JSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return approvalPacketRow{}, false, nil
	}
	if err != nil {
		return approvalPacketRow{}, false, fmt.Errorf("cmd/core: reading the stored packet: %w", err)
	}
	return row, true, nil
}

// packLabels is the label of a code by kind, read once from the verified packet labels file.
type packLabels map[string]map[string]string

// Label gives the pack's text of a code; a kind or code the pack does not label is (zero, false).
func (l packLabels) Label(kind, code string) (string, bool) {
	v, ok := l[kind][code]
	return v, ok
}

// parsePackLabels reads the label tables of the kinds the approver's view shows. A file with none of the kinds is refused.
func parsePackLabels(raw []byte) (packLabels, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPacketLabelsFile, err)
	}
	out := packLabels{}
	for _, kind := range []string{labelCapability, labelReason, labelSlotStatus, labelConnectorTier, labelRiskSignal, labelActorKind} {
		var table map[string]string
		if body, ok := doc[kind]; ok {
			if err := json.Unmarshal(body, &table); err != nil {
				return nil, fmt.Errorf("%w: %s", ErrPacketLabelsFile, kind)
			}
		}
		out[kind] = table
	}
	if len(out[labelCapability]) == 0 {
		return nil, fmt.Errorf("%w: capability", ErrPacketLabelsFile)
	}
	return out, nil
}

// buildApprovalPacketRoute builds the route's config over the tenants' Trust logins and the pack's packet labels. With no labels file (no pack that gives one) it is nil and the route is not mounted.
func buildApprovalPacketRoute(env Env, logins map[string]*pgxpool.Pool, labelsFile []byte) (*approvalPacketRouteConfig, error) {
	if len(labelsFile) == 0 || len(logins) == 0 || env.Getenv(EnvConfirmationTimeout) == "" {
		return nil, nil
	}
	timeout, err := recorderSettingMS(env, EnvConfirmationTimeout)
	if err != nil {
		return nil, err
	}
	labels, err := parsePackLabels(labelsFile)
	if err != nil {
		return nil, err
	}
	return &approvalPacketRouteConfig{Packets: packetRows(logins), Labels: labels, Timeout: timeout}, nil
}
