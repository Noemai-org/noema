// Package finharness is the conformance harness for the Fineract connector (adapters/fineract) over a SYNTHETIC double of the HTTP shapes of Apache Fineract 1.16.1 that the adapter uses, with the
// behaviours the live runs showed (adapters/fineract/README.md, "What this target cannot give"): an Idempotency-Key is scoped by action and entity and not by finAccount or body, a repeat of a
// key is answered from the cache and writes nothing, whatever finAccount and payload it comes with. It is a double of a shape and of those observed behaviours, not Fineract: a result from it says what
// the connector does against those shapes and is NOT a qualification of Fineract. The qualification of the live Vellum Bank target is the kit's run in CI (benchmark/connector_kit). Test-support only.
//
// Faults come from the wire proxy only. The double offers no clock, no in-flight hold, no outside writer and no target-side fault, because the real system offers the harness none: those checks are
// reported NOT_RUN, which for a guarantee is a missing guarantee. SYNTHETIC.
//
// May import: the standard library, adapters/{conformance,connectorsdk,fineract}, internal/contracts, platform/clock.
package conformance_e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const (
	readUser   = "synthetic-reader"
	writeUser  = "synthetic-writer"
	tenantName = "synthetic_tenant"
)

type finTx struct {
	id         int
	externalID string
	deposit    bool
	hold       bool
	amountMin  int64
	date       [3]int
}

type finAccount struct {
	id      int
	balance int64
	txs     []finTx
}

type cachedAnswer struct {
	status int
	body   string
}

// finSim is the double. All state is behind one lock.
type finSim struct {
	mu       sync.Mutex
	accounts map[int]*finAccount
	next     int
	nextTx   int
	keys     map[string]cachedAnswer // action + entity + key -> the answer the first request got
	writes   int
	reads    int
}

func newFinSim() *finSim {
	return &finSim{accounts: map[int]*finAccount{}, next: 11, nextTx: 100, keys: map[string]cachedAnswer{}}
}

func (s *finSim) newAccount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	s.accounts[s.next] = &finAccount{id: s.next, balance: 10050}
	return s.next
}

// effects is the number of deposits the finAccount holds: the double's own view of the truth, never read through the connector.
func (s *finSim) effects(id int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	if a := s.accounts[id]; a != nil {
		for _, t := range a.txs {
			if t.deposit && t.externalID != "" {
				n++
			}
		}
	}
	return n
}

func (s *finSim) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, pass, ok := r.BasicAuth()
	if !ok || pass == "" || r.Header.Get("Fineract-Platform-TenantId") != tenantName {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/"), "/")
	write := r.Method != http.MethodGet
	if (write && user != writeUser) || (!write && user != readUser) {
		w.WriteHeader(http.StatusForbidden) // a read credential cannot write, and a write credential does not read (INV-38)
		return
	}
	if len(parts) < 2 || parts[0] != "savingsaccounts" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	id, err := strconv.Atoi(parts[1])
	acct := s.accounts[id]
	if err != nil || acct == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !write {
		s.reads++
		list := []map[string]any{}
		for _, t := range acct.txs {
			list = append(list, map[string]any{"id": t.id, "externalId": t.externalID, "reversed": false, "date": t.date[:],
				"transactionType": map[string]any{"deposit": t.deposit, "amountHold": t.hold}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": acct.id, "currency": map[string]any{"code": "NGN", "decimalPlaces": 2},
			"summary": map[string]any{"accountBalance": json.Number(finDecimal(acct.balance))}, "savingsAmountOnHold": 0, "transactions": list})
		return
	}
	s.writes++
	command := r.URL.Query().Get("command")
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	// The pinned source's rules: a deposit needs a payment type, and a hold a reason.
	if len(parts) != 3 || parts[2] != "transactions" || (command != "deposit" && command != "holdAmount") || (command == "deposit" && body["paymentTypeId"] == nil) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	cacheKey := command + "|savingsaccount|" + r.Header.Get("Idempotency-Key")
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		if c, seen := s.keys[cacheKey]; seen {
			w.Header().Set("X-Served-From-Cache", "true") // the first answer for the key, whatever finAccount and payload this request has
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
			return
		}
	}
	amount, err := finMinor(fmt.Sprint(body["transactionAmount"]))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.nextTx++
	t := finTx{id: s.nextTx, externalID: fmt.Sprint(body["externalId"]), deposit: command == "deposit", hold: command == "holdAmount", amountMin: amount, date: [3]int{2026, 12, 5}}
	if t.deposit {
		acct.balance += amount
	}
	acct.txs = append(acct.txs, t)
	answer := `{"resourceId":` + strconv.Itoa(t.id) + `}`
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		s.keys[cacheKey] = cachedAnswer{http.StatusOK, answer}
	}
	_, _ = w.Write([]byte(answer))
}

func finDecimal(v int64) string { return fmt.Sprintf("%d.%02d", v/100, v%100) }

// minor reads a decimal text of two places exactly; money is never a float.
func finMinor(text string) (int64, error) {
	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" || len(frac) > 2 || strings.Trim(whole+frac, "0123456789") != "" {
		return 0, fmt.Errorf("not an amount")
	}
	v, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 2-len(frac)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("not an amount")
	}
	return v, nil
}
