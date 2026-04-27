package main

import (
	"encoding/hex"
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
)

func main() {
	loginPacket := playclient.Login{
		EntityID:           1,
		IsHardcore:         false,
		WorldNames:         []string{"minecraft:overworld"},
		MaxPlayers:         100,
		ViewDistance:       8,
		SimulationDistance: 8,
		ReducedDebugInfo:   false,
		EnableRespawnScreen: true,
		DoLimitedCrafting:  false,
		Spawn: playclient.SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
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

	writer := codec.NewWriter()
	loginPacket.Encode(writer)
	body := writer.Bytes()
	fmt.Printf("Body length: %d bytes\n", len(body))
	fmt.Println(hex.Dump(body))

	var decoded playclient.Login
	if err := decoded.Decode(codec.NewReader(body)); err != nil {
		fmt.Printf("Decode error: %v\n", err)
	} else {
		fmt.Printf("Decoded OK: entity=%d dimension=%q gamemode=%d\n",
			decoded.EntityID, decoded.Spawn.DimensionName, decoded.Spawn.Gamemode)
	}

	frame := codec.NewWriter()
	frame.VarInt(loginPacket.PacketID())
	frame.AppendBytes(body)
	fmt.Printf("\nFull frame (%d bytes):\n", len(frame.Bytes()))
	fmt.Println(hex.Dump(frame.Bytes()))
}
