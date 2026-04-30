package anvil

import (
	"fmt"
	"sync"

	"github.com/dupuishugo80/goblock/internal/block"
	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/registry/generated"
	"github.com/dupuishugo80/goblock/internal/world/chunk"
)

var (
	airStateIDs  map[int32]bool
	airSetupOnce sync.Once
)

func ensureAirLookup() {
	airSetupOnce.Do(func() {
		airStateIDs = make(map[int32]bool, 3)
		for _, name := range []string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
			if stateID, found := block.DefaultState(name); found {
				airStateIDs[stateID] = true
			}
		}
	})
}

// ParseChunk decodes raw Anvil NBT bytes into a Chunk. The
// biomeLookup function resolves biome names (e.g. "minecraft:plains")
// to their registry IDs.
func ParseChunk(rawNBT []byte, biomeLookup func(string) (int32, bool)) (*chunk.Chunk, error) {
	rootTag, _, _, err := nbt.DecodeNamed(rawNBT)
	if err != nil {
		return nil, fmt.Errorf("anvil: decode chunk NBT: %w", err)
	}
	root, ok := rootTag.(nbt.Compound)
	if !ok {
		return nil, fmt.Errorf("anvil: chunk root is %T, expected Compound", rootTag)
	}

	chunkX, err := compoundInt(root, "xPos")
	if err != nil {
		return nil, err
	}
	chunkZ, err := compoundInt(root, "zPos")
	if err != nil {
		return nil, err
	}

	sections, err := parseSections(root, biomeLookup)
	if err != nil {
		return nil, fmt.Errorf("anvil: chunk [%d, %d]: %w", chunkX, chunkZ, err)
	}

	heightmaps := filterHeightmaps(root["Heightmaps"])

	blockEntities := parseBlockEntities(root)

	return &chunk.Chunk{
		X:             int32(chunkX),
		Z:             int32(chunkZ),
		Sections:      sections,
		Heightmaps:    heightmaps,
		BlockEntities: blockEntities,
	}, nil
}

func parseSections(root nbt.Compound, biomeLookup func(string) (int32, bool)) ([]*chunk.Section, error) {
	sectionsTag, ok := root["sections"]
	if !ok {
		return makeEmptySections(), nil
	}
	sectionsList, ok := sectionsTag.(nbt.List)
	if !ok {
		return nil, fmt.Errorf("sections is %T, expected List", sectionsTag)
	}

	sections := makeEmptySections()

	for _, itemTag := range sectionsList.Items {
		sectionCompound, ok := itemTag.(nbt.Compound)
		if !ok {
			continue
		}
		sectionYTag, ok := sectionCompound["Y"]
		if !ok {
			continue
		}
		sectionY := int8(sectionYTag.(nbt.Byte))
		sectionIndex := int(sectionY) - chunk.OverworldMinSectionY
		if sectionIndex < 0 || sectionIndex >= chunk.OverworldSectionCount {
			continue
		}

		section := &chunk.Section{Y: sectionY}

		if blockStatesTag, ok := sectionCompound["block_states"]; ok {
			if blockStatesCompound, ok := blockStatesTag.(nbt.Compound); ok {
				section.BlockStates = parseBlockPalette(blockStatesCompound)
			}
		}

		if biomesTag, ok := sectionCompound["biomes"]; ok {
			if biomesCompound, ok := biomesTag.(nbt.Compound); ok {
				section.Biomes = parseBiomePalette(biomesCompound, biomeLookup)
			}
		}

		section.NonAirCount = countNonAir(section.BlockStates)

		if skyLightTag, ok := sectionCompound["SkyLight"]; ok {
			if skyLightArray, ok := skyLightTag.(nbt.ByteArray); ok && len(skyLightArray) == chunk.LightBytesPerSection {
				section.SkyLight = []byte(skyLightArray)
			}
		}
		if section.SkyLight == nil {
			section.SkyLight = fullBrightSkyLight()
		}
		if blockLightTag, ok := sectionCompound["BlockLight"]; ok {
			if blockLightArray, ok := blockLightTag.(nbt.ByteArray); ok && len(blockLightArray) == chunk.LightBytesPerSection {
				section.BlockLight = []byte(blockLightArray)
			}
		}

		sections[sectionIndex] = section
	}

	return sections, nil
}

func makeEmptySections() []*chunk.Section {
	sections := make([]*chunk.Section, chunk.OverworldSectionCount)
	for i := range sections {
		sections[i] = emptySection(int8(i + chunk.OverworldMinSectionY))
	}
	return sections
}

func emptySection(sectionY int8) *chunk.Section {
	airID, _ := block.DefaultState("minecraft:air")
	plainsID := int32(0)
	return &chunk.Section{
		Y:           sectionY,
		NonAirCount: 0,
		BlockStates: chunk.PalettedContainer{
			Palette:      []int32{airID},
			BitsPerEntry: 0,
		},
		Biomes: chunk.PalettedContainer{
			Palette:      []int32{plainsID},
			BitsPerEntry: 0,
		},
		SkyLight: fullBrightSkyLight(),
	}
}

func fullBrightSkyLight() []byte {
	light := make([]byte, chunk.LightBytesPerSection)
	for i := range light {
		light[i] = 0xFF
	}
	return light
}

func parseBlockPalette(blockStatesCompound nbt.Compound) chunk.PalettedContainer {
	paletteTag, ok := blockStatesCompound["palette"]
	if !ok {
		airID, _ := block.DefaultState("minecraft:air")
		return chunk.PalettedContainer{
			Palette:      []int32{airID},
			BitsPerEntry: 0,
		}
	}
	paletteList, ok := paletteTag.(nbt.List)
	if !ok || len(paletteList.Items) == 0 {
		airID, _ := block.DefaultState("minecraft:air")
		return chunk.PalettedContainer{
			Palette:      []int32{airID},
			BitsPerEntry: 0,
		}
	}

	palette := make([]int32, len(paletteList.Items))
	for i, entryTag := range paletteList.Items {
		entryCompound, ok := entryTag.(nbt.Compound)
		if !ok {
			continue
		}
		blockName := ""
		if nameTag, ok := entryCompound["Name"]; ok {
			blockName = string(nameTag.(nbt.String))
		}

		var properties map[string]string
		if propsTag, ok := entryCompound["Properties"]; ok {
			if propsCompound, ok := propsTag.(nbt.Compound); ok {
				properties = make(map[string]string, len(propsCompound))
				for key, valueTag := range propsCompound {
					properties[key] = string(valueTag.(nbt.String))
				}
			}
		}

		stateID, found := block.StateFromProperties(blockName, properties)
		if !found {
			stateID, _ = block.DefaultState(blockName)
		}
		palette[i] = stateID
	}

	var data []int64
	if dataTag, ok := blockStatesCompound["data"]; ok {
		if longArray, ok := dataTag.(nbt.LongArray); ok {
			data = make([]int64, len(longArray))
			copy(data, []int64(longArray))
		}
	}

	bitsPerEntry := chunk.BitsFromDataLength(len(data), chunk.SectionBlockCount)

	return chunk.PalettedContainer{
		Palette:      palette,
		BitsPerEntry: bitsPerEntry,
		Data:         data,
	}
}

func parseBiomePalette(biomesCompound nbt.Compound, lookup func(string) (int32, bool)) chunk.PalettedContainer {
	paletteTag, ok := biomesCompound["palette"]
	if !ok {
		return chunk.PalettedContainer{
			Palette:      []int32{0},
			BitsPerEntry: 0,
		}
	}
	paletteList, ok := paletteTag.(nbt.List)
	if !ok || len(paletteList.Items) == 0 {
		return chunk.PalettedContainer{
			Palette:      []int32{0},
			BitsPerEntry: 0,
		}
	}

	palette := make([]int32, len(paletteList.Items))
	for i, entryTag := range paletteList.Items {
		biomeName := string(entryTag.(nbt.String))
		biomeID, found := lookup(biomeName)
		if !found {
			biomeID = 0
		}
		palette[i] = biomeID
	}

	var data []int64
	if dataTag, ok := biomesCompound["data"]; ok {
		if longArray, ok := dataTag.(nbt.LongArray); ok {
			data = make([]int64, len(longArray))
			copy(data, []int64(longArray))
		}
	}

	bitsPerEntry := chunk.BitsFromDataLength(len(data), chunk.SectionBiomeCount)

	return chunk.PalettedContainer{
		Palette:      palette,
		BitsPerEntry: bitsPerEntry,
		Data:         data,
	}
}

func countNonAir(container chunk.PalettedContainer) int16 {
	ensureAirLookup()
	if len(container.Palette) == 0 {
		return 0
	}
	if container.BitsPerEntry == 0 {
		if airStateIDs[container.Palette[0]] {
			return 0
		}
		return chunk.SectionBlockCount
	}

	hasAir := false
	allAir := true
	for _, stateID := range container.Palette {
		if airStateIDs[stateID] {
			hasAir = true
		} else {
			allAir = false
		}
	}
	if allAir {
		return 0
	}
	if !hasAir {
		return chunk.SectionBlockCount
	}

	nonAir := int16(0)
	entriesPerLong := 64 / int(container.BitsPerEntry)
	mask := int64((1 << container.BitsPerEntry) - 1)
	entryIndex := 0
	for _, packed := range container.Data {
		for bitOffset := range entriesPerLong {
			if entryIndex >= chunk.SectionBlockCount {
				break
			}
			paletteIndex := int((packed >> (bitOffset * int(container.BitsPerEntry))) & mask)
			if paletteIndex < len(container.Palette) && !airStateIDs[container.Palette[paletteIndex]] {
				nonAir++
			}
			entryIndex++
		}
	}
	return nonAir
}

func parseBlockEntities(root nbt.Compound) []chunk.BlockEntity {
	beTag, ok := root["block_entities"]
	if !ok {
		return nil
	}
	beList, ok := beTag.(nbt.List)
	if !ok || len(beList.Items) == 0 {
		return nil
	}

	entities := make([]chunk.BlockEntity, 0, len(beList.Items))
	for _, itemTag := range beList.Items {
		beCompound, ok := itemTag.(nbt.Compound)
		if !ok {
			continue
		}

		idTag, ok := beCompound["id"]
		if !ok {
			continue
		}
		beTypeName := string(idTag.(nbt.String))
		typeID, found := generated.BlockEntityTypeFromName(beTypeName)
		if !found {
			continue
		}

		beX, err := compoundInt(beCompound, "x")
		if err != nil {
			continue
		}
		beY, err := compoundInt(beCompound, "y")
		if err != nil {
			continue
		}
		beZ, err := compoundInt(beCompound, "z")
		if err != nil {
			continue
		}

		entities = append(entities, chunk.BlockEntity{
			XInChunk: uint8(beX) & 0x0F,
			ZInChunk: uint8(beZ) & 0x0F,
			Y:        int16(beY),
			TypeID:   int32(typeID),
			Data:     beCompound,
		})
	}
	return entities
}

func filterHeightmaps(raw nbt.Tag) nbt.Tag {
	compound, ok := raw.(nbt.Compound)
	if !ok {
		return nbt.Compound{
			"MOTION_BLOCKING": nbt.LongArray(make([]int64, 37)),
			"WORLD_SURFACE":   nbt.LongArray(make([]int64, 37)),
		}
	}
	filtered := nbt.Compound{}
	for _, key := range []string{"MOTION_BLOCKING", "WORLD_SURFACE"} {
		if value, exists := compound[key]; exists {
			filtered[key] = value
		} else {
			filtered[key] = nbt.LongArray(make([]int64, 37))
		}
	}
	return filtered
}

func compoundInt(compound nbt.Compound, key string) (int32, error) {
	tag, ok := compound[key]
	if !ok {
		return 0, fmt.Errorf("missing key %q", key)
	}
	switch value := tag.(type) {
	case nbt.Int:
		return int32(value), nil
	case nbt.Byte:
		return int32(value), nil
	case nbt.Short:
		return int32(value), nil
	case nbt.Long:
		return int32(value), nil
	default:
		return 0, fmt.Errorf("key %q is %T, expected numeric", key, tag)
	}
}
