// passive.go contains passive stream (server) implementation.
package stream

import (
	"crypto/tls"
	"net"
	"os"
	"sync"

	"github.com/laik/ovs-look/pkg/poller"
)

// PassiveStream represents a passive stream that accepts connections.
type PassiveStream struct {
	mu       sync.RWMutex
	name     string
	listener net.Listener
	dscp     int
}

// Listen creates a passive stream that listens for connections.
func Listen(name string) (*PassiveStream, error) {
	return ListenWithDSCP(name, DefaultDSCP)
}

// ListenWithDSCP creates a passive stream with a specific DSCP value.
func ListenWithDSCP(name string, dscp int) (*PassiveStream, error) {
	cls := findStreamClass(name)
	if cls == nil {
		return nil, ErrInvalidName
	}

	suffix := name[len(cls.name)+1:]
	return cls.listen(suffix, dscp)
}

// listenUnixStream creates a Unix domain socket listener.
func listenUnixStream(path string, dscp int) (*PassiveStream, error) {
	// Remove existing socket file if present
	os.Remove(path)

	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}

	return &PassiveStream{
		name:     "punix:" + path,
		listener: listener,
		dscp:     dscp,
	}, nil
}

// listenTCPStream creates a TCP listener.
func listenTCPStream(address string, dscp int) (*PassiveStream, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}

	return &PassiveStream{
		name:     "ptcp:" + address,
		listener: listener,
		dscp:     dscp,
	}, nil
}

// listenSSLStream creates an SSL/TLS listener.
func listenSSLStream(address string, dscp int) (*PassiveStream, error) {
	// TODO: Load proper certificates
	cert, err := tls.LoadX509KeyPair("server.crt", "server.key")
	if err != nil {
		// If no certificates, create a self-signed one for testing
		return nil, err
	}

	config := &tls.Config{
		Certificates: []tls.Certificate{cert},
	}

	listener, err := tls.Listen("tcp", address, config)
	if err != nil {
		return nil, err
	}

	return &PassiveStream{
		name:     "pssl:" + address,
		listener: listener,
		dscp:     dscp,
	}, nil
}

// Name returns the passive stream name.
func (ps *PassiveStream) Name() string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return ps.name
}

// Accept accepts a new connection and returns a Stream.
func (ps *PassiveStream) Accept() (*Stream, error) {
	ps.mu.RLock()
	listener := ps.listener
	ps.mu.RUnlock()

	conn, err := listener.Accept()
	if err != nil {
		return nil, err
	}

	name := ps.name
	// Change prefix from passive to active (punix -> unix, ptcp -> tcp, etc.)
	if len(name) > 1 && name[0] == 'p' {
		name = name[1:]
	}

	return New(conn, name), nil
}

// Close closes the passive stream.
func (ps *PassiveStream) Close() error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if ps.listener != nil {
		err := ps.listener.Close()
		ps.listener = nil
		return err
	}
	return nil
}

// Wait registers with a poller for accept availability.
func (ps *PassiveStream) Wait(p *poller.Poller) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	if ps.listener != nil {
		p.WaitListener(ps.listener, poller.POLLIN)
	}
}

// IsValidPassiveName returns true if the name is a valid passive stream name.
func IsValidPassiveName(name string) bool {
	if len(name) < 2 {
		return false
	}
	// Passive names start with 'p' (punix, ptcp, pssl)
	if name[0] != 'p' {
		return false
	}
	return IsValidName(name[1:])
}

// NeedsProbesPassive returns true if the passive stream type needs periodic probes.
func NeedsProbesPassive(name string) bool {
	if len(name) < 2 || name[0] != 'p' {
		return false
	}
	return NeedsProbes(name[1:])
}
