// Package server orchestrates the GoBlock runtime: configuration,
// listener lifecycle, packet dispatch and (in later phases) world
// state, regions and plugin loading.
package server

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/dupuishugo80/goblock/internal/network"
)

// Config drives a Server. All fields have sensible defaults; callers
// override only what they need.
type Config struct {
	Address          string
	DisplayName      string
	MinecraftVersion string
	ProtocolVersion  int
	MaxPlayers       int
	Brand            string
}

// DefaultConfig returns a config preset for vanilla 1.21 on the
// standard port.
func DefaultConfig() Config {
	return Config{
		Address:          "0.0.0.0:25565",
		DisplayName:      "A GoBlock server",
		MinecraftVersion: "1.21",
		ProtocolVersion:  767,
		MaxPlayers:       100,
		Brand:            "GoBlock",
	}
}

// PacketHandler processes a packet body for a connection in a known
// state. Returning an error closes the connection.
type PacketHandler func(connection *network.Connection, body []byte) error

// Server holds runtime state and routes packets to the registered
// handlers.
type Server struct {
	config       Config
	motd         *MOTD
	listener     *network.Listener
	serverCtx    context.Context
	cancelServer context.CancelFunc
	handlers     map[network.State]map[int32]PacketHandler
	handlersMu   sync.RWMutex
}

// New initialises a Server bound to the configured address.
func New(parentCtx context.Context, config Config) (*Server, error) {
	if config.Address == "" {
		return nil, errors.New("server: Config.Address is required")
	}
	serverCtx, cancelServer := context.WithCancel(parentCtx)
	out := &Server{
		config:       config,
		motd:         buildDefaultMOTD(config),
		serverCtx:    serverCtx,
		cancelServer: cancelServer,
		handlers:     map[network.State]map[int32]PacketHandler{},
	}
	listener, err := network.NewListener(serverCtx, network.ListenerConfig{
		Address: config.Address,
	}, out)
	if err != nil {
		cancelServer()
		return nil, err
	}
	out.listener = listener
	return out, nil
}

// MOTD returns the live MOTD payload (current player counts injected
// by callers as the runtime state grows).
func (s *Server) MOTD() *MOTD { return s.motd }

// Config returns the immutable server configuration.
func (s *Server) Config() Config { return s.config }

// LocalAddr returns the listener's bound address.
func (s *Server) LocalAddr() string { return s.listener.LocalAddr().String() }

// RegisterHandler installs a packet handler for a specific
// (state, packetID) tuple. Subsequent calls overwrite previous
// registrations.
func (s *Server) RegisterHandler(state network.State, packetID int32, handler PacketHandler) {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()
	stateHandlers, ok := s.handlers[state]
	if !ok {
		stateHandlers = map[int32]PacketHandler{}
		s.handlers[state] = stateHandlers
	}
	stateHandlers[packetID] = handler
}

// Dispatch implements network.PacketDispatcher.
func (s *Server) Dispatch(connection *network.Connection, packetID int32, body []byte) error {
	s.handlersMu.RLock()
	stateHandlers, ok := s.handlers[connection.State()]
	var handler PacketHandler
	if ok {
		handler = stateHandlers[packetID]
	}
	s.handlersMu.RUnlock()
	if handler == nil {
		connection.Logger().Warn("unhandled packet ignored", "state", connection.State(), "packet_id", fmt.Sprintf("0x%02X", packetID), "size", len(body))
		return nil
	}
	return handler(connection, body)
}

// Serve runs the accept loop until shutdown.
func (s *Server) Serve() error {
	return s.listener.Serve()
}

// Shutdown signals shutdown and waits up to shutdownCtx for live
// connections to drain.
func (s *Server) Shutdown(shutdownCtx context.Context) error {
	defer s.cancelServer()
	return s.listener.Shutdown(shutdownCtx)
}
