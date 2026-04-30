package chunk

// SetBlock changes the block state at absolute block coordinates within
// this chunk column. The isAir predicate tells whether a global state
// ID is an air variant (for NonAirCount bookkeeping).
func (loadedChunk *Chunk) SetBlock(blockX, blockY, blockZ int, stateID int32, isAir func(int32) bool) {
	sectionIndex := (blockY - OverworldMinY) / 16
	if sectionIndex < 0 || sectionIndex >= OverworldSectionCount {
		return
	}
	section := loadedChunk.Sections[sectionIndex]
	localX := blockX & 0x0F
	localY := blockY & 0x0F
	localZ := blockZ & 0x0F

	blockIndex := localY*256 + localZ*16 + localX
	oldStateID := section.BlockStates.getGlobalID(blockIndex)

	section.BlockStates.setGlobalID(blockIndex, stateID, SectionBlockCount)

	oldIsAir := isAir(oldStateID)
	newIsAir := isAir(stateID)
	if oldIsAir && !newIsAir {
		section.NonAirCount++
	} else if !oldIsAir && newIsAir {
		section.NonAirCount--
	}
}

// GetBlock returns the block state ID at absolute block coordinates
// within this chunk column.
func (loadedChunk *Chunk) GetBlock(blockX, blockY, blockZ int) int32 {
	sectionIndex := (blockY - OverworldMinY) / 16
	if sectionIndex < 0 || sectionIndex >= OverworldSectionCount {
		return 0
	}
	section := loadedChunk.Sections[sectionIndex]
	localX := blockX & 0x0F
	localY := blockY & 0x0F
	localZ := blockZ & 0x0F

	blockIndex := localY*256 + localZ*16 + localX
	return section.BlockStates.getGlobalID(blockIndex)
}

func (container *PalettedContainer) getGlobalID(entryIndex int) int32 {
	if container.BitsPerEntry == 0 {
		if len(container.Palette) == 0 {
			return 0
		}
		return container.Palette[0]
	}
	paletteIndex := container.getEntry(entryIndex)
	if paletteIndex < len(container.Palette) {
		return container.Palette[paletteIndex]
	}
	return 0
}

func (container *PalettedContainer) setGlobalID(entryIndex int, globalID int32, totalEntries int) {
	paletteSlot := -1
	for i, entry := range container.Palette {
		if entry == globalID {
			paletteSlot = i
			break
		}
	}
	if paletteSlot == -1 {
		container.Palette = append(container.Palette, globalID)
		paletteSlot = len(container.Palette) - 1
	}

	requiredBpe := BitsFor(len(container.Palette))
	if requiredBpe > container.BitsPerEntry {
		container.repack(requiredBpe, totalEntries)
	}

	if container.BitsPerEntry == 0 {
		return
	}

	container.setEntry(entryIndex, paletteSlot)
}

func (container *PalettedContainer) getEntry(entryIndex int) int {
	entriesPerLong := 64 / int(container.BitsPerEntry)
	longIndex := entryIndex / entriesPerLong
	bitOffset := (entryIndex % entriesPerLong) * int(container.BitsPerEntry)
	if longIndex >= len(container.Data) {
		return 0
	}
	mask := int64((1 << container.BitsPerEntry) - 1)
	return int((container.Data[longIndex] >> bitOffset) & mask)
}

func (container *PalettedContainer) setEntry(entryIndex int, paletteIndex int) {
	entriesPerLong := 64 / int(container.BitsPerEntry)
	longIndex := entryIndex / entriesPerLong
	bitOffset := (entryIndex % entriesPerLong) * int(container.BitsPerEntry)
	if longIndex >= len(container.Data) {
		return
	}
	mask := int64((1 << container.BitsPerEntry) - 1)
	container.Data[longIndex] &= ^(mask << bitOffset)
	container.Data[longIndex] |= int64(paletteIndex) << bitOffset
}

// repack rebuilds the data array at the new bits-per-entry, copying all
// existing palette indices from the old layout.
func (container *PalettedContainer) repack(newBpe uint8, totalEntries int) {
	oldBpe := container.BitsPerEntry

	newEntriesPerLong := 64 / int(newBpe)
	newLongCount := (totalEntries + newEntriesPerLong - 1) / newEntriesPerLong
	newData := make([]int64, newLongCount)

	if oldBpe == 0 {
		container.BitsPerEntry = newBpe
		container.Data = newData
		return
	}

	oldEntriesPerLong := 64 / int(oldBpe)
	oldMask := int64((1 << oldBpe) - 1)

	for i := range totalEntries {
		oldLongIndex := i / oldEntriesPerLong
		oldBitOffset := (i % oldEntriesPerLong) * int(oldBpe)
		paletteIndex := int64(0)
		if oldLongIndex < len(container.Data) {
			paletteIndex = (container.Data[oldLongIndex] >> oldBitOffset) & oldMask
		}

		newLongIndex := i / newEntriesPerLong
		newBitOffset := (i % newEntriesPerLong) * int(newBpe)
		newData[newLongIndex] |= paletteIndex << newBitOffset
	}

	container.BitsPerEntry = newBpe
	container.Data = newData
}
