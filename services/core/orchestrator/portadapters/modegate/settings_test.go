package modegate_test

// A2285 (REQ-TRU-017, REQ-SEC-004; INV-12, INV-16): whether the enterprise ever set a capability's mode, read over the tenant's own Trust login of a real PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func (w *world) settings() *modegate.Settings {
	w.t.Helper()
	s, err := modegate.NewSettings(w.trust, 20*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

func has(t *testing.T, s *modegate.Settings, tenant, capability string) bool {
	t.Helper()
	ok, err := s.HasMode(ctx(t), tenant, capability)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// A setting of one tenant and one capability is that tenant's and that capability's alone.
func TestA2285ASettingIsTheTenantsAndTheCapabilitysOwn(t *testing.T) {
	w := newWorld(t)
	s := w.settings()
	if has(t, s, tenantA, capID) {
		t.Error("nothing was ever set, and the capability is said to have a mode")
	}
	w.set(tenantA, 0, true, modes.WriteGoverned)
	if !has(t, s, tenantA, capID) {
		t.Error("the mode is set and not seen")
	}
	if has(t, s, tenantB, capID) {
		t.Error("another tenant's setting was read (REQ-SEC-004)")
	}
	if has(t, s, tenantA, capID+"_two") {
		t.Error("another capability's setting was read")
	}
}

// OFF is a setting the enterprise made. It allows no write, which the grant's own gate says; it is not a mode nobody set.
func TestA2285AModeSetToOffIsASetting(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.lower(tenantA, false, modes.WriteOff)
	if !has(t, w.settings(), tenantA, capID) {
		t.Error("a mode set to OFF is said to be not set")
	}
}

// What cannot be read is an error and never an answer: a tenant with no login, an empty name, an ended context, a closed pool.
func TestA2285WhatCannotBeReadIsAnError(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	s := w.settings()
	ended, cancel := context.WithCancel(ctx(t))
	cancel()
	for name, ask := range map[string]func() (bool, error){
		"a tenant with no login": func() (bool, error) { return s.HasMode(ctx(t), "ten_none", capID) },
		"no tenant":              func() (bool, error) { return s.HasMode(ctx(t), "", capID) },
		"no capability":          func() (bool, error) { return s.HasMode(ctx(t), tenantA, "") },
		"an ended context":       func() (bool, error) { return s.HasMode(ended, tenantA, capID) },
		"no reader":              func() (bool, error) { return (*modegate.Settings)(nil).HasMode(ctx(t), tenantA, capID) },
	} {
		if ok, err := ask(); err == nil || ok {
			t.Errorf("%s: %v, %v, want an error and false", name, ok, err)
		}
	}
	for name, make := range map[string]func() (*modegate.Settings, error){
		"no login": func() (*modegate.Settings, error) { return modegate.NewSettings(nil, time.Second) },
		"no pool": func() (*modegate.Settings, error) {
			return modegate.NewSettings(map[string]*pgxpool.Pool{tenantA: nil}, time.Second)
		},
		"no time limit": func() (*modegate.Settings, error) { return modegate.NewSettings(w.trust, 0) },
	} {
		if _, err := make(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
