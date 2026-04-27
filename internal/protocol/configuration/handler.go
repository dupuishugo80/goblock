// Package configuration implements the 1.20.5+ Configuration phase:
// brand exchange, feature flags advertisement, optional known-packs
// negotiation, registry + tag synchronisation, and the
// FinishConfiguration handshake that gates the transition to Play.
package configuration

import (
	"fmt"
	"sync"

	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration/clientbound"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
	"github.com/dupuishugo80/goblock/internal/server/registries"
)

const (
	knownPackNamespace = "minecraft"
	knownPackID        = "core"
	knownPackVersion   = "1.21"
	brandChannel       = "minecraft:brand"
)

// PostConfigure is invoked after the client has acknowledged
// FinishConfiguration and the connection has been transitioned to
// StatePlay. The play package wires its own entry sequence here.
type PostConfigure func(connection *network.Connection)

// Service drives the configuration handshake. It is registered once
// per Server and serves all incoming connections that reach the
// configuration state.
type Service struct {
	serverBrand   string
	postConfigure PostConfigure

	mu      sync.Mutex
	pending map[*network.Connection]*pendingConfig
}

type pendingConfig struct {
	knownPacksAcked bool
	finishSent      bool
}

// New constructs a Service. serverBrand is the string surfaced to F3
// debug overlays via the minecraft:brand plugin channel. postConfigure
// is invoked after FinishConfiguration ack — pass nil to leave the
// connection idle in the Play state (useful for tests).
func New(serverBrand string, postConfigure PostConfigure) *Service {
	return &Service{
		serverBrand:   serverBrand,
		postConfigure: postConfigure,
		pending:       map[*network.Connection]*pendingConfig{},
	}
}

// Register installs the configuration-state handlers on goblockServer.
func (service *Service) Register(goblockServer *server.Server) {
	goblockServer.RegisterHandler(network.StateConfiguration, 0x00, service.handleClientInformation)
	goblockServer.RegisterHandler(network.StateConfiguration, (&serverbound.CustomPayload{}).PacketID(), service.handleCustomPayload)
	goblockServer.RegisterHandler(network.StateConfiguration, (&serverbound.FinishConfiguration{}).PacketID(), service.handleFinishConfiguration)
	goblockServer.RegisterHandler(network.StateConfiguration, (&serverbound.SelectKnownPacks{}).PacketID(), service.handleSelectKnownPacks)
}

// Begin starts the configuration sequence on a connection that has
// just transitioned to StateConfiguration (i.e. from login's
// LoginAcknowledged handler). Non-blocking — all packets are queued
// to the connection's write channel.
func (service *Service) Begin(connection *network.Connection) {
	service.setPending(connection, &pendingConfig{})
	go service.watchForCleanup(connection)

	sendBrand(connection, service.serverBrand)

	featureFlags := clientbound.FeatureFlags{Features: []string{"minecraft:vanilla"}}
	sendPacket(connection, &featureFlags)

	knownPacks := clientbound.SelectKnownPacks{
		Packs: []clientbound.KnownPack{
			{Namespace: knownPackNamespace, ID: knownPackID, Version: knownPackVersion},
		},
	}
	sendPacket(connection, &knownPacks)
}

func (service *Service) handleClientInformation(connection *network.Connection, _ []byte) error {
	connection.Logger().Debug("configuration: client information received")
	return nil
}

func (service *Service) handleCustomPayload(connection *network.Connection, body []byte) error {
	var packet serverbound.CustomPayload
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("configuration: decode CustomPayload: %w", err)
	}
	if packet.Channel == brandChannel {
		clientBrand := string(packet.Data)
		connection.Logger().Debug("client brand", "brand", clientBrand)
	} else {
		connection.Logger().Debug("configuration: unknown plugin channel", "channel", packet.Channel)
	}
	return nil
}

func (service *Service) handleSelectKnownPacks(connection *network.Connection, body []byte) error {
	var packet serverbound.SelectKnownPacks
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("configuration: decode SelectKnownPacks: %w", err)
	}
	pending, ok := service.getPending(connection)
	if !ok {
		return fmt.Errorf("configuration: SelectKnownPacks ack without prior Begin")
	}
	if pending.knownPacksAcked {
		return fmt.Errorf("configuration: duplicate SelectKnownPacks ack")
	}
	pending.knownPacksAcked = true
	connection.Logger().Debug("configuration: known packs acked", "count", len(packet.Packs))

	if clientAckedCorePack(packet.Packs) {
		service.shipRegistryKeysOnly(connection)
	} else {
		service.shipRegistryDataWithNBT(connection)
	}

	emptyTags := clientbound.Tags{}
	sendPacket(connection, &emptyTags)

	finish := clientbound.FinishConfiguration{}
	sendPacket(connection, &finish)
	pending.finishSent = true
	return nil
}

func (service *Service) handleFinishConfiguration(connection *network.Connection, _ []byte) error {
	pending, ok := service.getPending(connection)
	if !ok {
		return fmt.Errorf("configuration: FinishConfiguration ack without prior Begin")
	}
	if !pending.finishSent {
		return fmt.Errorf("configuration: client acked FinishConfiguration before server sent it")
	}
	service.deletePending(connection)
	connection.SetState(network.StatePlay)
	connection.Logger().Info("configuration complete, entering play")

	if service.postConfigure != nil {
		service.postConfigure(connection)
	}
	return nil
}

func (service *Service) shipRegistryKeysOnly(connection *network.Connection) {
	for _, registry := range registries.BuildKeysOnly() {
		packet := registry
		sendPacket(connection, &packet)
	}
}

func (service *Service) shipRegistryDataWithNBT(connection *network.Connection) {
	for _, registry := range registries.BuildWithData() {
		packet := registry
		sendPacket(connection, &packet)
	}
}

func clientAckedCorePack(packs []serverbound.KnownPack) bool {
	for _, pack := range packs {
		if pack.Namespace == knownPackNamespace && pack.ID == knownPackID && pack.Version == knownPackVersion {
			return true
		}
	}
	return false
}

func (service *Service) setPending(connection *network.Connection, pending *pendingConfig) {
	service.mu.Lock()
	service.pending[connection] = pending
	service.mu.Unlock()
}

func (service *Service) getPending(connection *network.Connection) (*pendingConfig, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()
	pending, ok := service.pending[connection]
	return pending, ok
}

func (service *Service) deletePending(connection *network.Connection) {
	service.mu.Lock()
	delete(service.pending, connection)
	service.mu.Unlock()
}

// watchForCleanup blocks until the connection is closed and removes
// the pending entry. Bounded by the connection lifetime per CLAUDE.md
// goroutine rules.
func (service *Service) watchForCleanup(connection *network.Connection) {
	<-connection.Context().Done()
	service.deletePending(connection)
}

type packetEncoder interface {
	PacketID() int32
	Encode(*codec.Writer)
}

func sendPacket(connection *network.Connection, packet packetEncoder) {
	writer := codec.NewWriter()
	packet.Encode(writer)
	connection.SendPacket(packet.PacketID(), writer.Bytes())
}

func sendBrand(connection *network.Connection, brand string) {
	payloadWriter := codec.NewWriter()
	payloadWriter.String(brand)
	brandPacket := clientbound.CustomPayload{
		Channel: brandChannel,
		Data:    payloadWriter.Bytes(),
	}
	sendPacket(connection, &brandPacket)
}
