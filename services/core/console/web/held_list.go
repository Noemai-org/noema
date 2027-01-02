package web

// UI-08 (R20, R27 and R31 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-13, AGENT-16): the operator's list of open holds, the only operator list
// route. One page at a time. The page size, the largest page a request may ask for, the life of a cursor and the key that seals it are the enterprise's settings, all required, none with a default. A request for a
// page over the largest is refused, never clamped. A cursor is the reader's own position sealed with HMAC-SHA-256 under the console's cursor key and bound to the tenant, the person and the page size it was made
// for; it expires; a cursor that is altered, another person's, for another page size or expired is refused in words and never answered with the first page. An ops person alone reads the list; everyone else, and a
// console with no list, gets the one 404. A hold with a word that is not plain is not shown at all.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// HoldRow is one open hold as the list shows it.
type HoldRow struct {
	Ref, ActionRef, State, ActionText, HoldReason string
	CreatedAt, NotAfter                           time.Time
}

// HoldsPage is one page, newest first; Next is the reader's own cursor of the following page, empty on the last.
type HoldsPage struct {
	Rows []HoldRow
	Next string
}

// HoldLister is where the open holds are read from. It is tenant-bound by its own login.
type HoldLister interface {
	OpenHolds(ctx context.Context, cursor string, size int) (HoldsPage, error)
}

var (
	holdCursorRe = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,512}\z`)
	innerCurRe   = regexp.MustCompile(`\A[A-Za-z0-9_-]{0,256}\z`)
	holdLimitRe  = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
	errHoldList  = errors.New("web: the hold list needs its reader, its page size, its largest page, a cursor key of at least 32 bytes and a cursor life, all given and none made up")
)

const (
	cursorLabel       = "decurrent/console/hold-cursor/v1"
	minCursorKey      = 32
	notValidText      = "This page link is not valid. Start again from the first page."
	cursorExpiredText = "This page link has expired. Start again from the first page."
	limitRefusedText  = "This page size is not allowed."
)

func holdListConfigOK(c Config) error {
	wired := []bool{c.HoldList != nil, c.HoldPageSize > 0, c.HoldPageMax > 0, len(c.HoldCursorKey) > 0, c.HoldCursorTTL > 0}
	if !slices.Contains(wired, true) {
		return nil
	}
	if slices.Contains(wired, false) || c.HoldPageMax < c.HoldPageSize || len(c.HoldCursorKey) < minCursorKey {
		return errHoldList
	}
	return nil
}

func (h *handler) holdListOn() bool { return h.c.HoldList != nil }

// bind is what a cursor is bound to: the tenant, the person and the page size.
func bind(tenant, subject string, size int) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + subject + "\x00" + strconv.Itoa(size)))
	return hex.EncodeToString(sum[:16])
}

func (h *handler) mac(payload string) []byte {
	m := hmac.New(sha256.New, h.c.HoldCursorKey)
	m.Write([]byte(cursorLabel + "|" + payload))
	return m.Sum(nil)
}

// seal is a cursor the page carries: "1|<issued, unix seconds>|<binding>|<the reader's cursor>" and its MAC.
func (h *handler) seal(subject string, size int, inner string) string {
	payload := fmt.Sprintf("1|%d|%s|%s", h.c.Clock.Now().Unix(), bind(h.c.TenantID, subject, size), inner)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(h.mac(payload))
}

var (
	errCursorInvalid = errors.New("cursor invalid")
	errCursorExpired = errors.New("cursor expired")
)

// unseal checks, in this order, the shape, the MAC, the version, the binding and the life, and returns the reader's cursor.
func (h *handler) unseal(subject string, size int, token string) (string, error) {
	a, b, ok := strings.Cut(token, ".")
	if !ok || strings.Contains(b, ".") {
		return "", errCursorInvalid
	}
	rawPayload, err1 := base64.RawURLEncoding.DecodeString(a)
	gotMAC, err2 := base64.RawURLEncoding.DecodeString(b)
	if err1 != nil || err2 != nil {
		return "", errCursorInvalid
	}
	payload := string(rawPayload)
	if !hmac.Equal(gotMAC, h.mac(payload)) {
		return "", errCursorInvalid
	}
	parts := strings.SplitN(payload, "|", 4)
	if len(parts) != 4 || parts[0] != "1" || !innerCurRe.MatchString(parts[3]) {
		return "", errCursorInvalid
	}
	issued, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || parts[2] != bind(h.c.TenantID, subject, size) {
		return "", errCursorInvalid
	}
	age := h.c.Clock.Now().Sub(time.Unix(issued, 0))
	if age < 0 || age > h.c.HoldCursorTTL {
		return "", errCursorExpired
	}
	return parts[3], nil
}

func (h *handler) holdList(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Ops {
		h.notFound(w)
		return
	}
	size := h.c.HoldPageSize
	if q := r.URL.Query(); q.Has("limit") {
		l := q.Get("limit")
		n, err := strconv.Atoi(l)
		if !holdLimitRe.MatchString(l) || err != nil || n > h.c.HoldPageMax { // refused, never clamped (R27)
			h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, limitRefusedText, false)
			return
		}
		size = n
	}
	inner := ""
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		if !holdCursorRe.MatchString(cursor) {
			h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, notValidText, false)
			return
		}
		var err error
		if inner, err = h.unseal(s.Subject, size, cursor); err != nil {
			text := notValidText
			if errors.Is(err, errCursorExpired) {
				text = cursorExpiredText
			}
			h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, text, false)
			return
		}
	}
	page, err := h.c.HoldList.OpenHolds(r.Context(), inner, size)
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
		if !innerCurRe.MatchString(page.Next) {
			h.unavailable(w, "hold list cursor")
			return
		}
		sealed := h.seal(s.Subject, size, page.Next)
		out.NextCursor = &sealed
	}
	h.sendTyped(w, out, &contracts.ConsoleHoldListV1{})
}
