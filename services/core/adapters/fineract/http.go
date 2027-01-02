package fineract

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"crypto/tls"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"slices"
)

const maxAnswer = 4 << 20

var errNotSent = errors.New("fineract: the request was not sent")

// noReuse is a copy of hc whose transport opens a connection for each request and keeps none, and whether it is one: Go's transport resends a replayable request on a lost
// reused connection, and with no connection to reuse there is nothing to resend on (A2081, A2282; design v4.3 §11.3). A caller's RoundTripper that is not an
// *http.Transport is the caller's and is used as it is.
func noReuse(hc *http.Client) (*http.Client, bool) {
	w := *hc
	switch t := hc.Transport.(type) {
	case nil:
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.DisableKeepAlives = true
		onlyHTTP1(base)
		w.Transport = base
	case *http.Transport:
		c := t.Clone()
		c.DisableKeepAlives = true
		onlyHTTP1(c)
		w.Transport = c
	default:
		return &w, false
	}
	return &w, true
}

// onlyHTTP1 makes the write transport speak HTTP/1.1 and nothing else. Go's HTTP/2 transport sends a request with no body again, on its own, when the target answers
// RST_STREAM REFUSED_STREAM, whatever DisableKeepAlives says (A2320, SR2 on noema#1855), so over HTTP/2 "one send is one request" cannot be held below the adapter.
func onlyHTTP1(t *http.Transport) {
	t.ForceAttemptHTTP2 = false
	t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{} // a non-nil empty map turns the transport's HTTP/2 off
	if t.TLSClientConfig != nil {
		cfg := t.TLSClientConfig.Clone()
		cfg.NextProtos = slices.DeleteFunc(slices.Clone(cfg.NextProtos), func(p string) bool { return p == "h2" })
		t.TLSClientConfig = cfg
	}
}

func (c *Connector) call(ctx context.Context, cred Credential, method, path string, body []byte, key string) (int, http.Header, []byte, error) {
	password, err := os.ReadFile(cred.PasswordFile)
	if err != nil {
		return 0, nil, nil, errNotSent
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, nil, errNotSent
	}
	// One apply is one write on the wire (AGENT-08): Go's transport resends a request that carries an Idempotency-Key header when a reused connection is lost, so the request is made not
	// replayable. A write whose answer is lost is an unknown outcome, found afterwards by its key.
	req.GetBody = nil
	// The credential is attached only after the host the request would reach is the configured one (A887).
	if req.URL.Scheme != c.base.Scheme || req.URL.Host != c.base.Host || req.URL.User != nil {
		return 0, nil, nil, errNotSent
	}
	req.SetBasicAuth(cred.User, strings.TrimRight(string(password), "\r\n"))
	req.Header.Set("Fineract-Platform-TenantId", c.cfg.FineractTenant)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	client := c.http
	if method != http.MethodGet {
		// A request with an empty body is replayable whatever its GetBody (A2282), so every write goes through a transport that keeps no connection. Through a caller's
		// RoundTripper the connector cannot make single-use, an empty-body write is refused before it is sent: not sent is never an effect.
		if !c.singleUse && len(body) == 0 {
			return 0, nil, nil, errNotSent
		}
		client = c.write
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, resp.Header, raw, nil
}

type transaction struct {
	ID         int64  `json:"id"`
	ExternalID string `json:"externalId"`
	Reversed   bool   `json:"reversed"`
	Date       []int  `json:"date"`
	Type       struct {
		Deposit    bool `json:"deposit"`
		Withdrawal bool `json:"withdrawal"`
		AmountHold bool `json:"amountHold"`
	} `json:"transactionType"`
}

// subjectState is one subject as read, with the token that stands in for the version Fineract does not have.
type subjectState struct {
	subject, version string
	savings          bool
	currency         string
	decimals         int
	balance, held    int64
	mobile, email    string
	transactions     []transaction
}

func (c *Connector) read(ctx context.Context, subject string) (subjectState, error) {
	kind, id, found := strings.Cut(subject, ":")
	if !found || !digitsRe.MatchString(id) || (kind != c.cfg.SavingsKind && kind != c.cfg.ClientKind) {
		return subjectState{}, errors.New("fineract: not a subject of this connector")
	}
	s := subjectState{subject: subject, savings: kind == c.cfg.SavingsKind}
	path := "/v1/clients/" + id
	if s.savings {
		path = "/v1/savingsaccounts/" + id + "?associations=transactions"
	}
	status, _, raw, err := c.call(ctx, c.cfg.Read, http.MethodGet, path, nil, "")
	if err != nil || status != http.StatusOK {
		return subjectState{}, fmt.Errorf("fineract: the subject could not be read (status %d)", status)
	}
	var got struct {
		ID       int64  `json:"id"`
		Mobile   string `json:"mobileNo"`
		Email    string `json:"emailAddress"`
		Currency struct {
			Code     string `json:"code"`
			Decimals int    `json:"decimalPlaces"`
		} `json:"currency"`
		Summary struct {
			Balance json.Number `json:"accountBalance"`
		} `json:"summary"`
		Held         json.Number   `json:"savingsAmountOnHold"`
		Transactions []transaction `json:"transactions"`
	}
	if json.Unmarshal(raw, &got) != nil || got.ID == 0 {
		return subjectState{}, errors.New("fineract: the subject's answer is not readable")
	}
	s.mobile, s.email, s.transactions = got.Mobile, got.Email, got.Transactions
	if s.savings {
		s.currency, s.decimals = got.Currency.Code, got.Currency.Decimals
		if !currencyRe.MatchString(s.currency) || s.decimals < 0 || s.decimals > 6 {
			return subjectState{}, errors.New("fineract: the account's currency is not readable")
		}
		if s.balance, err = minor(got.Summary.Balance, s.decimals); err != nil {
			return subjectState{}, err
		}
		if s.held, err = minor(got.Held, s.decimals); err != nil {
			return subjectState{}, err
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %d %d %q %q", subject, s.currency, s.balance, s.held, s.mobile, s.email)
	for _, t := range s.transactions {
		fmt.Fprintf(h, " %d:%t", t.ID, t.Reversed)
	}
	s.version = hex.EncodeToString(h.Sum(nil))
	return s, nil
}

// effectOf finds the transaction that carries the key as its external ID: Fineract's own record that the command took effect.
func (c *Connector) effectOf(s subjectState, key string) (contracts.ActionConnectorV1Effect, bool) {
	for _, t := range s.transactions {
		if t.ExternalID != key {
			continue
		}
		if command := c.commandOf(t); command != "" && len(t.Date) == 3 {
			_, id, _ := strings.Cut(s.subject, ":")
			// Fineract gives the transaction's date, not its instant: the time of day is zero.
			at := time.Date(t.Date[0], time.Month(t.Date[1]), t.Date[2], 0, 0, 0, 0, time.UTC)
			return contracts.ActionConnectorV1Effect{Command: command, EffectRef: fmt.Sprintf("savings:%s:tx:%d", id, t.ID), AppliedAt: timestamp(at)}, true
		}
	}
	return contracts.ActionConnectorV1Effect{}, false
}

func (c *Connector) commandOf(t transaction) string {
	want := Op("")
	switch {
	case t.Type.Deposit:
		want = Deposit
	case t.Type.AmountHold:
		want = Hold
	}
	for _, name := range sortedCommands(c.cfg.Commands) {
		if c.cfg.Commands[name] == want {
			return name
		}
	}
	return ""
}

func (c *Connector) stateResponse(s subjectState) contracts.ActionConnectorV1ReadStateResponse {
	state := map[string]contracts.ActionConnectorV1ReadStateResponseStateValue{}
	set := func(name string, v any) { state[name] = encode(v) }
	if s.savings {
		set("currency", s.currency)
		set("balance_minor", s.balance)
		set("held_minor", s.held)
	} else {
		set("mobile_last4", last4(s.mobile)) // contact values are masked (AGENT-13)
		set("email_set", s.email != "")
	}
	out := contracts.ActionConnectorV1ReadStateResponse{SchemaVersion: schema, Operation: "read_state", Kind: "response", AsOf: timestamp(c.cfg.Clock.Now()), VersionToken: s.version,
		State: state, Corrections: []contracts.ActionConnectorV1ReadStateResponseCorrectionsItem{}}
	for _, t := range s.transactions {
		if !keyRe.MatchString(t.ExternalID) || len(out.Corrections) == 64 {
			continue
		}
		if e, ok := c.effectOf(s, t.ExternalID); ok {
			out.Corrections = append(out.Corrections, contracts.ActionConnectorV1ReadStateResponseCorrectionsItem{IdempotencyKey: contracts.CommonV1IdempotencyKeyId(t.ExternalID), Command: e.Command, AppliedAt: e.AppliedAt})
		}
	}
	return out
}

func last4(s string) string {
	if len(s) <= 4 {
		return ""
	}
	return s[len(s)-4:]
}

func timestamp(t time.Time) contracts.CommonV1Timestamp {
	return contracts.CommonV1Timestamp(t.UTC().Format("2006-01-02T15:04:05Z"))
}

// minor reads a decimal amount exactly; money is never a float.
func minor(n json.Number, decimals int) (int64, error) {
	text := n.String()
	if text == "" {
		return 0, nil
	}
	sign := int64(1)
	if strings.HasPrefix(text, "-") {
		sign, text = -1, text[1:]
	}
	whole, frac, _ := strings.Cut(text, ".")
	frac = strings.TrimRight(frac, "0")
	if len(frac) > decimals || whole == "" || len(whole) > 12 {
		return 0, errors.New("fineract: an amount is not readable")
	}
	var v int64
	for _, r := range whole + frac + strings.Repeat("0", decimals-len(frac)) {
		if r < '0' || r > '9' {
			return 0, errors.New("fineract: an amount is not readable")
		}
		v = v*10 + int64(r-'0')
	}
	return sign * v, nil
}

func decimal(v int64, decimals int) string {
	if decimals == 0 {
		return fmt.Sprintf("%d", v)
	}
	scale := int64(1)
	for i := 0; i < decimals; i++ {
		scale *= 10
	}
	return fmt.Sprintf("%d.%0*d", v/scale, decimals, v%scale)
}
