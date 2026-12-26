package main

import (
	"errors"
	"net"
	"net/http"
)

var errUnhealthy = errors.New("memoryrecorder: this service does not answer")

// probeHealth asks the running process whether it answers. It adds no route: a read of the one route is refused with 405 and the SYNTHETIC mark, which only this service answers, and reaches no write path. It
// does not say that the database is reachable. The time limit is the listener's own header limit.
func probeHealth(s settings) error {
	_, port, err := net.SplitHostPort(s.listen)
	if err != nil {
		return errUnhealthy
	}
	client := &http.Client{Timeout: s.headerTimeout}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + route)
	if err != nil {
		return errUnhealthy
	}
	defer func() { _ = resp.Body.Close() }() // only the status and the mark are read
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get(syntheticHeader) != "true" {
		return errUnhealthy
	}
	return nil
}
