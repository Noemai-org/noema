package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// noMessage is the version of a handoff with no message seen. It is a version token, not a statement that there is none.
const noMessage = "none-seen"

// target is the engine's view of the one channel.
type target struct {
	cfg  Config
	api  *client
	mu   sync.Mutex
	sent map[string]dispatch // by handoff: what this process has posted, or may have
}

type dispatch struct{ key, digest string }

func identity(posterTeam, readerTeam, bot, user string) string {
	return strings.Join([]string{posterTeam, readerTeam, bot, user}, "/")
}

type who struct {
	Team string `json:"team_id"`
	User string `json:"user_id"`
	Bot  string `json:"bot_id"`
}

// Identity asks auth.test about both credentials: the posting one must be the configured author, and both must be in the configured workspace. It is the one use of the posting credential outside
// a post; no read of an effect uses it (INV-38).
func (t *target) Identity(ctx context.Context) (connectorsdk.Identity, error) {
	post, err := credential(t.cfg.PostTokenFile)
	if err != nil {
		return connectorsdk.Identity{}, err
	}
	if read, err := credential(t.cfg.ReadTokenFile); err != nil || read == post {
		return connectorsdk.Identity{}, connectorsdk.ErrNotAuthenticated
	}
	var poster, reader who
	if err := t.api.get(ctx, t.cfg.PostTokenFile, "auth.test", nil, &poster); err != nil {
		return connectorsdk.Identity{}, err
	}
	if err := t.api.get(ctx, t.cfg.ReadTokenFile, "auth.test", nil, &reader); err != nil {
		return connectorsdk.Identity{}, err
	}
	return connectorsdk.Identity{System: t.cfg.Host, Tenant: identity(poster.Team, reader.Team, poster.Bot, poster.User)}, nil
}

type channelMessage struct {
	Type     string   `json:"type"`
	Subtype  string   `json:"subtype"`
	TS       string   `json:"ts"`
	User     string   `json:"user"`
	BotID    string   `json:"bot_id"`
	Metadata metadata `json:"metadata"`
}

type page struct {
	Messages []json.RawMessage `json:"messages"`
	HasMore  *bool             `json:"has_more"`
	Limited  bool              `json:"is_limited"`
	Meta     struct {
		Next string `json:"next_cursor"`
	} `json:"response_metadata"`
}

// Read looks a handoff up in the history of the one channel, newest page first, by the reference in the metadata of our own bot's messages.
//
// The scan is complete only when every page back to the lookback was read. A page that fails, a page whose cursor is missing, a history the target says is limited, and more pages than allowed
// all make it incomplete. An incomplete scan that saw no message of the handoff is an error, so it is never read as "no message": find_effect answers NOT_YET_KNOWN and an apply sends nothing.
// An incomplete scan that did see one keeps it: a message that was read is there.
func (t *target) Read(ctx context.Context, subject string) (connectorsdk.Snapshot, error) {
	handoff, ok := handoffOf(subject)
	if !ok {
		return connectorsdk.Snapshot{}, errAnswer // another kind of subject: nothing is sent
	}
	found, err := t.scan(ctx, handoff)
	if err != nil && len(found) == 0 {
		return connectorsdk.Snapshot{}, err
	}
	slices.SortFunc(found, func(a, b connectorsdk.Observed) int { return strings.Compare(a.Effect.EffectRef, b.Effect.EffectRef) }) // the first message is the effect
	version := noMessage
	if len(found) > 0 {
		version = fmt.Sprintf("seen-%d-%s", len(found), found[0].Effect.EffectRef)
	}
	return connectorsdk.Snapshot{Version: version, Effects: found, State: map[string]json.RawMessage{"messages_seen": json.RawMessage(strconv.Itoa(len(found))),
		"scan_complete": json.RawMessage(strconv.FormatBool(err == nil)), "absence_proven": json.RawMessage("false")}}, nil
}

func (t *target) scan(ctx context.Context, handoff string) ([]connectorsdk.Observed, error) {
	var found []connectorsdk.Observed
	q := url.Values{"channel": {t.cfg.Channel}, "limit": {strconv.Itoa(t.cfg.PageLimit)}, "include_all_metadata": {"true"},
		"oldest": {fmt.Sprintf("%d.000000", t.cfg.Clock.Now().Add(-t.cfg.Lookback).Unix())}}
	for range t.cfg.MaxPages {
		var p page
		if err := t.api.get(ctx, t.cfg.ReadTokenFile, "conversations.history", q, &p); err != nil {
			return found, err
		}
		if p.HasMore == nil || p.Messages == nil {
			return found, errAnswer
		}
		for _, raw := range p.Messages {
			if o, ok := t.ours(raw, handoff); ok {
				found = append(found, o)
			}
		}
		switch {
		case p.Limited, *p.HasMore && p.Meta.Next == "":
			return found, errAnswer // there is more and it cannot be reached
		case !*p.HasMore:
			return found, nil
		}
		q.Set("cursor", p.Meta.Next)
	}
	return found, errAnswer
}

var tsRe = regexp.MustCompile(`\A([0-9]{10})\.[0-9]{6}\z`)

// ours reads one message. It is evidence only if our own bot wrote it and its reference is of this handoff: a message of anyone else, whatever it carries, is not. The text is never read: a
// reply or an edit is data, never an instruction (A1873).
func (t *target) ours(raw json.RawMessage, handoff string) (connectorsdk.Observed, bool) {
	var m channelMessage
	if json.Unmarshal(raw, &m) != nil || m.Type != "message" || (m.Subtype != "" && m.Subtype != "bot_message") || m.BotID != t.cfg.BotID || (m.User != "" && m.User != t.cfg.BotUser) ||
		m.Metadata.EventType != eventType {
		return connectorsdk.Observed{}, false
	}
	ref, key, digest, ok := parseReference(m.Metadata.EventPayload.Reference)
	ts := tsRe.FindStringSubmatch(m.TS)
	if !ok || ref != handoff || ts == nil {
		return connectorsdk.Observed{}, false
	}
	at, err := strconv.ParseInt(ts[1], 10, 64)
	if err != nil {
		return connectorsdk.Observed{}, false
	}
	return connectorsdk.Observed{Key: key, PayloadDigest: digest, Effect: contracts.ActionConnectorV1Effect{EffectRef: t.cfg.Channel + ":" + m.TS, Command: Command,
		AppliedAt: contracts.CommonV1Timestamp(time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05Z"))}}, true
}

type post struct {
	Channel     string   `json:"channel"`
	Text        string   `json:"text"`
	Metadata    metadata `json:"metadata"`
	Mrkdwn      bool     `json:"mrkdwn"`
	Parse       string   `json:"parse"`
	LinkNames   bool     `json:"link_names"`
	UnfurlLinks bool     `json:"unfurl_links"`
	UnfurlMedia bool     `json:"unfurl_media"`
}

// Write posts the message once. The post is refused before it is sent when the handoff already has a message, and it is not sent again when this process has already posted it and has not seen
// it: the first may still appear (A1872), so the answer is unknown, not refused. That memory is per process; after a restart the lookup by reference is what finds the first message.
func (t *target) Write(ctx context.Context, w connectorsdk.Write) connectorsdk.Wire {
	handoff, ok := handoffOf(w.Subject)
	words, err := text(w.Params)
	if !ok || err != nil || w.ExpectedVersion != noMessage {
		return connectorsdk.Wire{Err: fmt.Errorf("%w: the handoff has a message or cannot be written", connectorsdk.ErrNotSent)}
	}
	body, err := json.Marshal(post{Channel: t.cfg.Channel, Text: words, Parse: "none", Metadata: metadata{EventType: eventType, EventPayload: payload{Reference: reference(handoff, w.Key, w.Digest)}}})
	if err != nil {
		return connectorsdk.Wire{Err: fmt.Errorf("%w: the message cannot be built", connectorsdk.ErrNotSent)}
	}
	if err := t.begin(handoff, dispatch{w.Key, w.Digest}); err != nil {
		return connectorsdk.Wire{Err: err}
	}
	status, raw, err := t.api.call(ctx, t.cfg.PostTokenFile, "chat.postMessage", nil, body)
	wire := outcome(status, raw, err)
	if c := connectorsdk.ClassifyWire(wire).Class; c == connectorsdk.WireNotSent || c == connectorsdk.WireRejected {
		t.forget(handoff) // refused before anything was stored: the handoff has no message of ours in flight
	}
	return wire
}

// begin records a post before it is sent. The same post again is an unknown outcome with nothing sent; another post of the same handoff is not sent.
func (t *target) begin(handoff string, d dispatch) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch before, again := t.sent[handoff]; {
	case !again:
		t.sent[handoff] = d
		return nil
	case before == d:
		return errLost
	}
	return fmt.Errorf("%w: another message of the handoff is in flight", connectorsdk.ErrNotSent)
}

func (t *target) forget(handoff string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.sent, handoff)
}

// outcome turns the answer of a post into what the transport saw. An ok:false that the documentation puts before the store is a refusal; every other ok:false, and every answer that cannot be
// read, is a 2xx whose body proves nothing, and the read-back decides. An ok:true is a transport fact, never a delivery (AGENT-21).
func outcome(status int, raw []byte, err error) connectorsdk.Wire {
	if errors.Is(err, errAnswer) { // too long to read: the read-back decides
		return connectorsdk.Wire{Status: status, BodyUnusable: true}
	}
	if err != nil {
		return connectorsdk.Wire{Status: status, Err: err}
	}
	var v verdict
	if status != http.StatusOK || json.Unmarshal(raw, &v) != nil || v.OK == nil {
		return connectorsdk.Wire{Status: status, BodyUnusable: true}
	}
	switch {
	case *v.OK:
		return connectorsdk.Wire{Status: status}
	case isCredential(v.Error):
		return connectorsdk.Wire{Status: http.StatusUnauthorized}
	case v.Error == "ratelimited" || v.Error == "rate_limited":
		return connectorsdk.Wire{Status: http.StatusTooManyRequests}
	case slices.Contains(preStore, v.Error):
		return connectorsdk.Wire{Status: http.StatusBadRequest}
	}
	return connectorsdk.Wire{Status: status, BodyUnusable: true}
}
