package origin

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

func TestWithNoVettingEveryAgentIsRefused(t *testing.T) {
	if err := refuseEveryAgent(agentauth.Client{ID: "https://agent.example/a.json"}); !errors.Is(err, agentauth.ErrAgentNotApproved) {
		t.Fatal(err)
	}
}
