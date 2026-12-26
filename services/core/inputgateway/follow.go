package inputgateway

import (
	"context"
	"errors"
	"fmt"
)

// A follow-up is an input whose body names the conversation it continues (INP-01, A1973; REQ-INP-004; INV-12). The gateway decides nothing about it: it asks the core, for the session's own tenant
// and principal, which investigation the input is recorded in, and records it there or, for a conversation that has ended, as the first input of a new one that names the old.

var (
	// ErrNoConversation is a conversation that is not this session's: unknown, another person's or another tenant's, one answer for all. Nothing was recorded for the caller to see.
	ErrNoConversation = errors.New(prefix + "no such conversation")
	// ErrConversationMoved is a recorded follow-up whose conversation went on without it (a write was sent, or it ended, before the message could be taken). A new message, with a new request id,
	// starts a linked conversation.
	ErrConversationMoved = errors.New(prefix + "the conversation went on without this message")
)

// Bind says where a follow-up is recorded: the correlation of the open investigation, or "" when a new investigation is to be started that links the one named. ErrNoConversation is the one
// refusal; any other error means it could not tell, and the input is refused with nothing recorded.
type Bind func(ctx context.Context, id Identity, conversationRef string) (correlationID string, err error)

// PackOf says which pack the named conversation runs in, or "" when it needs none said or none is known; the pack admission then judges that like a declaration. It is asked only for a follow-up
// whose body declares no pack, on every delivery of it, and it refuses as Bind does.
type PackOf func(ctx context.Context, id Identity, conversationRef string) (packRef string, err error)

// packOfFollowUp is the pack of the input: the one its body declares, or for a follow-up that declares none the conversation's own. The hash of the body is not touched: it is of what the client sent.
func (g *Gateway) packOfFollowUp(ctx context.Context, id Identity, in input) (string, error) {
	if in.conversationRef == "" || in.packRef != "" || g.packOf == nil {
		return in.packRef, nil
	}
	ref, err := g.packOf(ctx, id, in.conversationRef)
	switch {
	case errors.Is(err, ErrNoConversation):
		return "", ErrNoConversation
	case err != nil:
		return "", fmt.Errorf("%w: the pack of the conversation cannot be read: %v", ErrStart, err)
	}
	return ref, nil
}

// chainOf is the correlation a new input is recorded under, and the conversation it links when that is a new one.
func (g *Gateway) chainOf(ctx context.Context, id Identity, in input) (corr, linked string, err error) {
	if in.conversationRef != "" && g.bind != nil {
		corr, err = g.bind(ctx, id, in.conversationRef)
		switch {
		case errors.Is(err, ErrNoConversation):
			return "", "", ErrNoConversation
		case err != nil:
			return "", "", fmt.Errorf("%w: the conversation cannot be read: %v", ErrStart, err)
		case corr != "":
			return corr, "", nil
		}
		linked = in.conversationRef
	}
	corr, err = g.ids.ID("corr")
	if err != nil {
		return "", "", fmt.Errorf("%w: correlation id: %v", ErrRecord, err)
	}
	return corr, linked, nil
}

// started is the error of a turn the orchestrator did not take.
func started(err error) error {
	if errors.Is(err, ErrConversationMoved) {
		return ErrConversationMoved
	}
	return fmt.Errorf("%w: %v", ErrStart, err)
}
