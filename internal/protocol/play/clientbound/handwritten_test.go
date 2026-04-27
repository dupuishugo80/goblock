package clientbound

import (
	"reflect"
	"testing"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

func TestPlayDisconnectRoundTrip(t *testing.T) {
	original := Disconnect{Reason: nbt.Compound{"text": nbt.String("Server stopped.")}}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded Disconnect
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original.Reason, decoded.Reason) {
		t.Errorf("round-trip differ: want %#v got %#v", original.Reason, decoded.Reason)
	}
}

func TestLoginRoundTripNoDeath(t *testing.T) {
	original := Login{
		EntityID:            1,
		IsHardcore:          false,
		WorldNames:          []string{"minecraft:overworld"},
		MaxPlayers:          100,
		ViewDistance:        10,
		SimulationDistance:  10,
		ReducedDebugInfo:    false,
		EnableRespawnScreen: true,
		DoLimitedCrafting:   false,
		Spawn: SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
			HashedSeed:       0xDEADBEEF,
			Gamemode:         GamemodeCreative,
			PreviousGamemode: PreviousGamemodeNone,
			IsDebug:          false,
			IsFlat:           true,
			LastDeath:        nil,
			PortalCooldown:   0,
		},
		EnforcesSecureChat: false,
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded Login
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Errorf("round-trip differ:\nwant %#v\ngot  %#v", original, decoded)
	}
}

func TestLoginRoundTripWithDeath(t *testing.T) {
	original := Login{
		EntityID:           42,
		WorldNames:         []string{"minecraft:overworld", "minecraft:the_end"},
		MaxPlayers:         50,
		ViewDistance:       8,
		SimulationDistance: 8,
		Spawn: SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
			Gamemode:         GamemodeSurvival,
			PreviousGamemode: PreviousGamemodeNone,
			LastDeath: &DeathLocation{
				DimensionName: "minecraft:the_end",
				Location:      codec.Position{X: 100, Y: 64, Z: -200},
			},
		},
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded Login
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Spawn.LastDeath == nil {
		t.Fatal("LastDeath should round-trip non-nil")
	}
	if !reflect.DeepEqual(*original.Spawn.LastDeath, *decoded.Spawn.LastDeath) {
		t.Errorf("LastDeath: want %+v got %+v", *original.Spawn.LastDeath, *decoded.Spawn.LastDeath)
	}
}

func TestSyncPlayerPositionRoundTrip(t *testing.T) {
	original := SyncPlayerPosition{
		X:          1.5,
		Y:          64.0,
		Z:          -2.5,
		Yaw:        90,
		Pitch:      0,
		Flags:      uint8(PositionRelativeYaw | PositionRelativePitch),
		TeleportID: 7,
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded SyncPlayerPosition
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Errorf("round-trip differ: want %+v got %+v", original, decoded)
	}
}

func TestSetDefaultSpawnPositionRoundTrip(t *testing.T) {
	original := SetDefaultSpawnPosition{
		Location: codec.Position{X: 0, Y: 64, Z: 0},
		Angle:    0,
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded SetDefaultSpawnPosition
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Errorf("round-trip differ: want %+v got %+v", original, decoded)
	}
}

func TestPlayPacketIDs(t *testing.T) {
	cases := []struct {
		name string
		want int32
		got  int32
	}{
		{"Disconnect", 0x1D, (&Disconnect{}).PacketID()},
		{"Login", 0x2B, (&Login{}).PacketID()},
		{"SyncPlayerPosition", 0x40, (&SyncPlayerPosition{}).PacketID()},
		{"SetDefaultSpawnPosition", 0x56, (&SetDefaultSpawnPosition{}).PacketID()},
	}
	for _, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf("%s: want 0x%02X got 0x%02X", testCase.name, testCase.want, testCase.got)
		}
	}
}
