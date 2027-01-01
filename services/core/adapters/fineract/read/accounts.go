package read

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/adapters/targetread"
)

// CoreBank is the account system's REST API (the savings reads the qualified connector uses), read with a read-only user whose password is in a file.
type CoreBank struct{ BaseURL, Tenant, User, PasswordFile string }

// AccountsConfig configures NewAccounts.
type AccountsConfig struct {
	Tenant, RefPrefix, DataSource string
	Identity                      targetread.Source
	Core                          CoreBank
	Accounts                      map[string]int64 // account reference -> the account system's own id, from the seed
	HTTP                          *http.Client
}

// Accounts answers finread.Transactions, finread.Ledger and Owner. The principal's accounts are the identity service's answer for the session's
// principal, and no other account is read (INV-12).
type Accounts struct {
	tenant, prefix, label string
	identity              service
	core                  CoreBank
	password              string // never logged or returned in an error
	ids                   map[string]int64
	http                  *http.Client
}

// service is the identity service with its token, as the record-service read path holds it (the same shape as targetread's own).
type service struct {
	targetread.Source
	token string // never logged or returned in an error
}

var (
	refRe = regexp.MustCompile(`\A[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}\z`)
	preRe = regexp.MustCompile(`\A[a-z]+\.[a-z_]+:\z`)
)

func fail(f finread.ReadFailure, code, hash string) error {
	return &finread.ReadError{Failure: f, RawCode: code, RawHash: hash}
}

var (
	_ finread.Transactions = (*Accounts)(nil)
	_ finread.Ledger       = (*Accounts)(nil)
	_ targetread.Owner     = (*Accounts)(nil)
)

const maxStatement = 1 << 20

func base(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return strings.TrimRight(raw, "/"), true
}

func secret(path string) string {
	raw, err := os.ReadFile(path) // #nosec G304 -- the path is a file the operator names in the service's own configuration, never taken from a request
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// NewAccounts refuses a configuration with a missing part.
func NewAccounts(cfg AccountsConfig) (*Accounts, error) {
	identity, ok1 := base(cfg.Identity.BaseURL)
	core, ok2 := base(cfg.Core.BaseURL)
	token, password := secret(cfg.Identity.TokenFile), secret(cfg.Core.PasswordFile)
	if cfg.Tenant == "" || !preRe.MatchString(cfg.RefPrefix) || cfg.DataSource == "" || !ok1 || !ok2 || cfg.Identity.SyntheticHeader == "" || token == "" ||
		cfg.Core.Tenant == "" || cfg.Core.User == "" || password == "" || len(cfg.Accounts) == 0 {
		return nil, errors.New("targetread: the accounts read needs a tenant, a reference prefix, a label, both sources with their credential files and the account map")
	}
	cfg.Identity.BaseURL, cfg.Core.BaseURL = identity, core
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}} // every call carries its own deadline
	}
	c := *hc
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Accounts{tenant: cfg.Tenant, prefix: cfg.RefPrefix, label: cfg.DataSource, identity: service{Source: cfg.Identity, token: token},
		core: cfg.Core, password: password, ids: cfg.Accounts, http: &c}, nil
}

// get sends one GET. Only a 200 returns bytes.
func (a *Accounts) get(req *http.Request) ([]byte, http.Header, error) {
	req.Header.Set("Accept", "application/json")
	res, err := a.http.Do(req)
	if err != nil {
		return nil, nil, fail(finread.ReadUnavailable, "ADAPTER:TRANSPORT", "")
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxStatement+1))
	if err != nil {
		return nil, nil, fail(finread.ReadUnavailable, "ADAPTER:TRANSPORT", "")
	}
	code := strconv.Itoa(res.StatusCode)
	switch res.StatusCode {
	case http.StatusOK:
		if len(raw) > maxStatement {
			return nil, nil, fail(finread.ReadMalformed, code, "")
		}
		return raw, res.Header, nil
	case http.StatusNotFound:
		return nil, nil, fail(finread.ReadNotFound, code, "")
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, nil, fail(finread.ReadUnauthorized, code, "")
	default:
		return nil, nil, fail(finread.ReadUnavailable, code, "")
	}
}

// own returns the account references of the session's principal, from the identity service.
func (a *Accounts) own(ctx context.Context, scope finread.Scope) ([]string, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, fail(finread.ReadInvalid, "ADAPTER:NO_DEADLINE", "")
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if scope.TenantID != a.tenant {
		return nil, fail(finread.ReadUnauthorized, "ADAPTER:TENANT", "")
	}
	if !refRe.MatchString(scope.PrincipalID) {
		return nil, fail(finread.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.identity.BaseURL+"/v1/principals/"+scope.PrincipalID+"?"+url.Values{"tenant_id": {a.tenant}}.Encode(), nil)
	if err != nil {
		return nil, fail(finread.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
	}
	req.Header.Set("Authorization", "Bearer "+a.identity.token)
	raw, header, err := a.get(req)
	var re *finread.ReadError
	if errors.As(err, &re) && re.Failure == finread.ReadNotFound {
		return nil, fail(finread.ReadUnauthorized, "ADAPTER:UNKNOWN_PRINCIPAL", "") // a principal the identity service does not hold may read nothing
	}
	if err != nil {
		return nil, err
	}
	var got struct {
		Principal struct {
			PrincipalID string   `json:"principal_id"`
			AccountRefs []string `json:"account_refs"`
		} `json:"principal"`
	}
	if header.Get(a.identity.SyntheticHeader) != "true" || json.Unmarshal(raw, &got) != nil || got.Principal.PrincipalID != scope.PrincipalID || got.Principal.AccountRefs == nil {
		return nil, fail(finread.ReadMalformed, "200", "")
	}
	return got.Principal.AccountRefs, nil
}

type bankRow struct {
	ExternalID string      `json:"externalId"`
	Reversed   bool        `json:"reversed"`
	Amount     json.Number `json:"amount"`
	Note       string      `json:"note"`
	Type       struct {
		Deposit    bool `json:"deposit"`
		Withdrawal bool `json:"withdrawal"`
		AmountHold bool `json:"amountHold"`
	} `json:"transactionType"`
}

type statement struct {
	accountRef, currency string
	decimals             int
	rows                 []bankRow
}

// statements reads each named account once. Every account must be mapped, and must say it is the one asked for.
func (a *Accounts) statements(ctx context.Context, accountRefs []string) ([]statement, finread.Provenance, error) {
	hash := sha256.New()
	var out []statement
	for _, ref := range accountRefs {
		id, mapped := a.ids[ref]
		if !mapped {
			return nil, finread.Provenance{}, fail(finread.ReadUnavailable, "ADAPTER:ACCOUNT_UNMAPPED", "")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.core.BaseURL+"/v1/savingsaccounts/"+strconv.FormatInt(id, 10)+"?associations=transactions", nil)
		if err != nil {
			return nil, finread.Provenance{}, fail(finread.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
		}
		req.SetBasicAuth(a.core.User, a.password)
		req.Header.Set("Fineract-Platform-TenantId", a.core.Tenant)
		raw, _, err := a.get(req)
		if err != nil {
			return nil, finread.Provenance{}, err
		}
		var got struct {
			ExternalID string `json:"externalId"`
			Currency   struct {
				Code     string `json:"code"`
				Decimals int    `json:"decimalPlaces"`
			} `json:"currency"`
			Transactions []bankRow `json:"transactions"`
		}
		if json.Unmarshal(raw, &got) != nil || got.ExternalID != ref || got.Currency.Code == "" || got.Currency.Decimals < 0 || got.Currency.Decimals > 6 {
			return nil, finread.Provenance{}, fail(finread.ReadMalformed, "200", "")
		}
		_, _ = hash.Write(raw)
		out = append(out, statement{accountRef: ref, currency: got.Currency.Code, decimals: got.Currency.Decimals, rows: got.Transactions})
	}
	return out, finread.Provenance{RawHash: "sha256:" + hex.EncodeToString(hash.Sum(nil)), DataSource: a.label, Synthetic: true}, nil
}

// postingNote is the one form of the text the seed writes on a posting (A989): the account system keeps only a day and names no counterparty. The field
// order is the canonical one: a note that does not re-encode to exactly the bytes read is not this form.
type postingNote struct {
	Version      string  `json:"v"`
	Synthetic    bool    `json:"synthetic"`
	Opening      bool    `json:"opening,omitempty"`
	At           string  `json:"at,omitempty"`
	Counterparty *string `json:"counterparty,omitempty"` // present and empty means there is none; absent means unknown
	ReversedAt   string  `json:"reversed_at,omitempty"`
}

func readNote(text string) (postingNote, bool) {
	var n postingNote
	if json.Unmarshal([]byte(text), &n) != nil {
		return postingNote{}, false
	}
	var canonical bytes.Buffer
	enc := json.NewEncoder(&canonical)
	enc.SetEscapeHTML(false)
	if enc.Encode(n) != nil || strings.TrimSuffix(canonical.String(), "\n") != text || n.Version != "tx-note.v1" || !n.Synthetic {
		return postingNote{}, false
	}
	if n.Opening {
		return n, n.At == "" && n.Counterparty == nil && n.ReversedAt == ""
	}
	if _, err := time.Parse(time.RFC3339, n.At); err != nil || n.Counterparty == nil {
		return postingNote{}, false
	}
	if _, err := time.Parse(time.RFC3339, n.ReversedAt); n.ReversedAt != "" && err != nil {
		return postingNote{}, false
	}
	return n, true
}

// minorUnits converts the account system's decimal without rounding.
func minorUnits(n json.Number, decimals int) (int64, bool) {
	r, ok := new(big.Rat).SetString(n.String())
	if !ok {
		return 0, false
	}
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)))
	if !r.IsInt() || !r.Num().IsInt64() || r.Num().Int64() <= 0 {
		return 0, false
	}
	return r.Num().Int64(), true
}

// FindCandidates implements finread.Transactions. A row that cannot be read as a transaction leaves the page incomplete: it proves no absence (A989).
func (a *Accounts) FindCandidates(ctx context.Context, scope finread.Scope, q finread.TransactionQuery) (finread.CandidatePage, error) {
	if err := q.Validate(); err != nil {
		return finread.CandidatePage{}, err
	}
	if q.Cursor != "" {
		return finread.CandidatePage{}, &finread.ReadError{Failure: finread.ReadInvalid, RawCode: "FIN:CURSOR_UNSUPPORTED"}
	}
	accounts, err := a.own(ctx, scope)
	if err != nil {
		return finread.CandidatePage{}, err
	}
	if q.AccountRef != "" {
		if !slices.Contains(accounts, q.AccountRef) {
			return finread.CandidatePage{}, fail(finread.ReadNotFound, "ADAPTER:NOT_IN_SCOPE", "")
		}
		accounts = []string{q.AccountRef}
	}
	statements, provenance, err := a.statements(ctx, accounts)
	if err != nil {
		return finread.CandidatePage{}, err
	}
	page := finread.CandidatePage{Complete: true, Provenance: provenance}
	at := map[string]time.Time{}
	from, _ := time.Parse(time.RFC3339, q.From) // Validate has parsed both
	to, _ := time.Parse(time.RFC3339, q.To)
	for _, s := range statements {
		for _, row := range s.rows {
			if row.Type.AmountHold {
				continue // a hold is not a transaction of the customer's
			}
			n, readable := readNote(row.Note)
			if readable && n.Opening {
				continue
			}
			amount, exact := minorUnits(row.Amount, s.decimals)
			if !readable || !exact || row.Type.Deposit == row.Type.Withdrawal || !refRe.MatchString(row.ExternalID) {
				page.Complete = false
				continue
			}
			c := finread.Candidate{TransactionRef: a.prefix + row.ExternalID, AccountRef: s.accountRef, Direction: finread.DirectionIncoming,
				AmountMinor: amount, Currency: s.currency, Counterparty: *n.Counterparty, OccurredAt: n.At}
			if row.Type.Withdrawal {
				c.Direction = finread.DirectionOutgoing
			}
			when, _ := time.Parse(time.RFC3339, n.At) // readNote has parsed it
			if c.Validate() != nil {
				page.Complete = false
				continue
			}
			if (q.From != "" && when.Before(from)) || (q.To != "" && when.After(to)) || amount < q.AmountMinMinor ||
				(q.AmountMaxMinor > 0 && amount > q.AmountMaxMinor) || (q.Counterparty != "" && c.Counterparty != q.Counterparty) {
				continue
			}
			at[c.TransactionRef] = when
			page.Items = append(page.Items, c)
		}
	}
	if len(page.Items) > q.Limit {
		return finread.CandidatePage{}, fail(finread.ReadMalformed, "200", provenance.RawHash) // never cut: that would hide some
	}
	sort.SliceStable(page.Items, func(i, j int) bool {
		x, y := page.Items[i].TransactionRef, page.Items[j].TransactionRef
		if !at[x].Equal(at[y]) {
			return at[x].After(at[y])
		}
		return x < y
	})
	return page, nil
}

// posting finds the principal's one posting of a transaction. A transaction of another principal and one that does not exist are the same answer.
func (a *Accounts) posting(ctx context.Context, scope finread.Scope, ref string) (statement, bankRow, finread.Provenance, error) {
	id, prefixed := strings.CutPrefix(ref, a.prefix)
	if !prefixed || !refRe.MatchString(id) {
		return statement{}, bankRow{}, finread.Provenance{}, fail(finread.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
	}
	accounts, err := a.own(ctx, scope)
	if err != nil {
		return statement{}, bankRow{}, finread.Provenance{}, err
	}
	statements, provenance, err := a.statements(ctx, accounts)
	if err != nil {
		return statement{}, bankRow{}, finread.Provenance{}, err
	}
	var in statement
	var found []bankRow
	for _, s := range statements {
		for _, row := range s.rows {
			if row.ExternalID == id && !row.Type.AmountHold {
				in, found = s, append(found, row)
			}
		}
	}
	switch len(found) {
	case 0:
		return statement{}, bankRow{}, finread.Provenance{}, fail(finread.ReadNotFound, "ADAPTER:NOT_IN_SCOPE", "")
	case 1:
		return in, found[0], provenance, nil
	default:
		return statement{}, bankRow{}, finread.Provenance{}, fail(finread.ReadMalformed, "200", provenance.RawHash)
	}
}

// Owns implements Owner, for the reads of the services that know no principal.
func (a *Accounts) Owns(ctx context.Context, scope finread.Scope, transactionRef string) (bool, error) {
	_, _, _, err := a.posting(ctx, scope, transactionRef)
	var re *finread.ReadError
	if errors.As(err, &re) && re.Failure == finread.ReadNotFound {
		return false, nil
	}
	return err == nil, err
}

// LedgerEntries implements finread.Ledger. What the posting does not say is unavailable, never guessed: a note that cannot be read, and a reversal
// whose time is not known.
func (a *Accounts) LedgerEntries(ctx context.Context, scope finread.Scope, transactionRef string) (finread.LedgerRead, error) {
	s, row, provenance, err := a.posting(ctx, scope, transactionRef)
	if err != nil {
		return finread.LedgerRead{}, err
	}
	unknown := finread.LedgerRead{Unavailable: true, Provenance: provenance}
	n, readable := readNote(row.Note)
	amount, exact := minorUnits(row.Amount, s.decimals)
	if !readable || n.Opening || !exact || row.Type.Deposit == row.Type.Withdrawal || (row.Reversed && n.ReversedAt == "") {
		return unknown, nil
	}
	id := strings.TrimPrefix(transactionRef, a.prefix)
	entry := finread.LedgerEntry{EntryID: "le_" + id + "_1", AccountRef: s.accountRef, TransactionRef: transactionRef, EntryType: finread.EntryCredit,
		AmountMinor: amount, Currency: s.currency, PostingStatus: finread.PostingPosted, PostedAt: n.At, Version: 1}
	if row.Type.Withdrawal {
		entry.EntryType = finread.EntryDebit
	}
	out := finread.LedgerRead{Provenance: provenance, Entries: []finread.LedgerEntry{entry}}
	if row.Reversed {
		out.Entries[0].PostingStatus, out.Entries[0].Version = finread.PostingReversed, 2
		reversal := entry
		reversal.EntryID, reversal.EntryType, reversal.PostedAt = "le_"+id+"_2", finread.EntryReversal, n.ReversedAt
		out.Entries = append(out.Entries, reversal)
	}
	for _, e := range out.Entries {
		if e.Validate() != nil {
			return unknown, nil
		}
	}
	return out, nil
}
