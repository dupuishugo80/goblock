// Package play implements the play-state entry sequence: Login,
// initial spawn position, the first chunk batch and the
// teleport-confirm handshake the client uses to leave its loading
// screen.
package play

import (
	"fmt"
	"math"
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
	hotbarSize = 9
	hotbarSlotOffset = int16(36) // player inventory slots 36–44 = hotbar
)

// SpawnConfig controls how the player enters the world.
type SpawnConfig struct {
	X, Y, Z            float64
	ChunkRadius        int32
	ViewDistance       int32
	SimulationDistance int32
	Gamemode           playclient.Gamemode
	IsFlat             bool
	IsHardcore         bool
}

// DefaultSpawnConfig matches the original void-spawn behaviour.
func DefaultSpawnConfig() SpawnConfig {
	return SpawnConfig{
		X: 0.5, Y: 80.0, Z: 0.5,
		ChunkRadius:        1,
		ViewDistance:       defaultViewDistance,
		SimulationDistance: defaultSimulationDistance,
		Gamemode:           playclient.GamemodeCreative,
		IsFlat:             true,
	}
}

// ChunkProvider supplies the MapChunk packet for the given chunk grid
// coordinates. It is called once per chunk during the initial batch.
// Pass server.EmptyAirChunk for the void-spawn baseline.
type ChunkProvider func(chunkX, chunkZ int32) playclient.MapChunk

// BlockAccess provides read/write access to world blocks. The isAir
// callback on SetBlock is used to maintain per-section non-air counts.
type BlockAccess interface {
	SetBlock(blockX, blockY, blockZ int, stateID int32, isAir func(int32) bool) error
	GetBlock(blockX, blockY, blockZ int) (int32, error)
}

// KeepAliveDisabled is the sentinel passed to New as keepAliveInterval
// to skip the keep-alive ticker entirely. Useful for unit tests that
// don't want background traffic on the connection.
const KeepAliveDisabled = time.Duration(0)

// Service drives the play phase. State per logged-in player is kept
// in a map keyed by the connection pointer.
type Service struct {
	chunkProvider     ChunkProvider
	blockAccess       BlockAccess
	spawnConfig       SpawnConfig
	keepAliveInterval time.Duration
	keepAliveTimeout  time.Duration

	mu      sync.Mutex
	players map[*network.Connection]*playerState
}

type playerState struct {
	teleportID    int32
	teleportAcked bool
	keepAlive     *server.KeepAliveTracker
	gamemode      playclient.Gamemode
	heldSlot      int16
	hotbar        [9]hotbarItem
	slotStateID   int32
}

type hotbarItem struct {
	itemID int32
	count  int32
	blockState int32
}

// New builds a Service. chunkProvider yields the per-chunk MapChunk
// packet (use server.EmptyAirChunk for the bare void-spawn fixture).
// blockAccess may be nil if no world is loaded (block interactions
// become no-ops). Pass KeepAliveDisabled as keepAliveInterval to skip
// the ticker.
func New(chunkProvider ChunkProvider, blockAccess BlockAccess, keepAliveInterval, keepAliveTimeout time.Duration) *Service {
	return &Service{
		chunkProvider:     chunkProvider,
		blockAccess:       blockAccess,
		spawnConfig:       DefaultSpawnConfig(),
		keepAliveInterval: keepAliveInterval,
		keepAliveTimeout:  keepAliveTimeout,
		players:           map[*network.Connection]*playerState{},
	}
}

// SetSpawnConfig overrides the default spawn parameters. Must be
// called before any connection enters play state.
func (service *Service) SetSpawnConfig(config SpawnConfig) {
	service.spawnConfig = config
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
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.PlayerAction{}).PacketID(), service.handlePlayerAction)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.UseItemOn{}).PacketID(), service.handleUseItemOn)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.HeldItemSlot{}).PacketID(), service.handleHeldItemSlot)
	goblockServer.RegisterHandler(network.StatePlay, (&playserver.ClientCommand{}).PacketID(), service.handleNoOp)
}

// Begin starts the play sequence. Called from
// configuration.PostConfigure once the connection has transitioned to
// StatePlay. Non-blocking — every packet is queued to the connection
// write channel.
func (service *Service) Begin(connection *network.Connection) {
	spawn := service.spawnConfig
	player := &playerState{
		teleportID: initialTeleportID,
		gamemode:   spawn.Gamemode,
	}
	service.setPlayer(connection, player)
	go service.watchForCleanup(connection)

	loginPacket := playclient.Login{
		EntityID:            defaultEntityID,
		IsHardcore:          spawn.IsHardcore,
		WorldNames:          []string{overworldDimensionName},
		MaxPlayers:          defaultMaxPlayers,
		ViewDistance:        spawn.ViewDistance,
		SimulationDistance:  spawn.SimulationDistance,
		ReducedDebugInfo:    false,
		EnableRespawnScreen: true,
		DoLimitedCrafting:   false,
		Spawn: playclient.SpawnInfo{
			DimensionTypeID:  overworldDimensionTypeID,
			DimensionName:    overworldDimensionName,
			HashedSeed:       0,
			Gamemode:         spawn.Gamemode,
			PreviousGamemode: playclient.PreviousGamemodeNone,
			IsDebug:          false,
			IsFlat:           spawn.IsFlat,
			LastDeath:        nil,
			PortalCooldown:   0,
		},
		EnforcesSecureChat: false,
	}
	sendPacket(connection, &loginPacket)

	spawnBlockX := int32(math.Floor(spawn.X))
	spawnBlockZ := int32(math.Floor(spawn.Z))
	spawnChunkX := spawnBlockX >> 4
	spawnChunkZ := spawnBlockZ >> 4

	spawnPos := playclient.SetDefaultSpawnPosition{
		Location: codec.Position{X: spawnBlockX, Y: int32(spawn.Y), Z: spawnBlockZ},
		Angle:    0,
	}
	sendPacket(connection, &spawnPos)

	viewPosition := playclient.UpdateViewPosition{ChunkX: spawnChunkX, ChunkZ: spawnChunkZ}
	sendPacket(connection, &viewPosition)

	batchStart := playclient.ChunkBatchStart{}
	sendPacket(connection, &batchStart)

	chunkCount := int32(0)
	for cx := spawnChunkX - spawn.ChunkRadius; cx <= spawnChunkX+spawn.ChunkRadius; cx++ {
		for cz := spawnChunkZ - spawn.ChunkRadius; cz <= spawnChunkZ+spawn.ChunkRadius; cz++ {
			mapChunk := service.chunkProvider(cx, cz)
			sendPacket(connection, &mapChunk)
			chunkCount++
		}
	}

	batchFinished := playclient.ChunkBatchFinished{BatchSize: chunkCount}
	sendPacket(connection, &batchFinished)

	teleport := playclient.SyncPlayerPosition{
		X:          spawn.X,
		Y:          spawn.Y,
		Z:          spawn.Z,
		Yaw:        0,
		Pitch:      0,
		Flags:      0,
		TeleportID: initialTeleportID,
	}
	sendPacket(connection, &teleport)

	gameEvent := playclient.GameStateChange{Reason: startWaitingForChunksEvent, GameMode: 0}
	sendPacket(connection, &gameEvent)

	if service.keepAliveInterval > 0 {
		player.keepAlive = service.startKeepAlive(connection)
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
	pending, ok := service.getPlayer(connection)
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
	pending, ok := service.getPlayer(connection)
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

func (service *Service) handleHeldItemSlot(connection *network.Connection, body []byte) error {
	var packet playserver.HeldItemSlot
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode HeldItemSlot: %w", err)
	}
	if packet.SlotId < 0 || packet.SlotId >= int16(hotbarSize) {
		return nil
	}
	player, ok := service.getPlayer(connection)
	if !ok {
		return nil
	}
	player.heldSlot = packet.SlotId
	return nil
}

func (service *Service) handleClientInformation(connection *network.Connection, _ []byte) error {
	connection.Logger().Debug("play: client information received")
	return nil
}

func (service *Service) handleNoOp(_ *network.Connection, _ []byte) error {
	return nil
}

func (service *Service) setPlayer(connection *network.Connection, player *playerState) {
	service.mu.Lock()
	service.players[connection] = player
	service.mu.Unlock()
}

func (service *Service) getPlayer(connection *network.Connection) (*playerState, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()
	player, ok := service.players[connection]
	return player, ok
}

func (service *Service) deletePlayer(connection *network.Connection) {
	service.mu.Lock()
	delete(service.players, connection)
	service.mu.Unlock()
}

func (service *Service) broadcastPacket(packet packetEncoder, exclude *network.Connection) {
	service.mu.Lock()
	defer service.mu.Unlock()
	for conn := range service.players {
		if conn != exclude {
			sendPacket(conn, packet)
		}
	}
}

// watchForCleanup blocks on the connection lifetime and removes the
// pending entry when the connection closes. Bounded by
// connection.Context() per CLAUDE.md goroutine rules.
func (service *Service) watchForCleanup(connection *network.Connection) {
	<-connection.Context().Done()
	service.deletePlayer(connection)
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
