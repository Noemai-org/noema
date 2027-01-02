package oidcidp

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// ErrConfig is a missing or unusable setting. There are no defaults (AGENT-16).
var ErrConfig = errors.New("oidcidp: a missing or unusable setting")

// ErrUnavailable is the provider's directory not answering as an answer: the question was not answered, which is never "in force".
var ErrUnavailable = errors.New("oidcidp: the identity provider did not answer")

func invalid(why string) error { return fmt.Errorf("%w: %s", session.ErrInvalid, why) }

func config(why string) error { return fmt.Errorf("%w: %s", ErrConfig, why) }
