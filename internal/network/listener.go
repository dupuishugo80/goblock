package network

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
)

// ListenerConfig configures a TCP listener.
type ListenerConfig struct {
	Address string // host:port (e.g. "0.0.0.0:25565")
}

// Listener owns the TCP accept loop. Each accepted connection runs
// independently and is bounded by the listener's lifecycle.
type Listener struct {
	config       ListenerConfig
	dispatcher   PacketDispatcher
	netListener  net.Listener
	serverCtx    context.Context
	cancelServer context.CancelFunc
	activeConns  sync.WaitGroup
	stopped      chan struct{}
}

// NewListener binds the configured address and prepares the
// accept loop. It does not start accepting until Serve is called.
func NewListener(parentCtx context.Context, config ListenerConfig, dispatcher PacketDispatcher) (*Listener, error) {
	if config.Address == "" {
		return nil, errors.New("network: ListenerConfig.Address is required")
	}
	if dispatcher == nil {
		return nil, errors.New("network: PacketDispatcher is required")
	}
	netListener, err := net.Listen("tcp", config.Address)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", config.Address, err)
	}
	serverCtx, cancelServer := context.WithCancel(parentCtx)
	return &Listener{
		config:       config,
		dispatcher:   dispatcher,
		netListener:  netListener,
		serverCtx:    serverCtx,
		cancelServer: cancelServer,
		stopped:      make(chan struct{}),
	}, nil
}

// LocalAddr returns the bound address (useful when port 0 was used).
func (l *Listener) LocalAddr() net.Addr { return l.netListener.Addr() }

// Serve runs the accept loop. It returns when Shutdown has been
// called or the parent context is cancelled.
func (l *Listener) Serve() error {
	defer close(l.stopped)
	slog.Info("network listener serving", "address", l.netListener.Addr().String())

	go func() {
		<-l.serverCtx.Done()
		_ = l.netListener.Close()
	}()

	for {
		netConn, err := l.netListener.Accept()
		if err != nil {
			if l.serverCtx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		conn := newConnection(l.serverCtx, netConn)
		l.activeConns.Add(1)
		go conn.run(l.dispatcher, &l.activeConns)
	}
}

// Shutdown signals the listener and all live connections to stop, then
// blocks until they have all finished or shutdownCtx expires.
func (l *Listener) Shutdown(shutdownCtx context.Context) error {
	l.cancelServer()
	<-l.stopped

	finished := make(chan struct{})
	go func() {
		l.activeConns.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-shutdownCtx.Done():
		return fmt.Errorf("network: shutdown timed out: %w", shutdownCtx.Err())
	}
}
