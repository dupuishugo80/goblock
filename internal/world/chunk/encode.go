package chunk

import (
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

const (
	blockMinBitsIndirect   = 4
	blockMaxBitsIndirect   = 8
	blockBitsDirect        = 15
	biomeMinBitsIndirect   = 1
	biomeMaxBitsIndirect   = 3
	biomeBitsDirect        = 6
	overworldLightSections = OverworldSectionCount + 2
)

// EncodeChunkData serialises all sections into the ChunkData byte
// slice expected by the MapChunk packet. Sections are written in
// ascending Y order (min_y → max_y).
func EncodeChunkData(sections []*Section) []byte {
	writer := codec.NewWriterSize(16 * 1024)
	for _, section := range sections {
		writer.Int16(section.NonAirCount)
		encodePalettedContainer(writer, section.BlockStates, blockMinBitsIndirect, blockMaxBitsIndirect, blockBitsDirect)
		encodePalettedContainer(writer, section.Biomes, biomeMinBitsIndirect, biomeMaxBitsIndirect, biomeBitsDirect)
	}
	return writer.Bytes()
}

// BuildLightMasks builds the sky/block light mask arrays and the
// corresponding light data arrays for the MapChunk packet. The light
// sections span from min_section_y-1 to max_section_y+1 (26 for
// overworld).
func BuildLightMasks(sections []*Section) ([]int64, []int64, []int64, []int64, [][]byte, [][]byte) {
	var skyBits, blockBits, emptySkyBits, emptyBlockBits int64
	var skyLight, blockLight [][]byte

	for sectionIndex := range overworldLightSections {
		dataIndex := sectionIndex - 1

		hasSkyData := dataIndex >= 0 && dataIndex < len(sections) && len(sections[dataIndex].SkyLight) == LightBytesPerSection
		hasBlockData := dataIndex >= 0 && dataIndex < len(sections) && len(sections[dataIndex].BlockLight) == LightBytesPerSection

		if hasSkyData {
			skyBits |= 1 << sectionIndex
			skyLight = append(skyLight, sections[dataIndex].SkyLight)
		} else {
			emptySkyBits |= 1 << sectionIndex
		}

		if hasBlockData {
			blockBits |= 1 << sectionIndex
			blockLight = append(blockLight, sections[dataIndex].BlockLight)
		} else {
			emptyBlockBits |= 1 << sectionIndex
		}
	}

	var skyMask, blockMask, emptySkyMask, emptyBlockMask []int64
	if skyBits != 0 {
		skyMask = []int64{skyBits}
	}
	if blockBits != 0 {
		blockMask = []int64{blockBits}
	}
	if emptySkyBits != 0 {
		emptySkyMask = []int64{emptySkyBits}
	}
	if emptyBlockBits != 0 {
		emptyBlockMask = []int64{emptyBlockBits}
	}
	return skyMask, blockMask, emptySkyMask, emptyBlockMask, skyLight, blockLight
}

func encodePalettedContainer(writer *codec.Writer, container PalettedContainer, minIndirect, maxIndirect, directBits uint8) {
	rawBits := container.BitsPerEntry
	protocolBits := protocolBitsPerEntry(rawBits, minIndirect, maxIndirect, directBits)

	writer.Uint8(protocolBits)

	switch {
	case protocolBits == 0:
		value := int32(0)
		if len(container.Palette) > 0 {
			value = container.Palette[0]
		}
		writer.VarInt(value)
		writer.VarInt(0)

	case protocolBits <= maxIndirect:
		writer.VarInt(int32(len(container.Palette)))
		for _, entry := range container.Palette {
			writer.VarInt(entry)
		}
		if rawBits == protocolBits {
			writer.VarInt(int32(len(container.Data)))
			for _, packed := range container.Data {
				writer.Int64(packed)
			}
		} else {
			writeRepackedData(writer, container, protocolBits)
		}

	default:
		writeDirectData(writer, container, directBits)
	}
}

func protocolBitsPerEntry(rawBits, minIndirect, maxIndirect, directBits uint8) uint8 {
	if rawBits == 0 {
		return 0
	}
	if rawBits < minIndirect {
		return minIndirect
	}
	if rawBits <= maxIndirect {
		return rawBits
	}
	return directBits
}

func writeRepackedData(writer *codec.Writer, container PalettedContainer, targetBits uint8) {
	entryCount := SectionBlockCount
	if targetBits <= biomeMaxBitsIndirect {
		entryCount = SectionBiomeCount
	}

	entriesPerLong := 64 / int(targetBits)
	longCount := (entryCount + entriesPerLong - 1) / entriesPerLong
	writer.VarInt(int32(longCount))

	sourceBits := container.BitsPerEntry
	sourceEntriesPerLong := 64 / int(sourceBits)
	sourceMask := int64((1 << sourceBits) - 1)

	var currentLong int64
	bitPosition := 0
	written := 0

	for entryIndex := range entryCount {
		sourceLongIndex := entryIndex / sourceEntriesPerLong
		sourceBitOffset := (entryIndex % sourceEntriesPerLong) * int(sourceBits)

		paletteIndex := int64(0)
		if sourceLongIndex < len(container.Data) {
			paletteIndex = (container.Data[sourceLongIndex] >> sourceBitOffset) & sourceMask
		}

		currentLong |= paletteIndex << bitPosition
		bitPosition += int(targetBits)

		if bitPosition+int(targetBits) > 64 || entryIndex == entryCount-1 {
			writer.Int64(currentLong)
			written++
			currentLong = 0
			bitPosition = 0
		}
	}

	for written < longCount {
		writer.Int64(0)
		written++
	}
}

func writeDirectData(writer *codec.Writer, container PalettedContainer, directBits uint8) {
	entryCount := SectionBlockCount
	if directBits == biomeBitsDirect {
		entryCount = SectionBiomeCount
	}

	entriesPerLong := 64 / int(directBits)
	longCount := (entryCount + entriesPerLong - 1) / entriesPerLong
	writer.VarInt(int32(longCount))

	sourceBits := container.BitsPerEntry
	sourceEntriesPerLong := 0
	sourceMask := int64(0)
	if sourceBits > 0 {
		sourceEntriesPerLong = 64 / int(sourceBits)
		sourceMask = (1 << sourceBits) - 1
	}

	var currentLong int64
	bitPosition := 0
	written := 0

	for entryIndex := range entryCount {
		paletteIndex := int64(0)
		if sourceBits == 0 {
			paletteIndex = 0
		} else {
			sourceLongIndex := entryIndex / sourceEntriesPerLong
			sourceBitOffset := (entryIndex % sourceEntriesPerLong) * int(sourceBits)
			if sourceLongIndex < len(container.Data) {
				paletteIndex = (container.Data[sourceLongIndex] >> sourceBitOffset) & sourceMask
			}
		}

		globalID := int64(0)
		if int(paletteIndex) < len(container.Palette) {
			globalID = int64(container.Palette[paletteIndex])
		}

		currentLong |= globalID << bitPosition
		bitPosition += int(directBits)

		if bitPosition+int(directBits) > 64 || entryIndex == entryCount-1 {
			writer.Int64(currentLong)
			written++
			currentLong = 0
			bitPosition = 0
		}
	}

	for written < longCount {
		writer.Int64(0)
		written++
	}
}
