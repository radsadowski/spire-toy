// Package portmux splits a single TCP port into a TLS listener and a
// plaintext listener, using the cmux-style approach: the first bytes of each
// connection decide which server gets it.
package portmux

import (
	"net"
	"time"

	"github.com/soheilhy/cmux"
)

// Listeners holds the two protocol listeners behind one TCP port.
type Listeners struct {
	// TLS receives connections that start with a TLS handshake.
	TLS net.Listener
	// Plain receives every other connection (plaintext gRPC / h2c).
	Plain net.Listener

	mux  cmux.CMux
	addr net.Addr
}

// Listen binds addr and returns a TLS/plaintext split of the same port.
// readTimeout bounds how long the sniffer waits for the first bytes on a
// new connection.
func Listen(addr string, readTimeout time.Duration) (*Listeners, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return split(ln, readTimeout), nil
}

func split(ln net.Listener, readTimeout time.Duration) *Listeners {
	m := cmux.New(ln)
	if readTimeout > 0 {
		m.SetReadTimeout(readTimeout)
	}
	return &Listeners{
		TLS:   m.Match(cmux.TLS()),
		Plain: m.Match(cmux.Any()),
		mux:   m,
		addr:  ln.Addr(),
	}
}

// Addr reports the address the underlying listener bound.
func (l *Listeners) Addr() net.Addr {
	return l.addr
}

// Serve runs the multiplexer and blocks until Close or an error.
func (l *Listeners) Serve() error {
	return l.mux.Serve()
}

// Close stops the multiplexer and the underlying listener.
func (l *Listeners) Close() {
	l.mux.Close()
}
