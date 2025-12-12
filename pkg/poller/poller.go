// Package poller provides event polling functionality for OVS operations.
package poller

import (
	"net"
	"sync"
	"time"

	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("poller")

// Event represents poll events.
type Event int

const (
	// POLLIN indicates data is available to read.
	POLLIN Event = 1 << iota
	// POLLOUT indicates writing is possible.
	POLLOUT
	// POLLERR indicates an error condition.
	POLLERR
	// POLLHUP indicates a hang up.
	POLLHUP
	// POLLNVAL indicates an invalid request.
	POLLNVAL
)

// String returns a string representation of the event.
func (e Event) String() string {
	var s string
	if e&POLLIN != 0 {
		s += "[POLLIN]"
	}
	if e&POLLOUT != 0 {
		s += "[POLLOUT]"
	}
	if e&POLLERR != 0 {
		s += "[POLLERR]"
	}
	if e&POLLHUP != 0 {
		s += "[POLLHUP]"
	}
	if e&POLLNVAL != 0 {
		s += "[POLLNVAL]"
	}
	return s
}

// FDWaiter is an interface for objects that can be waited on.
type FDWaiter interface {
	// Fd returns the file descriptor or connection to poll.
	Fd() interface{}
}

// pollEntry represents a single poll entry.
type pollEntry struct {
	fd     interface{}
	events Event
}

// Poller provides a high-level wrapper around polling system calls.
type Poller struct {
	mu       sync.Mutex
	entries  []pollEntry
	timeout  time.Duration
	wakeNow  bool
	wakeChan chan struct{}
}

// New creates a new Poller.
func New() *Poller {
	return &Poller{
		entries:  make([]pollEntry, 0),
		timeout:  -1, // infinite timeout
		wakeChan: make(chan struct{}, 1),
	}
}

// FDWait registers a file descriptor or connection to wait for the specified events.
func (p *Poller) FDWait(fd interface{}, events Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = append(p.entries, pollEntry{fd: fd, events: events})
}

// TimerWait causes the next Block() call to block for no more than the specified duration.
// If the duration is non-positive, the following Block() will not block at all.
func (p *Poller) TimerWait(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if d <= 0 {
		p.wakeNow = true
	} else if p.timeout < 0 || d < p.timeout {
		p.timeout = d
	}
}

// TimerWaitUntil causes the next Block() call to wake up at the specified time.
func (p *Poller) TimerWaitUntil(deadline time.Time) {
	d := time.Until(deadline)
	p.TimerWait(d)
}

// ImmediateWake causes the next Block() call to wake up immediately.
func (p *Poller) ImmediateWake() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wakeNow = true
}

// Block blocks until one or more registered events occur or the timeout expires.
func (p *Poller) Block() {
	p.mu.Lock()
	entries := p.entries
	timeout := p.timeout
	wakeNow := p.wakeNow
	p.mu.Unlock()

	if wakeNow || len(entries) == 0 {
		p.reset()
		return
	}

	// Create channels for each connection
	done := make(chan struct{})
	var wg sync.WaitGroup

	for _, entry := range entries {
		switch fd := entry.fd.(type) {
		case net.Conn:
			wg.Add(1)
			go func(conn net.Conn, events Event) {
				defer wg.Done()
				if events&POLLIN != 0 {
					// Set read deadline
					if timeout > 0 {
						conn.SetReadDeadline(time.Now().Add(timeout))
					}
					// Try to peek at data
					buf := make([]byte, 1)
					conn.SetReadDeadline(time.Now().Add(time.Millisecond))
					_, err := conn.Read(buf)
					if err == nil {
						select {
						case done <- struct{}{}:
						default:
						}
					}
				}
			}(fd, entry.events)
		case net.Listener:
			wg.Add(1)
			go func(l net.Listener, events Event) {
				defer wg.Done()
				if events&POLLIN != 0 {
					// For listeners, we check if accept would block
					select {
					case done <- struct{}{}:
					default:
					}
				}
			}(fd, entry.events)
		}
	}

	// Wait for timeout or event
	if timeout > 0 {
		select {
		case <-done:
			if log.DebugEnabled() {
				log.Debug("woke up on event")
			}
		case <-time.After(timeout):
			if log.DebugEnabled() {
				log.Debug("%v timeout", timeout)
			}
		}
	} else {
		select {
		case <-done:
			if log.DebugEnabled() {
				log.Debug("woke up on event")
			}
		}
	}

	p.reset()
}

func (p *Poller) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = p.entries[:0]
	p.timeout = -1
	p.wakeNow = false
}

// WaitConn waits for a connection to be ready for the specified events.
func (p *Poller) WaitConn(conn net.Conn, events Event) {
	p.FDWait(conn, events)
}

// WaitListener waits for a listener to be ready to accept connections.
func (p *Poller) WaitListener(l net.Listener, events Event) {
	p.FDWait(l, events)
}
