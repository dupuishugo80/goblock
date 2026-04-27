package server

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestKeepAliveTickerSendsAtInterval(t *testing.T) {
	parentCtx := t.Context()

	var sentCount atomic.Int32
	sentIDs := make(chan int64, 8)
	tracker := NewKeepAliveTracker(20*time.Millisecond, 5*time.Second,
		func(id int64) {
			sentCount.Add(1)
			sentIDs <- id
		},
		func() { t.Fatal("closer should not fire while ack is fresh") },
		discardLogger(),
	)
	tracker.Start(parentCtx)

	for index := range 3 {
		select {
		case id := <-sentIDs:
			if !tracker.AckReceived(id) {
				t.Fatalf("ack %d rejected on iteration %d", id, index)
			}
		case <-time.After(200 * time.Millisecond):
			t.Fatalf("timed out waiting for tick %d", index)
		}
	}

	if got := sentCount.Load(); got < 3 {
		t.Errorf("ticks sent: got %d want >=3", got)
	}
}

func TestKeepAliveClosesOnTimeout(t *testing.T) {
	parentCtx := t.Context()

	closed := make(chan struct{}, 1)
	tracker := NewKeepAliveTracker(20*time.Millisecond, 30*time.Millisecond,
		func(id int64) { _ = id }, // never ack — timeout will fire
		func() { closed <- struct{}{} },
		discardLogger(),
	)
	tracker.Start(parentCtx)

	select {
	case <-closed:
		// ok
	case <-time.After(500 * time.Millisecond):
		t.Fatal("closer was never invoked despite timeout")
	}
}

func TestKeepAliveAckRejectsStaleID(t *testing.T) {
	parentCtx := t.Context()

	sent := make(chan int64, 4)
	tracker := NewKeepAliveTracker(20*time.Millisecond, 5*time.Second,
		func(id int64) { sent <- id },
		func() { t.Fatal("closer should not fire") },
		discardLogger(),
	)
	tracker.Start(parentCtx)

	freshID := <-sent
	if !tracker.AckReceived(freshID) {
		t.Errorf("fresh ack rejected")
	}
	if tracker.AckReceived(freshID + 1) {
		t.Errorf("stale ack accepted")
	}
}

func TestKeepAliveStopsOnContextCancel(t *testing.T) {
	parentCtx, cancelCtx := context.WithCancel(t.Context())

	var sentCount atomic.Int32
	tracker := NewKeepAliveTracker(20*time.Millisecond, 5*time.Second,
		func(id int64) { sentCount.Add(1) },
		func() {},
		discardLogger(),
	)
	tracker.Start(parentCtx)
	time.Sleep(50 * time.Millisecond)
	cancelCtx()
	stoppedAt := sentCount.Load()
	time.Sleep(80 * time.Millisecond)
	if sentCount.Load() != stoppedAt {
		t.Errorf("ticker kept firing after ctx cancel: %d → %d", stoppedAt, sentCount.Load())
	}
}
