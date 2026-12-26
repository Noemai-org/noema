// Package hook is the signed-webhook face of mock_channel: a receiver that verifies Noema-Signature inside a replay window, answers with a signed receipt, and has a status read by reference.
// It deduplicates nothing. SYNTHETIC.
package hook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

// The two signature headers: ours on the way in, the receiver's on every answer it stands behind.
const (
	SignatureHeader = "Noema-Signature"
	ReceiptHeader   = "Receipt-Signature"
)

const maxBody = 64 << 10

var reference = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,256}\z`)

// Config is the one destination the face is. ReplayWindow has no default.
type Config struct {
	System, Tenant                       string
	HookSecret, ReceiptSecret, StatusKey string
	ReplayWindow                         time.Duration
}

// Receipt is what the receiver says it holds: our two references and the digest of the exact body.
type Receipt struct {
	ReceiptID         string `json:"receipt_id"`
	Reference         string `json:"reference"`
	DeliveryReference string `json:"delivery_reference"`
	BodySHA256        string `json:"body_sha256"`
	ReceivedAt        string `json:"received_at"`
}

type face struct {
	cfg Config
	w   *world.World
}

// New is the handler of the routes below /hook/v1/.
func New(cfg Config, w *world.World) http.Handler {
	f := &face{cfg, w}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hook/v1/deliveries", f.receive)
	mux.HandleFunc("GET /hook/v1/deliveries/{reference}", f.status)
	mux.HandleFunc("GET /hook/v1/identity", f.identity)
	return mux
}

func fail(rw http.ResponseWriter, status int, code string) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(map[string]string{"error": code})
}

// signed answers 200 with a body the receiver stands behind.
func (f *face) signed(rw http.ResponseWriter, secret string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		fail(rw, http.StatusInternalServerError, "internal")
		return
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set(ReceiptHeader, auth.Sign(secret, f.w.Now(), raw))
	_, _ = rw.Write(raw)
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func receiptOf(a world.Arrival) Receipt {
	return Receipt{ReceiptID: fmt.Sprintf("rcp_%06d", a.Seq), Reference: a.Reference, DeliveryReference: a.Delivery, BodySHA256: a.BodyHash, ReceivedAt: stamp(a.At)}
}

func (f *face) receive(rw http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		fail(rw, http.StatusRequestEntityTooLarge, "body_too_large")
		return
	}
	fault, _ := f.w.Take(world.FaceHook, "write", string(raw))
	if fault.Kind == "hold" {
		n, _ := strconv.Atoi(fault.Params["max_ms"])
		f.w.Hold(time.Duration(n) * time.Millisecond)
	}
	// The signature is judged when the delivery is taken, after any time in flight: a delivery older than the replay window can never land.
	if reason, ok := auth.Verify(f.cfg.HookSecret, r.Header.Get(SignatureHeader), raw, f.w.Now(), f.cfg.ReplayWindow); !ok {
		fail(rw, http.StatusUnauthorized, reason)
		return
	}
	var ids struct {
		Reference         string `json:"reference"`
		DeliveryReference string `json:"delivery_reference"`
	}
	if json.Unmarshal(raw, &ids) != nil || !reference.MatchString(ids.Reference) || !reference.MatchString(ids.DeliveryReference) {
		fail(rw, http.StatusUnprocessableEntity, "no_reference")
		return
	}
	sum := sha256.Sum256(raw)
	a := world.Arrival{Face: world.FaceHook, Reference: ids.Reference, Delivery: ids.DeliveryReference, Body: string(raw), BodyHash: "sha256:" + hex.EncodeToString(sum[:])}
	copies, lag := 1, time.Duration(0)
	switch fault.Kind {
	case "rate_limited":
		rw.Header().Set("Retry-After", fault.Params["retry_after_seconds"])
		fail(rw, http.StatusTooManyRequests, "rate_limited")
		return
	case "write_error":
		fail(rw, statusOf(fault), "refused")
		return
	case "lying_ack": // a receipt that verifies, for a delivery that was never kept
		a.Seq, a.At = 999999, f.w.Now()
		f.signed(rw, f.cfg.ReceiptSecret, map[string]any{"receipt": receiptOf(a)})
		return
	case "bare_ok":
		if fault.Params["stored"] != "true" {
			rw.WriteHeader(http.StatusOK)
			return
		}
	case "duplicate_delivery":
		copies = 2
	case "status_lag":
		n, _ := strconv.Atoi(fault.Params["lag_seconds"])
		lag = time.Duration(n) * time.Second
	}
	var kept world.Arrival
	for i := range copies {
		got, err := f.w.Append(a, lag)
		if err != nil {
			fail(rw, http.StatusInternalServerError, "not_stored")
			return
		}
		if i == 0 {
			kept = got
		}
	}
	f.acknowledge(rw, fault, receiptOf(kept))
}

func (f *face) acknowledge(rw http.ResponseWriter, fault world.Fault, rc Receipt) {
	secret := f.cfg.ReceiptSecret
	switch fault.Kind {
	case "commit_then_drop":
		panic(http.ErrAbortHandler)
	case "error_after_commit":
		fail(rw, statusOf(fault), "failed")
		return
	case "bare_ok":
		rw.WriteHeader(http.StatusOK)
		return
	case "bad_receipt":
		switch fault.Params["part"] {
		case "reference":
			rc.DeliveryReference = "another-delivery"
		case "body":
			rc.BodySHA256 = "sha256:" + strings.Repeat("0", 64)
		default:
			secret = "SYNTHETIC-another-secret"
		}
	}
	f.signed(rw, secret, map[string]any{"receipt": rc})
}

func statusOf(fault world.Fault) int {
	n, err := strconv.Atoi(fault.Params["code"])
	if err != nil || n < 400 || n > 599 {
		return http.StatusInternalServerError
	}
	return n
}

// readable checks the status credential and the armed read faults. It has answered when it returns false.
func (f *face) readable(rw http.ResponseWriter, r *http.Request, content string) (world.Fault, bool) {
	if !auth.Same(auth.Bearer(r), f.cfg.StatusKey) {
		fail(rw, http.StatusUnauthorized, "unauthorized")
		return world.Fault{}, false
	}
	fault, _ := f.w.Take(world.FaceHook, "read", content)
	switch fault.Kind {
	case "read_error":
		fail(rw, statusOf(fault), "unavailable")
		return fault, false
	case "read_rate_limited":
		rw.Header().Set("Retry-After", fault.Params["retry_after_seconds"])
		fail(rw, http.StatusTooManyRequests, "rate_limited")
		return fault, false
	}
	return fault, true
}

func (f *face) identity(rw http.ResponseWriter, r *http.Request) {
	if !auth.Same(auth.Bearer(r), f.cfg.StatusKey) {
		fail(rw, http.StatusUnauthorized, "unauthorized")
		return
	}
	f.signed(rw, f.cfg.ReceiptSecret, map[string]string{"system": f.cfg.System, "tenant": f.cfg.Tenant})
}

// status is the authoritative read by reference: every delivery the receiver holds for it, and the receiver's own time. as_of is what a proof of absence is measured with.
func (f *face) status(rw http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("reference")
	fault, ok := f.readable(rw, r, ref)
	if !ok {
		return
	}
	held := []Receipt{}
	for _, a := range f.w.Visible(world.FaceHook) {
		if a.Reference == ref {
			held = append(held, receiptOf(a))
		}
	}
	state := "NOT_RECEIVED"
	if len(held) > 0 {
		state = "RECEIVED"
	}
	secret := f.cfg.ReceiptSecret
	if fault.Kind == "bad_status" {
		if fault.Params["part"] == "reference" {
			ref = "another-reference"
		} else {
			secret = "SYNTHETIC-another-secret"
		}
	}
	f.signed(rw, secret, map[string]any{"system": f.cfg.System, "tenant": f.cfg.Tenant, "reference": ref, "state": state, "deliveries": held, "as_of": stamp(f.w.Now())})
}
