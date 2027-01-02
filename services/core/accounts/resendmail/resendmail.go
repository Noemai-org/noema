// Package resendmail is the accounts Mailer over Resend (the Founder chose Resend on 2 Jan 2027; OD-P-364). Queue only writes to a bounded in-memory queue and returns, so the provider's
// speed never shows in a caller's timing; a worker (Run) posts each message to the provider's HTTPS API with the key in a header. A message is plain text with no HTML part, so there is no
// link for a provider to rewrite for tracking; open and click tracking are also off on the sending domain, which is the Founder's setting in the provider's dashboard and not something
// this code can check. A decoy is dropped and never sent. A failed delivery is reported as a fixed word: never the key, an address or the provider's text. Redirects are never followed, so
// the key cannot go to another host, and the response read is capped.
//
// The queue is in memory, so a message queued when the process stops is lost; a person asks again. A durable outbox is a later decision. Every value is required and none has a default.
package resendmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
)

// Config is every value the mailer needs. The subjects and bodies are the product's words (a copy file's), and a body holds {link}, and {code} for a recovery.
type Config struct {
	Endpoint         string
	APIKey           string
	From             string
	QueueSize        int
	Timeout          time.Duration
	MaxResponseBytes int64
	RecoverySubject  string
	RecoveryBody     string
	RecoveryLinkBase string
	InviteSubject    string
	InviteBody       string
	InviteLinkBase   string
}

func (c Config) validate() error {
	u, err := url.Parse(c.Endpoint)
	switch {
	case err != nil || c.Endpoint == "":
		return errors.New("resendmail: Endpoint is required")
	case u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")):
		return errors.New("resendmail: Endpoint must be https (http only to the loopback address, for a test server)")
	case c.APIKey == "":
		return errors.New("resendmail: APIKey is required (a file-mounted secret)")
	case c.From == "" || c.QueueSize <= 0 || c.Timeout <= 0 || c.MaxResponseBytes <= 0:
		return errors.New("resendmail: From, QueueSize, Timeout and MaxResponseBytes are Founder values with no default")
	case c.RecoverySubject == "" || c.InviteSubject == "" || c.RecoveryLinkBase == "" || c.InviteLinkBase == "":
		return errors.New("resendmail: the subjects and the link bases are required")
	case !strings.Contains(c.RecoveryBody, "{link}") || !strings.Contains(c.InviteBody, "{link}"):
		return errors.New("resendmail: every body must hold {link}")
	}
	return nil
}

type outgoing struct{ to, subject, text string }

// Mailer implements accounts.Mailer.
type Mailer struct {
	cfg      Config
	q        chan outgoing
	client   *http.Client
	onFailed func(reason string)
}

// New validates the config. onFailed is told of a failed delivery with a fixed word and nothing else.
func New(c Config, onFailed func(reason string)) (*Mailer, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	if onFailed == nil {
		return nil, errors.New("resendmail: onFailed is required")
	}
	return &Mailer{cfg: c, q: make(chan outgoing, c.QueueSize), onFailed: onFailed, client: &http.Client{
		Timeout:       c.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

var errQueueFull = errors.New("resendmail: the queue is full")

func (m *Mailer) enqueue(o outgoing) error {
	select {
	case m.q <- o:
		return nil
	default:
		return errQueueFull
	}
}

// Queue takes a recovery message. A decoy is dropped.
func (m *Mailer) Queue(_ context.Context, msg accounts.RecoveryMessage) error {
	if msg.Decoy {
		return nil
	}
	text := strings.NewReplacer("{link}", m.cfg.RecoveryLinkBase+url.QueryEscape(msg.Token), "{code}", msg.Code).Replace(m.cfg.RecoveryBody)
	return m.enqueue(outgoing{msg.Email, m.cfg.RecoverySubject, text})
}

// QueueInvite takes an invitation message.
func (m *Mailer) QueueInvite(_ context.Context, msg accounts.InviteMessage) error {
	text := strings.NewReplacer("{link}", m.cfg.InviteLinkBase+url.QueryEscape(msg.Token)).Replace(m.cfg.InviteBody)
	return m.enqueue(outgoing{msg.Email, m.cfg.InviteSubject, text})
}

// Run delivers queued messages until the context ends.
func (m *Mailer) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case o := <-m.q:
			if err := m.send(ctx, o); err != nil {
				m.onFailed("delivery_failed")
			}
		}
	}
}

func (m *Mailer) send(ctx context.Context, o outgoing) error {
	body, err := json.Marshal(map[string]any{"from": m.cfg.From, "to": []string{o.to}, "subject": o.subject, "text": o.text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return errors.New("resendmail: request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, m.cfg.MaxResponseBytes))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return errors.New("resendmail: not accepted")
	}
	return nil
}
