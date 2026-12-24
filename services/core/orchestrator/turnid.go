package orchestrator

import "context"

type turnKey struct{}

// WithTurnID returns ctx carrying the client's request ID of the turn the run answers (A581). A port that must key a record by the turn (Trust's ESCALATE reached before the policy was evaluated,
// A663, EC-E16) reads it with TurnIDFrom; it is a typed value from the turn, never text a model or a user wrote (AGENT-09).
func WithTurnID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, turnKey{}, id)
}

// TurnIDFrom is the request ID of the turn WithTurnID put in ctx, or "" when the run put none.
func TurnIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(turnKey{}).(string)
	return id
}
