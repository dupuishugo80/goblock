package server

import (
	"testing"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
)

func TestEmptyAirChunkRoundTrip(t *testing.T) {
	original := EmptyAirChunk(3, -2)

	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded playclient.MapChunk
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.X != original.X || decoded.Z != original.Z {
		t.Errorf("coords: got (%d,%d) want (%d,%d)", decoded.X, decoded.Z, original.X, original.Z)
	}
	if len(decoded.ChunkData) != len(original.ChunkData) {
		t.Errorf("chunk data length: got %d want %d", len(decoded.ChunkData), len(original.ChunkData))
	}
	if len(decoded.SkyLight) != overworldLightSections {
		t.Errorf("sky light sections: got %d want %d", len(decoded.SkyLight), overworldLightSections)
	}
	for index, section := range decoded.SkyLight {
		if len(section) != skyLightBytesPerSection {
			t.Fatalf("sky light[%d] size: got %d want %d", index, len(section), skyLightBytesPerSection)
		}
		for byteIndex, byteValue := range section {
			if byteValue != 0xFF {
				t.Fatalf("sky light[%d][%d]: got 0x%X want 0xFF", index, byteIndex, byteValue)
			}
		}
	}
}

func TestEmptyChunkSectionsLayout(t *testing.T) {
	sections := buildEmptyChunkSections()
	const bytesPerSection = 2 + 1 + 1 + 1 + 1 + 1 + 1 // i16 count + 3-byte block palette + 3-byte biome palette
	wantBytes := overworldSections * bytesPerSection
	if len(sections) != wantBytes {
		t.Errorf("chunk sections size: got %d want %d", len(sections), wantBytes)
	}
}

func TestEmptyHeightmapsHasRequiredKeys(t *testing.T) {
	heightmaps := buildEmptyHeightmaps()
	for _, key := range []string{"MOTION_BLOCKING", "WORLD_SURFACE"} {
		entry, ok := heightmaps[key]
		if !ok {
			t.Errorf("missing key %s", key)
			continue
		}
		longArray, ok := entry.(nbt.LongArray)
		if !ok {
			t.Errorf("%s: want LongArray, got %T", key, entry)
			continue
		}
		expected := (heightmapColumnCount + heightmapEntriesPerLong - 1) / heightmapEntriesPerLong
		if len(longArray) != expected {
			t.Errorf("%s long array length: got %d want %d", key, len(longArray), expected)
		}
	}
}

func TestSkyLightMaskCoversAllSections(t *testing.T) {
	chunk := EmptyAirChunk(0, 0)
	if len(chunk.SkyLightMask) != 1 {
		t.Fatalf("sky light mask longs: got %d want 1", len(chunk.SkyLightMask))
	}
	wantBits := int64((1 << overworldLightSections) - 1)
	if chunk.SkyLightMask[0] != wantBits {
		t.Errorf("sky light mask bits: got 0x%X want 0x%X", chunk.SkyLightMask[0], wantBits)
	}
}
