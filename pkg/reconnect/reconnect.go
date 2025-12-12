// Package reconnect provides a finite-state machine for managing connection reconnection.
package reconnect

import (
	"sync"
	"time"

	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("reconnect")

// Action represents the action to take after running the FSM.
type Action string

const (
	// ActionNone indicates no action is needed.
	ActionNone Action = ""
	// ActionConnect indicates the client should attempt to connect.
	ActionConnect Action = "connect"
	// ActionDisconnect indicates the client should disconnect.
	ActionDisconnect Action = "disconnect"
	// ActionProbe indicates the client should send a probe.
	ActionProbe Action = "probe"
)

// State represents the FSM state.
type State interface {
	Name() string
	IsConnected() bool
	Deadline(r *Reconnect, now int64) *int64
	Run(r *Reconnect, now int64) Action
}

// Void state - FSM is disabled.
type stateVoid struct{}

func (s stateVoid) Name() string                          { return "VOID" }
func (s stateVoid) IsConnected() bool                     { return false }
func (s stateVoid) Deadline(_ *Reconnect, _ int64) *int64 { return nil }
func (s stateVoid) Run(_ *Reconnect, _ int64) Action      { return ActionNone }

// Listening state - waiting for a connection.
type stateListening struct{}

func (s stateListening) Name() string                          { return "LISTENING" }
func (s stateListening) IsConnected() bool                     { return false }
func (s stateListening) Deadline(_ *Reconnect, _ int64) *int64 { return nil }
func (s stateListening) Run(_ *Reconnect, _ int64) Action      { return ActionNone }

// Backoff state - waiting before reconnecting.
type stateBackoff struct{}

func (s stateBackoff) Name() string      { return "BACKOFF" }
func (s stateBackoff) IsConnected() bool { return false }
func (s stateBackoff) Deadline(r *Reconnect, now int64) *int64 {
	deadline := r.stateEntered + r.backoff
	return &deadline
}
func (s stateBackoff) Run(_ *Reconnect, _ int64) Action { return ActionConnect }

// ConnectInProgress state - connection is being established.
type stateConnecting struct{}

func (s stateConnecting) Name() string      { return "CONNECTING" }
func (s stateConnecting) IsConnected() bool { return false }
func (s stateConnecting) Deadline(r *Reconnect, now int64) *int64 {
	deadline := r.stateEntered + max(1000, r.backoff)
	return &deadline
}
func (s stateConnecting) Run(_ *Reconnect, _ int64) Action { return ActionDisconnect }

// Active state - connection is active.
type stateActive struct{}

func (s stateActive) Name() string      { return "ACTIVE" }
func (s stateActive) IsConnected() bool { return true }
func (s stateActive) Deadline(r *Reconnect, now int64) *int64 {
	if r.probeInterval > 0 {
		base := max(r.lastActivity, r.stateEntered)
		deadline := base + r.probeInterval
		return &deadline
	}
	return nil
}
func (s stateActive) Run(r *Reconnect, now int64) Action {
	log.Debug("%s: idle %d ms, sending inactivity probe",
		r.name, now-max(r.lastActivity, r.stateEntered))
	r.transition(now, StateIdle)
	return ActionProbe
}

// Idle state - waiting for activity after probe.
type stateIdle struct{}

func (s stateIdle) Name() string      { return "IDLE" }
func (s stateIdle) IsConnected() bool { return true }
func (s stateIdle) Deadline(r *Reconnect, now int64) *int64 {
	if r.probeInterval > 0 {
		deadline := r.stateEntered + r.probeInterval
		return &deadline
	}
	return nil
}
func (s stateIdle) Run(r *Reconnect, now int64) Action {
	log.Error("%s: no response to inactivity probe after %.3g seconds, disconnecting",
		r.name, float64(now-r.stateEntered)/1000.0)
	return ActionDisconnect
}

// Reconnecting state - preparing to reconnect.
type stateReconnect struct{}

func (s stateReconnect) Name() string      { return "RECONNECT" }
func (s stateReconnect) IsConnected() bool { return false }
func (s stateReconnect) Deadline(r *Reconnect, now int64) *int64 {
	deadline := r.stateEntered
	return &deadline
}
func (s stateReconnect) Run(_ *Reconnect, _ int64) Action { return ActionDisconnect }

// State instances.
var (
	StateVoid       State = stateVoid{}
	StateListening  State = stateListening{}
	StateBackoff    State = stateBackoff{}
	StateConnecting State = stateConnecting{}
	StateActive     State = stateActive{}
	StateIdle       State = stateIdle{}
	StateReconnect  State = stateReconnect{}
)

// Reconnect manages connection reconnection with exponential backoff.
type Reconnect struct {
	mu sync.RWMutex

	name          string
	minBackoff    int64 // milliseconds
	maxBackoff    int64 // milliseconds
	probeInterval int64 // milliseconds
	passive       bool
	quiet         bool

	state            State
	stateEntered     int64
	backoff          int64
	lastActivity     int64
	lastConnected    int64
	lastDisconnected int64
	maxTries         *int
	backoffFreeTries int

	creationTime           int64
	nAttemptedConnections  int
	nSuccessfulConnections int
	totalConnectedDuration int64
	seqno                  uint64
}

// New creates a new Reconnect FSM.
func New(now int64) *Reconnect {
	return &Reconnect{
		name:          "void",
		minBackoff:    1000,
		maxBackoff:    8000,
		probeInterval: 5000,
		state:         StateVoid,
		stateEntered:  now,
		lastActivity:  now,
		creationTime:  now,
	}
}

// SetName sets the FSM name (used in log messages).
func (r *Reconnect) SetName(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" {
		r.name = "void"
	} else {
		r.name = name
	}
}

// GetName returns the FSM name.
func (r *Reconnect) GetName() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.name
}

// SetQuiet sets quiet mode (log at debug level instead of info).
func (r *Reconnect) SetQuiet(quiet bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quiet = quiet
}

// SetBackoff configures the backoff parameters.
func (r *Reconnect) SetBackoff(minBackoff, maxBackoff int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.minBackoff = max(minBackoff, 1000)
	if maxBackoff > 0 {
		r.maxBackoff = max(maxBackoff, 1000)
	} else {
		r.maxBackoff = 8000
	}
	if r.minBackoff > r.maxBackoff {
		r.maxBackoff = r.minBackoff
	}
	if r.state == StateBackoff && r.backoff > r.maxBackoff {
		r.backoff = r.maxBackoff
	}
}

// SetProbeInterval sets the probe interval in milliseconds.
func (r *Reconnect) SetProbeInterval(interval int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if interval > 0 && interval < 1000 {
		interval = 1000
	}
	r.probeInterval = interval
}

// GetProbeInterval returns the probe interval.
func (r *Reconnect) GetProbeInterval() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.probeInterval
}

// SetMaxTries sets the maximum number of connection attempts.
func (r *Reconnect) SetMaxTries(maxTries *int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.maxTries = maxTries
}

// SetBackoffFreeTries sets the number of connection attempts without backoff.
func (r *Reconnect) SetBackoffFreeTries(tries int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.backoffFreeTries = tries
}

// SetPassive sets passive mode.
func (r *Reconnect) SetPassive(passive bool, now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.passive = passive
	if passive {
		r.transition(now, StateListening)
	}
}

// IsPassive returns true if in passive mode.
func (r *Reconnect) IsPassive() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.passive
}

// Enable enables the FSM to start connecting.
func (r *Reconnect) Enable(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state == StateVoid {
		if r.passive {
			r.transition(now, StateListening)
		} else {
			r.transition(now, StateBackoff)
			r.backoff = 0
		}
	}
}

// Disable disables the FSM.
func (r *Reconnect) Disable(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state != StateVoid {
		r.transition(now, StateVoid)
	}
}

// ForceReconnect forces a reconnection.
func (r *Reconnect) ForceReconnect(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state.IsConnected() {
		r.transition(now, StateReconnect)
	}
}

// Connecting notifies the FSM that a connection attempt is in progress.
func (r *Reconnect) Connecting(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state == StateBackoff {
		r.transition(now, StateConnecting)
	}
}

// Connected notifies the FSM that a connection has been established.
func (r *Reconnect) Connected(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.state.IsConnected() {
		r.transition(now, StateActive)
		r.lastConnected = now
		r.nSuccessfulConnections++
		r.backoff = 0
		r.seqno++
	}
}

// ListenError notifies the FSM of a listen error.
func (r *Reconnect) ListenError(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state == StateListening {
		r.transition(now, StateBackoff)
	}
}

// ConnectFailed notifies the FSM that a connection attempt failed.
func (r *Reconnect) ConnectFailed(now int64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.state.IsConnected() {
		r.nAttemptedConnections++
		r.updateBackoff(now)
		r.transition(now, StateBackoff)
	}
}

// Disconnected notifies the FSM that the connection was lost.
func (r *Reconnect) Disconnected(now int64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state != StateBackoff && r.state != StateVoid {
		if r.state.IsConnected() {
			r.totalConnectedDuration += now - r.lastConnected
			r.lastDisconnected = now
		}

		if r.maxTries != nil {
			*r.maxTries--
			if *r.maxTries <= 0 {
				r.transition(now, StateVoid)
				return
			}
		}

		r.updateBackoff(now)
		if r.passive {
			r.transition(now, StateListening)
		} else {
			r.transition(now, StateBackoff)
		}
	}
}

// Activity notifies the FSM of connection activity.
func (r *Reconnect) Activity(now int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state.IsConnected() {
		r.lastActivity = now
		if r.state == StateIdle {
			r.transition(now, StateActive)
		}
	}
}

// Run runs the FSM and returns the action to take.
func (r *Reconnect) Run(now int64) Action {
	r.mu.Lock()
	defer r.mu.Unlock()

	deadline := r.state.Deadline(r, now)
	if deadline == nil || now < *deadline {
		return ActionNone
	}

	return r.state.Run(r, now)
}

// Wait returns the timeout until the next action is needed.
func (r *Reconnect) Wait(now int64) *time.Duration {
	r.mu.RLock()
	defer r.mu.RUnlock()

	deadline := r.state.Deadline(r, now)
	if deadline == nil {
		return nil
	}

	timeout := *deadline - now
	if timeout < 0 {
		timeout = 0
	}
	d := time.Duration(timeout) * time.Millisecond
	return &d
}

// IsConnected returns true if the FSM is in a connected state.
func (r *Reconnect) IsConnected() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state.IsConnected()
}

// GetState returns the current state name.
func (r *Reconnect) GetState() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state.Name()
}

// GetSeqno returns the connection sequence number.
func (r *Reconnect) GetSeqno() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.seqno
}

// GetStats returns connection statistics.
func (r *Reconnect) GetStats() (attempted, successful int, totalDuration int64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.nAttemptedConnections, r.nSuccessfulConnections, r.totalConnectedDuration
}

func (r *Reconnect) transition(now int64, newState State) {
	if r.state != newState {
		oldState := r.state
		r.state = newState
		r.stateEntered = now

		if !r.quiet {
			log.Info("%s: %s -> %s", r.name, oldState.Name(), newState.Name())
		} else {
			log.Debug("%s: %s -> %s", r.name, oldState.Name(), newState.Name())
		}
	}
}

func (r *Reconnect) updateBackoff(now int64) {
	if r.nAttemptedConnections <= r.backoffFreeTries {
		r.backoff = 0
	} else if r.backoff < r.minBackoff {
		r.backoff = r.minBackoff
	} else {
		r.backoff = min(r.backoff*2, r.maxBackoff)
	}
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
