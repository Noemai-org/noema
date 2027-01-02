package web

// UI-08 (R20 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-13, AGENT-16): the operator's list of open holds, one page at a time. The page size is the
// enterprise's setting and is handed to the reader as it is; the cursor is the reader's own and is passed through after its shape is checked. An ops person alone reads it; everyone else, and a console with no
// page size, gets the one 404. A hold with a word that is not plain is not shown at all (the list answers "unavailable" and nothing of it).

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// HoldRow is one open hold as the list shows it.
type HoldRow struct {
	Ref, ActionRef, State, ActionText, HoldReason string
	CreatedAt, NotAfter                           time.Time
}

// HoldsPage is one page, newest first; Next is the cursor of the following page, empty on the last.
type HoldsPage struct {
	Rows []HoldRow
	Next string
}

// HoldLister is where the open holds are read from. It is tenant-bound by its own login.
type HoldLister interface {
	OpenHolds(ctx context.Context, cursor string, size int) (HoldsPage, error)
}

var holdCursorRe = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,256}\z`)

func (h *handler) holdListOn() bool { return h.c.HoldList != nil && h.c.HoldPageSize > 0 }

func (h *handler) holdList(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Ops {
		h.notFound(w)
		return
	}
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" && !holdCursorRe.MatchString(cursor) {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This page could not be found.", false)
		return
	}
	page, err := h.c.HoldList.OpenHolds(r.Context(), cursor, h.c.HoldPageSize)
	if err != nil {
		h.unavailable(w, "hold list")
		return
	}
	out := contracts.ConsoleHoldListV1{SchemaVersion: contracts.ConsoleHoldListV1SchemaVersion10, Holds: []contracts.ConsoleHoldListV1HoldSummary{}}
	for _, row := range page.Rows {
		if !plainText(row.ActionText) || !plainText(row.HoldReason) || !slices.Contains(heldStates, row.State) {
			h.unavailable(w, "hold list words")
			return
		}
		out.Holds = append(out.Holds, contracts.ConsoleHoldListV1HoldSummary{HoldRef: row.Ref, ActionRef: row.ActionRef, State: contracts.ConsoleHoldListV1HoldSummaryState(row.State),
			ActionText: contracts.ConsoleCommonV1PlainText(row.ActionText), HoldReason: contracts.ConsoleCommonV1PlainText(row.HoldReason), CreatedAt: string(stamp(row.CreatedAt)), NotAfter: string(stamp(row.NotAfter))})
	}
	if page.Next != "" {
		if !holdCursorRe.MatchString(page.Next) {
			h.unavailable(w, "hold list cursor")
			return
		}
		out.NextCursor = &page.Next
	}
	h.sendTyped(w, out, &contracts.ConsoleHoldListV1{})
}
