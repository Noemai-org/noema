// Package testpg gives tests a real PostgreSQL database of their own (REQ-TST-004: no in-memory stand-in).
// It reads the URL of a server whose user may create databases from MOCK_DESTINATION_TEST_DATABASE_URL and hands each test a fresh
// database that is dropped afterwards. A missing variable fails the test; it never skips it. scripts/test.sh starts a
// throwaway server when needed.
package testpg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// EnvVar names the variable holding the server URL.
const EnvVar = "MOCK_DESTINATION_TEST_DATABASE_URL"

// New creates a database for t and returns its DSN; the database is dropped when the test ends.
func New(t testing.TB) string {
	t.Helper()
	base := os.Getenv(EnvVar)
	if base == "" {
		t.Fatalf("%s is not set: tests run against a real PostgreSQL. Run scripts/test.sh, or point the variable at a server", EnvVar)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to the test server: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }() // setup is over by now; a close error cannot change what the test sees
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	name := "mock_destination_test_" + hex.EncodeToString(suffix[:])
	if _, err := conn.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		c2, cancel2 := context.WithTimeout(context.Background(), time.Minute)
		defer cancel2()
		cc, err := pgx.Connect(c2, base)
		if err != nil {
			return
		}
		defer func() { _ = cc.Close(c2) }() // cleanup; a close error cannot change what the test sees
		if _, err := cc.Exec(c2, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
			t.Logf("drop test database %s: %v", name, err)
		}
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("%s is not a URL: %v", EnvVar, err)
	}
	u.Path = "/" + name
	return u.String()
}
