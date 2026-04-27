package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// Gamemode enumerates the four vanilla gamemodes. Matches the i8
// codes used on the wire (Mojang's mapper{0:survival, 1:creative,
// 2:adventure, 3:spectator}).
type Gamemode int8

const (
	GamemodeSurvival  Gamemode = 0
	GamemodeCreative  Gamemode = 1
	GamemodeAdventure Gamemode = 2
	GamemodeSpectator Gamemode = 3
)

// PreviousGamemodeNone is the sentinel previousGamemode value used when
// the player has no prior gamemode (first join). On the wire it is
// encoded as 0xFF.
const PreviousGamemodeNone uint8 = 0xFF

// DeathLocation is the optional last-death record carried inside
// SpawnInfo. A nil pointer at the SpawnInfo level encodes the
// "no record" wire form (option = false).
type DeathLocation struct {
	DimensionName string
	Location      codec.Position
}

// SpawnInfo bundles the per-spawn dimension parameters. It appears
// both in Login (initial spawn) and Respawn (subsequent dimension
// changes), shared so 1.20.5+ keeps a single canonical source.
type SpawnInfo struct {
	DimensionTypeID  int32
	DimensionName    string
	HashedSeed       int64
	Gamemode         Gamemode
	PreviousGamemode uint8
	IsDebug          bool
	IsFlat           bool
	LastDeath        *DeathLocation
	PortalCooldown   int32
}

// Login is the play-state entry packet sent by the server right after
// the configuration → play transition. It tells the client how to
// instantiate the world view (dimension type, view distance, gamemode
// …) and is the prerequisite to any subsequent chunk / position
// packets.
//
// Hand-written: codegen skips this packet because SpawnInfo is itself
// codegen-skipped (Mojang's gamemode field uses a mapper composite
// the codegen does not yet emit). TODO: replace by codegen output
// once mapper-typed fields and nested containers are supported.
type Login struct {
	EntityID            int32
	IsHardcore          bool
	WorldNames          []string
	MaxPlayers          int32
	ViewDistance        int32
	SimulationDistance  int32
	ReducedDebugInfo    bool
	EnableRespawnScreen bool
	DoLimitedCrafting   bool
	Spawn               SpawnInfo
	EnforcesSecureChat  bool
}

func (*Login) PacketID() int32 { return 0x2B }

func (packet *Login) Encode(writer *codec.Writer) {
	writer.Int32(packet.EntityID)
	writer.Bool(packet.IsHardcore)
	writer.VarInt(int32(len(packet.WorldNames)))
	for _, name := range packet.WorldNames {
		writer.String(name)
	}
	writer.VarInt(packet.MaxPlayers)
	writer.VarInt(packet.ViewDistance)
	writer.VarInt(packet.SimulationDistance)
	writer.Bool(packet.ReducedDebugInfo)
	writer.Bool(packet.EnableRespawnScreen)
	writer.Bool(packet.DoLimitedCrafting)
	encodeSpawnInfo(writer, packet.Spawn)
	writer.Bool(packet.EnforcesSecureChat)
}

func (packet *Login) Decode(reader *codec.Reader) error {
	var err error
	if packet.EntityID, err = reader.Int32(); err != nil {
		return err
	}
	if packet.IsHardcore, err = reader.Bool(); err != nil {
		return err
	}
	worldCount, err := reader.VarInt()
	if err != nil {
		return err
	}
	if worldCount < 0 {
		return fmt.Errorf("play Login: world count negative: %d", worldCount)
	}
	packet.WorldNames = make([]string, worldCount)
	for index := range packet.WorldNames {
		if packet.WorldNames[index], err = reader.String(32767); err != nil {
			return err
		}
	}
	if packet.MaxPlayers, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.ViewDistance, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.SimulationDistance, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.ReducedDebugInfo, err = reader.Bool(); err != nil {
		return err
	}
	if packet.EnableRespawnScreen, err = reader.Bool(); err != nil {
		return err
	}
	if packet.DoLimitedCrafting, err = reader.Bool(); err != nil {
		return err
	}
	if err := decodeSpawnInfo(reader, &packet.Spawn); err != nil {
		return err
	}
	if packet.EnforcesSecureChat, err = reader.Bool(); err != nil {
		return err
	}
	return nil
}

func encodeSpawnInfo(writer *codec.Writer, info SpawnInfo) {
	writer.VarInt(info.DimensionTypeID)
	writer.String(info.DimensionName)
	writer.Int64(info.HashedSeed)
	writer.Int8(int8(info.Gamemode))
	writer.Uint8(info.PreviousGamemode)
	writer.Bool(info.IsDebug)
	writer.Bool(info.IsFlat)
	if info.LastDeath == nil {
		writer.Bool(false)
	} else {
		writer.Bool(true)
		writer.String(info.LastDeath.DimensionName)
		writer.Position(info.LastDeath.Location)
	}
	writer.VarInt(info.PortalCooldown)
}

func decodeSpawnInfo(reader *codec.Reader, info *SpawnInfo) error {
	var err error
	if info.DimensionTypeID, err = reader.VarInt(); err != nil {
		return err
	}
	if info.DimensionName, err = reader.String(32767); err != nil {
		return err
	}
	if info.HashedSeed, err = reader.Int64(); err != nil {
		return err
	}
	gamemodeRaw, err := reader.Int8()
	if err != nil {
		return err
	}
	info.Gamemode = Gamemode(gamemodeRaw)
	if info.PreviousGamemode, err = reader.Uint8(); err != nil {
		return err
	}
	if info.IsDebug, err = reader.Bool(); err != nil {
		return err
	}
	if info.IsFlat, err = reader.Bool(); err != nil {
		return err
	}
	hasDeath, err := reader.Bool()
	if err != nil {
		return err
	}
	if hasDeath {
		var death DeathLocation
		if death.DimensionName, err = reader.String(32767); err != nil {
			return err
		}
		if death.Location, err = reader.Position(); err != nil {
			return err
		}
		info.LastDeath = &death
	}
	if info.PortalCooldown, err = reader.VarInt(); err != nil {
		return err
	}
	return nil
}
