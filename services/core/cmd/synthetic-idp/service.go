package main

import (
	"crypto/ecdsa"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// service.go: the login service's handlers (A2222). Stub of the red commit.

// Config is everything the service needs. Nothing has a default (AGENT-16).
type Config struct {
	Profile      string // "test" or "bench"
	Issuer       string
	Kid          string
	Key          *ecdsa.PrivateKey
	Credential   string // the bearer credential the directory asks for
	ClientID     string
	ClientSecret string
	Redirects    []string // the registered redirect addresses, matched exactly
	GroupsClaim  string
	Users        func() (Users, error)
	IDTokenTTL   time.Duration
	CodeTTL      time.Duration
	MaxPending   int
	Clock        clock.Clock
}

// Service is the login service.
type Service struct{}

// NewService checks the configuration and builds the service.
func NewService(c Config) (*Service, error) { return &Service{}, nil }

// DirectoryHandler serves the directory answer and the key set.
func (s *Service) DirectoryHandler() http.Handler { return http.HandlerFunc(notBuilt) }

// ConsoleHandler serves the authorize and token endpoints and the key set.
func (s *Service) ConsoleHandler() http.Handler { return http.HandlerFunc(notBuilt) }

// KeysDocument is the public key set as a JWKS document.
func (s *Service) KeysDocument() []byte { return nil }

func notBuilt(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not built", http.StatusNotImplemented)
}
