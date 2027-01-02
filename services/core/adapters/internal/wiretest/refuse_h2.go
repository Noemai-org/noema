// Package wiretest is test support for the connectors' one-send tests (A2081, A2282, A2320; design v4.3 §11.3). It is imported by tests only.
//
// RefusingTarget is a TLS target that counts, at its own end, every request that reaches it, and answers none: an HTTP/2 stream is answered RST_STREAM with REFUSED_STREAM (the
// code that lets Go's HTTP/2 transport send a body-less request again on its own), and an HTTP/1.1 request is hung up on with no byte of answer. The count is the target's own, so
// a client that resends shows as more than one. SYNTHETIC.
package wiretest

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

const (
	framePreface   = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
	frameHeaders   = 0x1
	frameRSTStream = 0x3
	frameSettings  = 0x4
	flagAck        = 0x1
	refusedStream  = 0x7
)

// RefusingTarget is the running target.
type RefusingTarget struct {
	URL   string         // https://127.0.0.1:port
	Roots *x509.CertPool // the roots a client trusts it by
	n     atomic.Int64   // requests that reached it
	h2    atomic.Int64   // of those, the ones that came over HTTP/2
	ln    net.Listener
}

// Requests is the number of requests that reached the target, over either protocol.
func (r *RefusingTarget) Requests() int { return int(r.n.Load()) }

// OverHTTP2 is how many of them came over HTTP/2.
func (r *RefusingTarget) OverHTTP2() int { return int(r.h2.Load()) }

// Start runs the target until the test ends.
func Start(t testing.TB) *RefusingTarget {
	t.Helper()
	cert := httptest.NewUnstartedServer(http.NotFoundHandler())
	cert.StartTLS()
	cfg := cert.TLS.Clone()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	cert.Close()
	cfg.NextProtos = []string{"h2", "http/1.1"}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	r := &RefusingTarget{URL: "https://" + ln.Addr().String(), Roots: roots, ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go r.serve(c)
		}
	}()
	return r
}

func (r *RefusingTarget) serve(c net.Conn) {
	defer c.Close()
	tc := c.(*tls.Conn)
	if err := tc.Handshake(); err != nil {
		return
	}
	if tc.ConnectionState().NegotiatedProtocol != "h2" {
		r.serveHTTP1(c)
		return
	}
	pre := make([]byte, len(framePreface))
	if _, err := io.ReadFull(c, pre); err != nil || string(pre) != framePreface {
		return
	}
	_, _ = c.Write([]byte{0, 0, 0, frameSettings, 0, 0, 0, 0, 0}) // our (empty) SETTINGS
	for {
		var h [9]byte
		if _, err := io.ReadFull(c, h[:]); err != nil {
			return
		}
		length := int(h[0])<<16 | int(h[1])<<8 | int(h[2])
		if _, err := io.CopyN(io.Discard, c, int64(length)); err != nil {
			return
		}
		switch {
		case h[3] == frameSettings && h[4]&flagAck == 0:
			_, _ = c.Write([]byte{0, 0, 0, frameSettings, flagAck, 0, 0, 0, 0})
		case h[3] == frameHeaders:
			r.n.Add(1)
			r.h2.Add(1)
			out := []byte{0, 0, 4, frameRSTStream, 0, h[5], h[6], h[7], h[8], 0, 0, 0, 0}
			binary.BigEndian.PutUint32(out[9:], refusedStream)
			_, _ = c.Write(out)
		}
	}
}

func (r *RefusingTarget) serveHTTP1(c net.Conn) {
	var head bytes.Buffer
	buf := make([]byte, 1)
	for !bytes.HasSuffix(head.Bytes(), []byte("\r\n\r\n")) {
		if _, err := c.Read(buf); err != nil {
			return
		}
		head.Write(buf)
	}
	r.n.Add(1) // taken, and hung up on with no byte of answer
}
