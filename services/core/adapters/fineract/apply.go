package fineract

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// plan is one write, fully checked, before anything is sent.
type plan struct {
	op            Op
	subject, key  string
	command       string
	id            string // the Fineract account or client number
	transactionID int64
	amountMinor   int64
	currency      string
	originalRef   string
	contact       map[string]string // Fineract member -> value
}

var (
	digitsRe   = regexp.MustCompile(`\A[1-9][0-9]{0,17}\z`)
	currencyRe = regexp.MustCompile(`\A[A-Z]{3}\z`)
	refRe      = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,100}\z`)
	phoneRe    = regexp.MustCompile(`\A\+?[0-9]{4,20}\z`)
	emailRe    = regexp.MustCompile(`\A[^@\s]{1,64}@[A-Za-z0-9.-]{1,128}\z`)
)

func encode(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("fineract: a response type does not marshal: " + err.Error()) // the types are generated structs of strings
	}
	return raw
}

func refused(code string) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption4{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "REFUSED", Code: code})
}

func unknown(class contracts.ActionConnectorV1ApplyResponseOption5TransportClass) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption5{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "TRANSPORT_UNKNOWN", TransportClass: class})
}

func duplicate(e contracts.ActionConnectorV1Effect) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption2{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "DUPLICATE", Existing: e})
}

// check turns a request into a plan, or the refusal code. Parameters are an allowlist per operation: an unknown one is refused, never dropped.
func (c *Connector) check(req contracts.ActionConnectorV1ApplyRequest) (plan, string) {
	if strings.Contains(strings.ToLower(req.Command), prohibitedWord) {
		return plan{}, "PROHIBITED_CAPABILITY"
	}
	op, known := c.cfg.Commands[req.Command]
	switch {
	case !strings.HasPrefix(string(req.SchemaVersion), "1."): // this adapter speaks action-connector.v1 only; a new major is another contract
		return plan{}, "UNSUPPORTED_CONTRACT_VERSION"
	case !known:
		return plan{}, "UNKNOWN_COMMAND"
	case req.TenantId != c.cfg.Tenant:
		return plan{}, "TENANT_MISMATCH"
	case headerKey(req.IdempotencyKey) == "":
		return plan{}, "INVALID_PARAMS"
	}
	p := plan{op: op, subject: string(req.SubjectRef), command: req.Command, key: string(req.IdempotencyKey), contact: map[string]string{}}
	allowed := map[Op][]string{Undo: {"transaction_id"}, Hold: {"amount_minor", "currency"}, Deposit: {"amount_minor", "currency", "original_ref"}, ClientUpdate: {"mobile_no", "email"}}[op]
	for name, raw := range req.Params {
		if name != "subject_ref" && !contains(allowed, name) {
			return plan{}, "INVALID_PARAMS"
		}
		var text string
		var number int64
		isText := json.Unmarshal(raw, &text) == nil
		isNumber := json.Unmarshal(raw, &number) == nil
		ok := false
		switch name {
		case "subject_ref":
			if isText && text != p.subject {
				return plan{}, "SUBJECT_MISMATCH" // the parameters map to another subject than the grant's (A886)
			}
			ok = isText
		case "transaction_id":
			p.transactionID, ok = number, isNumber && number > 0
		case "amount_minor":
			p.amountMinor, ok = number, isNumber && number > 0
		case "currency":
			p.currency, ok = text, isText && currencyRe.MatchString(text)
		case "original_ref":
			p.originalRef, ok = text, isText && refRe.MatchString(text)
		case "mobile_no":
			p.contact["mobileNo"], ok = text, isText && phoneRe.MatchString(text)
		case "email":
			p.contact["emailAddress"], ok = text, isText && emailRe.MatchString(text)
		}
		if !ok {
			return plan{}, "INVALID_PARAMS"
		}
	}
	kind, id, found := strings.Cut(p.subject, ":")
	want := c.cfg.SavingsKind
	if op == ClientUpdate {
		want = c.cfg.ClientKind
	}
	missing := (op == Undo && p.transactionID == 0) || ((op == Hold || op == Deposit) && (p.amountMinor == 0 || p.currency == "")) || (op == ClientUpdate && len(p.contact) == 0)
	if !found || kind != want || !digitsRe.MatchString(id) || missing {
		return plan{}, "INVALID_PARAMS"
	}
	p.id = id
	return p, ""
}

// holdReason is the fixed text Fineract keeps on a hold. It carries nothing from the request.
const holdReason = "governed hold"

// Apply is one governed write: check, look for the key's own effect, compare the version, write once, and report only what the answer proves.
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if c.cfg.ReadOnly {
		return refused("READ_ONLY") // A885: nothing is sent and there is no write credential to send it with
	}
	p, code := c.check(req)
	if code != "" {
		return refused(code)
	}
	before, err := c.read(ctx, p.subject)
	if err != nil {
		return refused("STATE_UNREADABLE") // nothing was sent
	}
	if effect, ok := c.effectOf(before, p.key); ok {
		return duplicate(effect)
	}
	var target transaction
	if p.op == Undo {
		found := false
		for _, t := range before.transactions {
			if t.ID == p.transactionID {
				target, found = t, true
			}
		}
		switch {
		case !found:
			return refused("SUBJECT_MISMATCH")
		case !target.Type.Deposit && !target.Type.Withdrawal:
			return refused("PROHIBITED_CAPABILITY") // undoing a hold releases it (A878); only a posting is ever undone
		case target.Reversed:
			return refused("ALREADY_REVERSED") // Fineract answers a second undo with success (A940), so this holds before the version compare
		}
	}
	// Fineract has no conditional write: this compare narrows the window between revalidation and write and does not close it (describe: writers are not fenced).
	if before.version != req.ExpectedVersion {
		return encode(contracts.ActionConnectorV1ApplyResponseOption3{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "VERSION_CONFLICT", CurrentVersion: before.version})
	}
	method, path, body := http.MethodPost, "", map[string]string{}
	switch p.op {
	case Undo:
		path = "/v1/savingsaccounts/" + p.id + "/transactions/" + strconv.FormatInt(p.transactionID, 10) + "?command=undo"
	case Hold, Deposit:
		if p.currency != before.currency {
			return refused("CURRENCY_MISMATCH")
		}
		command := "holdAmount"
		if p.op == Deposit {
			command = "deposit"
		}
		path = "/v1/savingsaccounts/" + p.id + "/transactions?command=" + command
		body = map[string]string{"transactionDate": c.cfg.Clock.Now().In(c.cfg.Zone).Format("02 January 2006"), "dateFormat": "dd MMMM yyyy", "locale": "en",
			"transactionAmount": decimal(p.amountMinor, before.decimals), "externalId": p.key}
		if p.op == Deposit {
			body["paymentTypeId"] = strconv.FormatInt(c.cfg.PaymentTypeID, 10)
		} else {
			body["reasonForBlock"] = holdReason // a hold is refused without one
		}
		if p.originalRef != "" {
			body["note"] = "refund-of:" + p.originalRef
		}
	case ClientUpdate:
		method, path, body = http.MethodPut, "/v1/clients/"+p.id, p.contact
	}
	return c.send(ctx, p, method, path, encode(body))
}

func (c *Connector) send(ctx context.Context, p plan, method, path string, body []byte) contracts.ActionConnectorV1ApplyResponse {
	status, header, _, err := c.call(ctx, c.cfg.Write, method, path, body, headerKey(contracts.CommonV1IdempotencyKeyId(p.key)))
	if err != nil {
		var timeout net.Error
		switch {
		case errors.Is(err, errNotSent):
			return refused("CREDENTIAL_UNREADABLE")
		case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()):
			return unknown("TIMEOUT")
		}
		return unknown("CONNECTION_RESET")
	}
	cached := header.Get("x-served-from-cache") != ""
	switch {
	case status == http.StatusTooEarly: // 425: the same key is still being processed
		return unknown("SILENCE")
	case status >= 500 || status == http.StatusConflict || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests:
		return unknown("SERVER_ERROR")
	case status >= 400:
		if cached { // the refusal is of an earlier request with this key, which need not be this one
			return unknown("UNPARSEABLE")
		}
		return refused("TARGET_REFUSED")
	case status < 200 || status >= 300:
		return unknown("UNPARSEABLE")
	}
	if cached {
		// Fineract scopes a key by action and entity, not by account or body, so a replayed answer proves nothing: only the subject's own record does.
		if after, err := c.read(ctx, p.subject); err == nil {
			if effect, ok := c.effectOf(after, p.key); ok {
				return duplicate(effect)
			}
		}
		return unknown("UNPARSEABLE")
	}
	// A success status is a transport fact (AGENT-21), and Fineract answers success and writes nothing for a key it saw on another account. Only the subject's own record shows the effect.
	after, err := c.read(ctx, p.subject)
	if err != nil {
		return unknown("UNPARSEABLE")
	}
	effect, ok := c.confirm(p, after)
	if !ok {
		return unknown("UNPARSEABLE")
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption1{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "APPLIED", Effect: effect})
}

// confirm looks for the write in the subject's record as read after it.
func (c *Connector) confirm(p plan, after subjectState) (contracts.ActionConnectorV1Effect, bool) {
	effect := contracts.ActionConnectorV1Effect{Command: p.command, AppliedAt: timestamp(c.cfg.Clock.Now())}
	switch p.op {
	case Hold, Deposit:
		for _, t := range after.transactions {
			if t.ExternalID == p.key && !t.Reversed && ((p.op == Hold && t.Type.AmountHold) || (p.op == Deposit && t.Type.Deposit)) {
				effect.EffectRef = "savings:" + p.id + ":tx:" + strconv.FormatInt(t.ID, 10)
				return effect, true
			}
		}
	case Undo:
		for _, t := range after.transactions {
			if t.ID == p.transactionID && t.Reversed {
				effect.EffectRef = "savings:" + p.id + ":tx:" + strconv.FormatInt(t.ID, 10)
				return effect, true
			}
		}
	case ClientUpdate:
		mobile, setMobile := p.contact["mobileNo"]
		email, setEmail := p.contact["emailAddress"]
		if (!setMobile || after.mobile == mobile) && (!setEmail || after.email == email) {
			effect.EffectRef = "client:" + p.id
			return effect, true
		}
	}
	return contracts.ActionConnectorV1Effect{}, false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortedCommands(m map[string]Op) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
