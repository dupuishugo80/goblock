package server

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// DefaultKeepAliveInterval is the recommended cadence between
// outgoing KeepAlive frames in the play state. Notchian client/server
// exchange one every 15 seconds.
const DefaultKeepAliveInterval = 15 * time.Second

// DefaultKeepAliveTimeout is the maximum gap between an outgoing
// KeepAlive and the corresponding ack before the server forcibly
// closes the connection. Notchian uses 30 seconds.
const DefaultKeepAliveTimeout = 30 * time.Second

// KeepAliveTracker drives one connection's keep-alive cycle: it
// periodically asks its sender to ship a fresh KeepAlive, expects an
// ack within timeout, and triggers closer if the deadline elapses
// without a matching response. One tracker per connection.
type KeepAliveTracker struct {
	interval time.Duration
	timeout  time.Duration
	sender   func(id int64)
	closer   func()
	logger   *slog.Logger

	mu        sync.Mutex
	lastID    int64
	lastAcked time.Time
}

// NewKeepAliveTracker builds a tracker. sender ships a KeepAlive
// frame carrying the supplied id; closer is invoked when the
// configured timeout elapses without a matching ack. logger may be
// nil, in which case a default discard-style sink is used.
func NewKeepAliveTracker(interval, timeout time.Duration, sender func(id int64), closer func(), logger *slog.Logger) *KeepAliveTracker {
	if logger == nil {
		logger = slog.Default()
	}
	return &KeepAliveTracker{
		interval: interval,
		timeout:  timeout,
		sender:   sender,
		closer:   closer,
		logger:   logger,
	}
}

// Start launches the tracker's goroutine bound to parentCtx.Done().
// The first KeepAlive is emitted after one interval, not immediately,
// so the client has time to settle into the play state.
func (tracker *KeepAliveTracker) Start(parentCtx context.Context) {
	tracker.mu.Lock()
	tracker.lastAcked = time.Now()
	tracker.mu.Unlock()
	go tracker.loop(parentCtx)
}

// AckReceived records that an ack carrying id was just observed. The
// returned bool is true when id matches the last outgoing keepalive
// (i.e. the ack is fresh, not a stale leftover from a prior cycle).
func (tracker *KeepAliveTracker) AckReceived(id int64) bool {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if id != tracker.lastID {
		return false
	}
	tracker.lastAcked = time.Now()
	return true
}

func (tracker *KeepAliveTracker) loop(parentCtx context.Context) {
	ticker := time.NewTicker(tracker.interval)
	defer ticker.Stop()
	for {
		select {
		case <-parentCtx.Done():
			return
		case tickAt := <-ticker.C:
			if tracker.expired(tickAt) {
				tracker.logger.Warn("keep-alive timeout, closing connection",
					"timeout", tracker.timeout)
				tracker.closer()
				return
			}
			tracker.send(tickAt)
		}
	}
}

func (tracker *KeepAliveTracker) expired(now time.Time) bool {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	return now.Sub(tracker.lastAcked) > tracker.timeout
}

func (tracker *KeepAliveTracker) send(now time.Time) {
	id := now.UnixNano()
	tracker.mu.Lock()
	tracker.lastID = id
	tracker.mu.Unlock()
	tracker.sender(id)
}
