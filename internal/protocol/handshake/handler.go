// Package handshake implements the protocol's handshake state. The
// only meaningful packet is SetProtocol, which transitions the
// connection to either status (server-list ping) or login.
package handshake

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/handshake/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

const (
	nextStateStatus        = 1
	nextStateLogin         = 2
	nextStateTransferLogin = 3
)

// Register installs handshake handlers on the given server.
func Register(goblockServer *server.Server) {
	goblockServer.RegisterHandler(network.StateHandshake, (&serverbound.SetProtocol{}).PacketID(), handleSetProtocol)
}

func handleSetProtocol(connection *network.Connection, body []byte) error {
	var packet serverbound.SetProtocol
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("handshake: decode SetProtocol: %w", err)
	}
	switch packet.NextState {
	case nextStateStatus:
		connection.SetState(network.StateStatus)
	case nextStateLogin, nextStateTransferLogin:
		connection.SetState(network.StateLogin)
	default:
		return fmt.Errorf("handshake: invalid nextState %d", packet.NextState)
	}
	connection.Logger().Debug("handshake complete",
		"protocol", packet.ProtocolVersion,
		"host", packet.ServerHost,
		"port", packet.ServerPort,
		"next_state", connection.State(),
	)
	return nil
}
