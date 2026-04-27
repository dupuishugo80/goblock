package server

import (
	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
)

// Constants for the canonical 1.21 overworld dimension. The chunk
// data shape is driven by the dimension's height reported via the
// dimension_type registry.
const (
	overworldHeight         = 384
	overworldSections       = overworldHeight / 16
	overworldLightSections  = overworldSections + 2 // +1 boundary section above and below
	heightmapBitsPerEntry   = 9                     // ceil(log2(height + 1)) for 384
	heightmapEntriesPerLong = 64 / heightmapBitsPerEntry
	heightmapColumnCount    = 16 * 16
	skyLightBytesPerSection = 2048 // 4 bits per block × 4096 blocks / 2
	plainsBiomePaletteIndex = 0
	airBlockStatePaletteIdx = 0
)

// EmptyAirChunk builds a MapChunk packet for an entirely-air column at
// the given chunk-grid coordinates (cx, cz). Every section is shipped
// as a single-valued air-block container with plains biome; sky light
// is fully bright (0xF) for every section so the client renders the
// world overlay-free during the void-spawn debugging milestone.
func EmptyAirChunk(cx, cz int32) playclient.MapChunk {
	return playclient.MapChunk{
		X:                   cx,
		Z:                   cz,
		Heightmaps:          buildEmptyHeightmaps(),
		ChunkData:           buildEmptyChunkSections(),
		BlockEntities:       nil,
		SkyLightMask:        []int64{(1 << overworldLightSections) - 1},
		BlockLightMask:      nil,
		EmptySkyLightMask:   nil,
		EmptyBlockLightMask: []int64{(1 << overworldLightSections) - 1},
		SkyLight:            buildFullBrightSkyLight(),
		BlockLight:          nil,
	}
}

// buildEmptyHeightmaps returns the heightmap compound for an all-air
// column. Every column's "highest motion-blocking / world-surface
// block" is 0 (the offset above min_y). The packed long array is
// therefore all zeros.
func buildEmptyHeightmaps() nbt.Compound {
	longCount := (heightmapColumnCount + heightmapEntriesPerLong - 1) / heightmapEntriesPerLong
	zeros := make(nbt.LongArray, longCount)
	return nbt.Compound{
		"MOTION_BLOCKING": zeros,
		"WORLD_SURFACE":   zeros,
	}
}

// buildEmptyChunkSections concatenates the section payloads (block +
// biome paletted container) for every section of the dimension. Each
// section uses the single-valued palette form (bits_per_entry = 0 →
// the palette holds the only value and no long array follows).
func buildEmptyChunkSections() []byte {
	writer := codec.NewWriter()
	for range overworldSections {
		writer.Int16(0)                                      // non-air block count
		appendSinglePalette(writer, airBlockStatePaletteIdx) // block palette
		appendSinglePalette(writer, plainsBiomePaletteIndex) // biome palette
	}
	return writer.Bytes()
}

func appendSinglePalette(writer *codec.Writer, paletteValue int32) {
	writer.Uint8(0)             // bits per entry — 0 = single value
	writer.VarInt(paletteValue) // the single value
	writer.VarInt(0)            // data array length — empty
}

// buildFullBrightSkyLight returns one 2048-byte block of 0xFF per
// light section. Each byte packs two adjacent block sky-light values
// (4 bits each = 15 max), so 0xFF means "both halves are full
// bright".
func buildFullBrightSkyLight() [][]byte {
	out := make([][]byte, overworldLightSections)
	for index := range out {
		section := make([]byte, skyLightBytesPerSection)
		for byteIndex := range section {
			section[byteIndex] = 0xFF
		}
		out[index] = section
	}
	return out
}
