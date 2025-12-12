// Package stream provides bidirectional byte streams for OVS operations.
package stream

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/laik/ovs-look/pkg/poller"
	"github.com/laik/ovs-look/pkg/socketutil"
	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("stream")

// State represents the connection state.
type State int

const (
	// StateConnecting indicates the connection is in progress.
	StateConnecting State = iota
	// StateConnected indicates the connection is established.
	StateConnected
	// StateDisconnected indicates the connection is closed.
	StateDisconnected
)

// String returns a string representation of the state.
func (s State) String() string {
	switch s {
	case StateConnecting:
		return "connecting"
	case StateConnected:
		return "connected"
	case StateDisconnected:
		return "disconnected"
	default:
		return "unknown"
	}
}

// WaitType represents what to wait for.
type WaitType int

const (
	// WaitConnect waits for connection completion.
	WaitConnect WaitType = iota
	// WaitRecv waits for data to be received.
	WaitRecv
	// WaitSend waits for buffer room available.
	WaitSend
)

// Default DSCP value (IPTOS_PREC_INTERNETCONTROL >> 2).
const DefaultDSCP = 0xc0 >> 2

// Common errors.
var (
	ErrNotConnected     = errors.New("not connected")
	ErrWouldBlock       = errors.New("operation would block")
	ErrConnectionClosed = errors.New("connection closed")
	ErrInvalidName      = errors.New("invalid stream name")
)

// Stream represents a bidirectional byte stream.
type Stream struct {
	mu     sync.RWMutex
	name   string
	conn   net.Conn
	state  State
	err    error
	dscp   int
	ctx    context.Context
	cancel context.CancelFunc
}

// streamClass represents a stream class for different connection types.
type streamClass struct {
	name       string
	needsProbe bool
	open       func(suffix string, dscp int) (*Stream, error)
	listen     func(suffix string, dscp int) (*PassiveStream, error)
}

var (
	streamClasses   = make(map[string]*streamClass)
	streamClassesMu sync.RWMutex
)

func init() {
	// Register Unix stream class
	RegisterStreamClass("unix", false, openUnixStream, listenUnixStream)
	// Register TCP stream class
	RegisterStreamClass("tcp", true, openTCPStream, listenTCPStream)
	// Register SSL stream class
	RegisterStreamClass("ssl", true, openSSLStream, listenSSLStream)
}

// RegisterStreamClass registers a new stream class.
func RegisterStreamClass(name string, needsProbe bool,
	openFunc func(string, int) (*Stream, error),
	listenFunc func(string, int) (*PassiveStream, error)) {
	streamClassesMu.Lock()
	defer streamClassesMu.Unlock()
	streamClasses[name+":"] = &streamClass{
		name:       name,
		needsProbe: needsProbe,
		open:       openFunc,
		listen:     listenFunc,
	}
}

func findStreamClass(name string) *streamClass {
	streamClassesMu.RLock()
	defer streamClassesMu.RUnlock()
	for prefix, cls := range streamClasses {
		if strings.HasPrefix(name, prefix) {
			return cls
		}
	}
	return nil
}

// Open attempts to connect a stream to a remote peer.
// name is a connection name in the form "TYPE:ARGS".
func Open(name string) (*Stream, error) {
	return OpenWithDSCP(name, DefaultDSCP)
}

// OpenWithDSCP opens a stream with a specific DSCP value.
func OpenWithDSCP(name string, dscp int) (*Stream, error) {
	cls := findStreamClass(name)
	if cls == nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidName, name)
	}

	suffix := strings.SplitN(name, ":", 2)[1]
	return cls.open(suffix, dscp)
}

// OpenBlock blocks until a stream connection completes or fails.
func OpenBlock(name string) (*Stream, error) {
	return OpenBlockWithTimeout(name, -1)
}

// OpenBlockWithTimeout blocks until connection completes, fails, or times out.
func OpenBlockWithTimeout(name string, timeout time.Duration) (*Stream, error) {
	s, err := Open(name)
	if err != nil {
		return nil, err
	}

	var deadline time.Time
	if timeout >= 0 {
		deadline = time.Now().Add(timeout)
	}

	for {
		err := s.Connect()
		if err == nil {
			return s, nil
		}
		if !errors.Is(err, ErrWouldBlock) {
			s.Close()
			return nil, err
		}

		if !deadline.IsZero() && time.Now().After(deadline) {
			s.Close()
			return nil, context.DeadlineExceeded
		}

		s.Run()
		p := poller.New()
		s.RunWait(p)
		s.ConnectWait(p)
		if !deadline.IsZero() {
			p.TimerWaitUntil(deadline)
		}
		p.Block()
	}
}

// New creates a new Stream from an existing connection.
func New(conn net.Conn, name string) *Stream {
	ctx, cancel := context.WithCancel(context.Background())
	state := StateConnected
	if conn == nil {
		state = StateDisconnected
	}
	return &Stream{
		name:   name,
		conn:   conn,
		state:  state,
		ctx:    ctx,
		cancel: cancel,
	}
}

// openUnixStream opens a Unix domain socket stream.
func openUnixStream(path string, dscp int) (*Stream, error) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		// Check if it's a temporary error
		if socketutil.IsTemporaryError(err) {
			ctx, cancel := context.WithCancel(context.Background())
			return &Stream{
				name:   "unix:" + path,
				state:  StateConnecting,
				ctx:    ctx,
				cancel: cancel,
			}, nil
		}
		return nil, err
	}

	return New(conn, "unix:"+path), nil
}

// openTCPStream opens a TCP stream.
func openTCPStream(address string, dscp int) (*Stream, error) {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		if socketutil.IsTemporaryError(err) {
			ctx, cancel := context.WithCancel(context.Background())
			return &Stream{
				name:   "tcp:" + address,
				state:  StateConnecting,
				dscp:   dscp,
				ctx:    ctx,
				cancel: cancel,
			}, nil
		}
		return nil, err
	}

	if dscp != 0 {
		socketutil.SetDSCP(conn, dscp)
	}

	return New(conn, "tcp:"+address), nil
}

// openSSLStream opens an SSL/TLS stream.
func openSSLStream(address string, dscp int) (*Stream, error) {
	conn, err := tls.Dial("tcp", address, &tls.Config{
		InsecureSkipVerify: true, // TODO: proper certificate verification
	})
	if err != nil {
		return nil, err
	}

	if dscp != 0 {
		socketutil.SetDSCP(conn, dscp)
	}

	return New(conn, "ssl:"+address), nil
}

// Name returns the stream name.
func (s *Stream) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.name
}

// State returns the current connection state.
func (s *Stream) State() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// IsConnected returns true if the stream is connected.
func (s *Stream) IsConnected() bool {
	return s.State() == StateConnected
}

// Connect checks and completes a connection attempt.
func (s *Stream) Connect() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch s.state {
	case StateConnected:
		return nil
	case StateDisconnected:
		return s.err
	case StateConnecting:
		// Try to complete connection
		if s.conn != nil {
			s.state = StateConnected
			return nil
		}
		return ErrWouldBlock
	default:
		return errors.New("unknown state")
	}
}

// Close closes the stream.
func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cancel()
	s.state = StateDisconnected

	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

// Send sends data through the stream.
func (s *Stream) Send(data []byte) (int, error) {
	s.mu.RLock()
	if s.state != StateConnected {
		s.mu.RUnlock()
		return 0, ErrNotConnected
	}
	conn := s.conn
	s.mu.RUnlock()

	n, err := conn.Write(data)
	if err != nil {
		if socketutil.IsTemporaryError(err) {
			return n, ErrWouldBlock
		}
		s.setError(err)
		return n, err
	}
	return n, nil
}

// Recv receives data from the stream.
func (s *Stream) Recv(buf []byte) (int, error) {
	s.mu.RLock()
	if s.state != StateConnected {
		s.mu.RUnlock()
		return 0, ErrNotConnected
	}
	conn := s.conn
	s.mu.RUnlock()

	n, err := conn.Read(buf)
	if err != nil {
		if err == io.EOF {
			s.setError(err)
			return n, ErrConnectionClosed
		}
		if socketutil.IsTemporaryError(err) {
			return n, ErrWouldBlock
		}
		s.setError(err)
		return n, err
	}
	return n, nil
}

// RecvWithDeadline receives data with a deadline.
func (s *Stream) RecvWithDeadline(buf []byte, deadline time.Time) (int, error) {
	s.mu.RLock()
	if s.state != StateConnected {
		s.mu.RUnlock()
		return 0, ErrNotConnected
	}
	conn := s.conn
	s.mu.RUnlock()

	conn.SetReadDeadline(deadline)
	defer conn.SetReadDeadline(time.Time{})

	return s.Recv(buf)
}

// Run performs run-time operations (e.g., completing connections).
func (s *Stream) Run() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.state == StateConnecting && s.conn != nil {
		s.state = StateConnected
	}
}

// RunWait registers with a poller for run completion.
func (s *Stream) RunWait(p *poller.Poller) {
	// In Go, this is typically handled by the runtime
}

// ConnectWait registers with a poller for connection completion.
func (s *Stream) ConnectWait(p *poller.Poller) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.state == StateConnecting && s.conn != nil {
		p.WaitConn(s.conn, poller.POLLOUT)
	}
}

// RecvWait registers with a poller for data availability.
func (s *Stream) RecvWait(p *poller.Poller) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.state == StateConnected && s.conn != nil {
		p.WaitConn(s.conn, poller.POLLIN)
	}
}

// SendWait registers with a poller for send buffer availability.
func (s *Stream) SendWait(p *poller.Poller) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.state == StateConnected && s.conn != nil {
		p.WaitConn(s.conn, poller.POLLOUT)
	}
}

// Wait registers with a poller for the specified wait type.
func (s *Stream) Wait(p *poller.Poller, waitType WaitType) {
	switch waitType {
	case WaitConnect:
		s.ConnectWait(p)
	case WaitRecv:
		s.RecvWait(p)
	case WaitSend:
		s.SendWait(p)
	}
}

func (s *Stream) setError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
	s.state = StateDisconnected
}

// NeedsProbes returns true if the stream type needs periodic probes.
func NeedsProbes(name string) bool {
	cls := findStreamClass(name)
	if cls == nil {
		return false
	}
	return cls.needsProbe
}

// IsValidName returns true if the name is a valid stream name.
func IsValidName(name string) bool {
	return findStreamClass(name) != nil
}
