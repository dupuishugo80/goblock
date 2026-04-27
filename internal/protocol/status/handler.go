// Package status implements the server-list ping state: the client
// asks for the MOTD JSON and may follow up with a ping/pong roundtrip.
package status

import (
	"encoding/json"
	"fmt"

	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/status/clientbound"
	"github.com/dupuishugo80/goblock/internal/protocol/status/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

// Register installs status handlers on the given server.
func Register(goblockServer *server.Server) {
	goblockServer.RegisterHandler(network.StateStatus, statusRequestPacketID, makeRequestHandler(goblockServer))
	goblockServer.RegisterHandler(network.StateStatus, (&serverbound.Ping{}).PacketID(), handlePing)
}

// PrismarineJS exposes ping_start as the PingStart packet (no
// PacketID method since the dispatcher hex map only enumerates the
// packets that have a body). Its wire ID is 0x00.
const statusRequestPacketID = 0x00

func makeRequestHandler(goblockServer *server.Server) server.PacketHandler {
	return func(connection *network.Connection, _ []byte) error {
		rawJSON, err := json.Marshal(goblockServer.MOTD())
		if err != nil {
			return fmt.Errorf("status: marshal MOTD: %w", err)
		}
		response := clientbound.ServerInfo{Response: string(rawJSON)}
		writer := codec.NewWriter()
		response.Encode(writer)
		connection.SendPacket(response.PacketID(), writer.Bytes())
		return nil
	}
}

func handlePing(connection *network.Connection, body []byte) error {
	var packet serverbound.Ping
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("status: decode Ping: %w", err)
	}
	pong := clientbound.Ping{Time: packet.Time}
	writer := codec.NewWriter()
	pong.Encode(writer)
	connection.SendPacket(pong.PacketID(), writer.Bytes())
	return nil
}
