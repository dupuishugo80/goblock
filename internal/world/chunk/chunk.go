package chunk

import "github.com/dupuishugo80/goblock/internal/nbt"

const (
	SectionBlockCount    = 16 * 16 * 16
	SectionBiomeCount    = 4 * 4 * 4
	LightBytesPerSection = 2048

	OverworldMinY         = -64
	OverworldHeight       = 384
	OverworldSectionCount = OverworldHeight / 16
	OverworldMinSectionY  = OverworldMinY / 16
)

// Chunk holds a decoded chunk column ready for protocol encoding.
// Sections are indexed by ascending Y: index 0 = MinSectionY.
type Chunk struct {
	X, Z          int32
	Sections      []*Section
	Heightmaps    nbt.Tag
	BlockEntities []BlockEntity
}

type Section struct {
	Y           int8
	NonAirCount int16
	BlockStates PalettedContainer
	Biomes      PalettedContainer
	SkyLight    []byte
	BlockLight  []byte
}

// PalettedContainer stores block or biome data as a palette of global
// IDs plus a packed long array of palette indices. BitsPerEntry is the
// actual storage width from the Anvil file; protocol encoding may
// adjust it to meet the protocol's minimum.
type PalettedContainer struct {
	Palette      []int32
	BitsPerEntry uint8
	Data         []int64
}

type BlockEntity struct {
	XInChunk uint8
	ZInChunk uint8
	Y        int16
	TypeID   int32
	Data     nbt.Tag
}

const (
	HeightmapBitsPerEntry   = 9
	heightmapEntriesPerLong = 64 / HeightmapBitsPerEntry
)

// MotionBlockingHeight returns the highest motion-blocking Y at the
// given block-local coordinates (0–15) from the chunk's heightmaps.
// The returned value is an offset above OverworldMinY.
func (loadedChunk *Chunk) MotionBlockingHeight(localX, localZ int) int {
	compound, ok := loadedChunk.Heightmaps.(nbt.Compound)
	if !ok {
		return 0
	}
	motionTag, ok := compound["MOTION_BLOCKING"]
	if !ok {
		return 0
	}
	longArray, ok := motionTag.(nbt.LongArray)
	if !ok {
		return 0
	}

	columnIndex := localZ*16 + localX
	longIndex := columnIndex / heightmapEntriesPerLong
	bitOffset := (columnIndex % heightmapEntriesPerLong) * HeightmapBitsPerEntry

	if longIndex >= len(longArray) {
		return 0
	}

	mask := int64((1 << HeightmapBitsPerEntry) - 1)
	return int((longArray[longIndex] >> bitOffset) & mask)
}

// BitsFor returns the minimum bits per entry needed to index a palette
// of the given size. Returns 0 for single-value palettes.
func BitsFor(paletteSize int) uint8 {
	if paletteSize <= 1 {
		return 0
	}
	bits := uint8(1)
	for (1 << bits) < paletteSize {
		bits++
	}
	return bits
}

// BitsFromDataLength infers the actual bits per entry used in a packed
// long array by checking which bpe value produces the observed data
// length for the given number of entries (4096 for blocks, 64 for
// biomes). This is necessary because the Anvil format may use a
// higher bpe than ceil(log2(palette_size)) due to minimum thresholds.
func BitsFromDataLength(dataLength, totalEntries int) uint8 {
	if dataLength == 0 {
		return 0
	}
	for bpe := uint8(1); bpe <= 15; bpe++ {
		entriesPerLong := 64 / int(bpe)
		expectedLongs := (totalEntries + entriesPerLong - 1) / entriesPerLong
		if expectedLongs == dataLength {
			return bpe
		}
	}
	return 4
}
