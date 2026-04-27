// Package play implements the play-state entry sequence: Login,
// initial spawn position, the first chunk batch and the
// teleport-confirm handshake the client uses to leave its loading
// screen.
package play

import (
	"fmt"
	"sync"
	"time"

	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	playserver "github.com/dupuishugo80/goblock/internal/protocol/play/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

const (
	defaultEntityID            = int32(1)
	defaultMaxPlayers          = int32(100)
	defaultViewDistance        = int32(8)
	defaultSimulationDistance  = int32(8)
	overworldDimensionTypeID   = int32(0)
	overworldDimensionName     = "minecraft:overworld"
	initialTeleportID          = int32(1)
	startWaitingForChunksEvent = uint8(13)
	spawnAreaRadiusInChunks    = int32(1) // → 3×3 chunks loaded around 0,0
)

// ChunkProvider supplies the MapChunk packet for the given chunk grid
// coordinates. It is called once per chunk during the initial batch.
// Pass server.EmptyAirChunk for the void-spawn baseline.
type ChunkProvider func(chunkX, chunkZ int32) playclient.MapChunk

// KeepAliveDisabled is the sentinel passed to New as keepAliveInterval
// to skip the keep-alive ticker entirely. Useful for unit tests that
// don't want background traffic on the connection.
const KeepAliveDisabled = time.Duration(0)

// Service drives the play phase. State per logged-in player is kept
// in a map keyed by the connection pointer.
type Service struct {
	chunkProvider     ChunkProvider
	keepAliveInterval time.Duration
	keepAliveTimeout  time.Duration

	mu      sync.Mutex
	pending map[*network.Connection]*pendingPlay
}

type pendingPlay struct {
	teleportID    int32
	teleportAcked bool
	keepAlive     *server.KeepAliveTracker
}

// New builds a Service. chunkProvider yields the per-chunk MapChunk
// packet (use server.EmptyAirChunk for the bare void-spawn fixture).
// Pass KeepAliveDisabled as keepAliveInterval to skip the ticker.
func New(chunkProvider ChunkProvider, keepAliveInterval, keepAliveTimeout time.Duration) *Service {
	return &Service{
		chunkProvider:     chunkProvider,
		keepAliveInterval: keepAliveInterval,
		keepAliveTimeout:  keepAliveTimeout,
		pending:           map[*network.Connection]*pendingPlay{},
	}
}

// Register installs the play-state serverbound handlers on
// goblockServer. The clientbound entry sequence is triggered via
// Begin, called from configuration.PostConfigure.
func (service *Service) Register(goblockServer *server.Server) {
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.TeleportConfirm{}).PacketID(), service.handleTeleportConfirm)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.KeepAlive{}).PacketID(), service.handleKeepAlive)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.CustomPayload{}).PacketID(), service.handleCustomPayload)
	goblockServer.RegisterHandler(network.StatePlay, 0x0A, service.handleClientInformation)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.Position{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.PositionLook{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.Look{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.Flying{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.ChunkBatchReceived{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.ConfigurationAcknowledged{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.HeldItemSlot{}).PacketID(), service.handleNoOp)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.ClientCommand{}).PacketID(), service.handleNoOp)
}

// Begin starts the play sequence. Called from
// configuration.PostConfigure once the connection has transitioned to
// StatePlay. Non-blocking — every packet is queued to the connection
// write channel.
func (service *Service) Begin(connection *network.Connection) {
	pending := &pendingPlay{teleportID: initialTeleportID}
	service.setPending(connection, pending)
	go service.watchForCleanup(connection)

	loginPacket := playclient.Login{
		EntityID:            defaultEntityID,
		IsHardcore:          false,
		WorldNames:          []string{overworldDimensionName},
		MaxPlayers:          defaultMaxPlayers,
		ViewDistance:        defaultViewDistance,
		SimulationDistance:  defaultSimulationDistance,
		ReducedDebugInfo:    false,
		EnableRespawnScreen: true,
		DoLimitedCrafting:   false,
		Spawn: playclient.SpawnInfo{
			DimensionTypeID:  overworldDimensionTypeID,
			DimensionName:    overworldDimensionName,
			HashedSeed:       0,
			Gamemode:         playclient.GamemodeCreative,
			PreviousGamemode: playclient.PreviousGamemodeNone,
			IsDebug:          false,
			IsFlat:           true,
			LastDeath:        nil,
			PortalCooldown:   0,
		},
		EnforcesSecureChat: false,
	}
	sendPacket(connection, &loginPacket)

	spawn := playclient.SetDefaultSpawnPosition{
		Location: codec.Position{X: 0, Y: 64, Z: 0},
		Angle:    0,
	}
	sendPacket(connection, &spawn)

	viewPosition := playclient.UpdateViewPosition{ChunkX: 0, ChunkZ: 0}
	sendPacket(connection, &viewPosition)

	batchStart := playclient.ChunkBatchStart{}
	sendPacket(connection, &batchStart)

	chunkCount := int32(0)
	for cx := -spawnAreaRadiusInChunks; cx <= spawnAreaRadiusInChunks; cx++ {
		for cz := -spawnAreaRadiusInChunks; cz <= spawnAreaRadiusInChunks; cz++ {
			chunk := service.chunkProvider(cx, cz)
			sendPacket(connection, &chunk)
			chunkCount++
		}
	}

	batchFinished := playclient.ChunkBatchFinished{BatchSize: chunkCount}
	sendPacket(connection, &batchFinished)

	teleport := playclient.SyncPlayerPosition{
		X:          0.5,
		Y:          80.0,
		Z:          0.5,
		Yaw:        0,
		Pitch:      0,
		Flags:      0,
		TeleportID: initialTeleportID,
	}
	sendPacket(connection, &teleport)

	gameEvent := playclient.GameStateChange{Reason: startWaitingForChunksEvent, GameMode: 0}
	sendPacket(connection, &gameEvent)

	if service.keepAliveInterval > 0 {
		pending.keepAlive = service.startKeepAlive(connection)
	}
	connection.Logger().Info("play entry sequence queued", "chunks", chunkCount)
}

func (service *Service) startKeepAlive(connection *network.Connection) *server.KeepAliveTracker {
	tracker := server.NewKeepAliveTracker(
		service.keepAliveInterval,
		service.keepAliveTimeout,
		func(id int64) {
			packet := playclient.KeepAlive{KeepAliveId: id}
			sendPacket(connection, &packet)
		},
		connection.Close,
		connection.Logger(),
	)
	tracker.Start(connection.Context())
	return tracker
}

func (service *Service) handleTeleportConfirm(connection *network.Connection, body []byte) error {
	var packet playserver.TeleportConfirm
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode TeleportConfirm: %w", err)
	}
	pending, ok := service.getPending(connection)
	if !ok {
		return fmt.Errorf("play: TeleportConfirm without prior Begin")
	}
	if packet.TeleportId != pending.teleportID {
		return fmt.Errorf("play: TeleportConfirm id mismatch: got %d want %d", packet.TeleportId, pending.teleportID)
	}
	pending.teleportAcked = true
	connection.Logger().Debug("teleport confirmed", "id", packet.TeleportId)
	return nil
}

func (service *Service) handleKeepAlive(connection *network.Connection, body []byte) error {
	var packet playserver.KeepAlive
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode KeepAlive: %w", err)
	}
	pending, ok := service.getPending(connection)
	if !ok || pending.keepAlive == nil {
		connection.Logger().Debug("keep-alive ack ignored (no tracker)", "id", packet.KeepAliveId)
		return nil
	}
	if !pending.keepAlive.AckReceived(packet.KeepAliveId) {
		connection.Logger().Warn("stale keep-alive ack", "id", packet.KeepAliveId)
	}
	return nil
}

func (service *Service) handleCustomPayload(connection *network.Connection, body []byte) error {
	var packet playserver.CustomPayload
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode CustomPayload: %w", err)
	}
	connection.Logger().Debug("plugin message", "channel", packet.Channel, "size", len(packet.Data))
	return nil
}

func (service *Service) handleClientInformation(connection *network.Connection, _ []byte) error {
	connection.Logger().Debug("play: client information received")
	return nil
}

func (service *Service) handleNoOp(_ *network.Connection, _ []byte) error {
	return nil
}

func (service *Service) setPending(connection *network.Connection, pending *pendingPlay) {
	service.mu.Lock()
	service.pending[connection] = pending
	service.mu.Unlock()
}

func (service *Service) getPending(connection *network.Connection) (*pendingPlay, bool) {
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

// watchForCleanup blocks on the connection lifetime and removes the
// pending entry when the connection closes. Bounded by
// connection.Context() per CLAUDE.md goroutine rules.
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
