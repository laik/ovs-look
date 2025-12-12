// connection.go provides JSON-RPC connection management.
package jsonrpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/laik/ovs-look/pkg/poller"
	"github.com/laik/ovs-look/pkg/stream"
)

// Common errors.
var (
	ErrNotConnected  = errors.New("not connected")
	ErrWouldBlock    = errors.New("operation would block")
	ErrInvalidJSON   = errors.New("invalid JSON")
	ErrMessageTooBig = errors.New("message too big")
)

// DefaultMaxRecvSize is the default maximum message size.
const DefaultMaxRecvSize = 64 * 1024 * 1024 // 64 MB

// Connection represents a JSON-RPC connection.
type Connection struct {
	mu     sync.RWMutex
	name   string
	stream *stream.Stream
	status error

	input         bytes.Buffer
	output        bytes.Buffer
	receivedBytes int64
	maxRecvSize   int
}

// NewConnection creates a new JSON-RPC connection from a stream.
func NewConnection(s *stream.Stream) *Connection {
	return &Connection{
		name:        s.Name(),
		stream:      s,
		maxRecvSize: DefaultMaxRecvSize,
	}
}

// Open opens a JSON-RPC connection to the given target.
func Open(name string) (*Connection, error) {
	s, err := stream.Open(name)
	if err != nil {
		return nil, err
	}
	return NewConnection(s), nil
}

// OpenBlock opens a JSON-RPC connection and blocks until connected.
func OpenBlock(name string) (*Connection, error) {
	s, err := stream.OpenBlock(name)
	if err != nil {
		return nil, err
	}
	return NewConnection(s), nil
}

// Name returns the connection name.
func (c *Connection) Name() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.name
}

// Close closes the connection.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stream != nil {
		err := c.stream.Close()
		c.stream = nil
		return err
	}
	return nil
}

// GetStatus returns the connection status.
func (c *Connection) GetStatus() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// GetBacklog returns the number of bytes queued for sending.
func (c *Connection) GetBacklog() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.status != nil {
		return 0
	}
	return c.output.Len()
}

// GetReceivedBytes returns the number of bytes received.
func (c *Connection) GetReceivedBytes() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.receivedBytes
}

// Run performs any pending I/O operations.
func (c *Connection) Run() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.status != nil {
		return
	}

	// Send pending output
	for c.output.Len() > 0 {
		n, err := c.stream.Send(c.output.Bytes())
		if n > 0 {
			c.output.Next(n)
		}
		if err != nil {
			if errors.Is(err, stream.ErrWouldBlock) {
				break
			}
			log.Warn("%s: send error: %v", c.name, err)
			c.setError(err)
			return
		}
	}
}

// Wait registers with a poller for I/O readiness.
func (c *Connection) Wait(p *poller.Poller) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.status != nil {
		return
	}

	c.stream.RunWait(p)
	if c.output.Len() > 0 {
		c.stream.SendWait(p)
	}
}

// Send sends a JSON-RPC message.
func (c *Connection) Send(msg *Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.status != nil {
		return c.status
	}

	if log.DebugEnabled() {
		log.Debug("%s: send %s", c.name, msg)
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	wasEmpty := c.output.Len() == 0
	c.output.Write(data)

	if wasEmpty {
		c.mu.Unlock()
		c.Run()
		c.mu.Lock()
	}

	return c.status
}

// SendBlock sends a message and blocks until it's fully sent.
func (c *Connection) SendBlock(msg *Message) error {
	if err := c.Send(msg); err != nil {
		return err
	}

	for {
		c.Run()
		if c.GetBacklog() == 0 || c.GetStatus() != nil {
			return c.GetStatus()
		}

		p := poller.New()
		c.Wait(p)
		p.Block()
	}
}

// Recv receives a JSON-RPC message.
func (c *Connection) Recv() (*Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.status != nil {
		return nil, c.status
	}

	for {
		// Try to parse a complete message from the buffer
		if c.input.Len() > 0 {
			msg, consumed, err := c.tryParseMessage()
			if err != nil {
				c.setError(err)
				return nil, err
			}
			if msg != nil {
				// Remove consumed bytes from buffer
				data := c.input.Bytes()
				c.input.Reset()
				c.input.Write(data[consumed:])

				if log.DebugEnabled() {
					log.Debug("%s: recv %s", c.name, msg)
				}
				return msg, nil
			}
		}

		// Need more data
		buf := make([]byte, 4096)
		n, err := c.stream.Recv(buf)
		if err != nil {
			if errors.Is(err, stream.ErrWouldBlock) {
				return nil, ErrWouldBlock
			}
			if errors.Is(err, stream.ErrConnectionClosed) || errors.Is(err, io.EOF) {
				c.setError(io.EOF)
				return nil, io.EOF
			}
			log.Warn("%s: recv error: %v", c.name, err)
			c.setError(err)
			return nil, err
		}

		if n == 0 {
			c.setError(io.EOF)
			return nil, io.EOF
		}

		c.input.Write(buf[:n])
		c.receivedBytes += int64(n)

		if c.input.Len() > c.maxRecvSize {
			err := ErrMessageTooBig
			c.setError(err)
			return nil, err
		}
	}
}

// RecvBlock receives a message, blocking until one is available.
func (c *Connection) RecvBlock() (*Message, error) {
	for {
		msg, err := c.Recv()
		if err == nil {
			return msg, nil
		}
		if !errors.Is(err, ErrWouldBlock) {
			return nil, err
		}

		c.Run()

		p := poller.New()
		c.RecvWait(p)
		p.Block()
	}
}

// RecvWait registers with a poller for receive readiness.
func (c *Connection) RecvWait(p *poller.Poller) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.status != nil {
		p.ImmediateWake()
		return
	}

	c.stream.RecvWait(p)
}

// Transact sends a request and waits for the reply.
func (c *Connection) Transact(method string, params interface{}) (*Message, error) {
	msg, err := NewRequest(method, params)
	if err != nil {
		return nil, err
	}

	if err := c.Send(msg); err != nil {
		return nil, err
	}

	return c.RecvBlock()
}

// tryParseMessage attempts to parse a JSON message from the buffer.
func (c *Connection) tryParseMessage() (*Message, int, error) {
	data := c.input.Bytes()
	if len(data) == 0 {
		return nil, 0, nil
	}

	// Try to find a complete JSON object
	decoder := json.NewDecoder(bytes.NewReader(data))
	var msg Message
	err := decoder.Decode(&msg)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			// Need more data
			return nil, 0, nil
		}
		return nil, 0, err
	}

	// Calculate how many bytes were consumed
	consumed := int(decoder.InputOffset())
	return &msg, consumed, nil
}

func (c *Connection) setError(err error) {
	c.status = err
}

// Session represents a JSON-RPC session with request/response matching.
type Session struct {
	conn     *Connection
	pending  map[uint64]chan *Message
	mu       sync.Mutex
	closed   bool
	recvChan chan *Message
}

// NewSession creates a new session from a connection.
func NewSession(conn *Connection) *Session {
	s := &Session{
		conn:     conn,
		pending:  make(map[uint64]chan *Message),
		recvChan: make(chan *Message, 100),
	}
	go s.recvLoop()
	return s
}

// Close closes the session.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	for _, ch := range s.pending {
		close(ch)
	}
	s.pending = nil
	s.mu.Unlock()

	return s.conn.Close()
}

// Call sends a request and waits for the response.
func (s *Session) Call(method string, params interface{}) (*Message, error) {
	msg, err := NewRequest(method, params)
	if err != nil {
		return nil, err
	}

	replyChan := make(chan *Message, 1)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("session closed")
	}
	s.pending[*msg.ID] = replyChan
	s.mu.Unlock()

	if err := s.conn.SendBlock(msg); err != nil {
		s.mu.Lock()
		delete(s.pending, *msg.ID)
		s.mu.Unlock()
		return nil, err
	}

	reply, ok := <-replyChan
	if !ok {
		return nil, errors.New("session closed")
	}
	return reply, nil
}

// Notify sends a notification (no response expected).
func (s *Session) Notify(method string, params interface{}) error {
	msg, err := NewNotify(method, params)
	if err != nil {
		return err
	}
	return s.conn.SendBlock(msg)
}

// Receive receives a notification or request.
func (s *Session) Receive() (*Message, error) {
	msg, ok := <-s.recvChan
	if !ok {
		return nil, errors.New("session closed")
	}
	return msg, nil
}

func (s *Session) recvLoop() {
	defer close(s.recvChan)
	for {
		msg, err := s.conn.RecvBlock()
		if err != nil {
			s.mu.Lock()
			s.closed = true
			for _, ch := range s.pending {
				close(ch)
			}
			s.pending = nil
			s.mu.Unlock()
			return
		}

		if msg.Type == TypeReply || msg.Type == TypeError {
			if msg.ID != nil {
				s.mu.Lock()
				if ch, ok := s.pending[*msg.ID]; ok {
					ch <- msg
					delete(s.pending, *msg.ID)
				}
				s.mu.Unlock()
			}
		} else {
			// Request or notification
			select {
			case s.recvChan <- msg:
			default:
				log.Warn("dropping message, receive buffer full")
			}
		}
	}
}
