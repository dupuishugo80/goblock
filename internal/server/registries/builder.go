// Package registries builds the vanilla 1.21 registry payloads the
// client requires during the configuration phase.
//
// Two modes:
//   - BuildKeysOnly: every entry listed with HasData=false — used when
//     the client acknowledged the core:1.21 known pack and will load
//     NBT from its built-in datapack.
//   - BuildWithData: entries carry full NBT compounds — used when the
//     client did NOT acknowledge the core pack. Currently covers only
//     a minimal subset of entries; expanding to full vanilla parity is
//     deferred to a later milestone.
package registries

import (
	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration/clientbound"
)

// BuildKeysOnly returns RegistryData packets listing every entry for
// all 11 vanilla 1.21 data-driven registries, with HasData=false on
// every entry. The client resolves the NBT from its built-in copy of
// the minecraft:core:1.21 datapack.
func BuildKeysOnly() []clientbound.RegistryData {
	result := make([]clientbound.RegistryData, len(registryKeyTable))
	for tableIndex, table := range registryKeyTable {
		entries := make([]clientbound.RegistryEntry, len(table.Keys))
		for keyIndex, key := range table.Keys {
			entries[keyIndex] = clientbound.RegistryEntry{Key: key, Value: nil}
		}
		result[tableIndex] = clientbound.RegistryData{
			RegistryID: table.RegistryID,
			Entries:    entries,
		}
	}
	return result
}

// BuildWithData returns RegistryData packets with full NBT compounds.
// Used when the client did not acknowledge the core:1.21 known pack.
// Currently covers a minimal subset; clients missing core:1.21 may
// encounter errors for registries not yet fully populated here.
func BuildWithData() []clientbound.RegistryData {
	return []clientbound.RegistryData{
		{
			RegistryID: "minecraft:dimension_type",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:overworld", Value: overworldDimensionType()},
			},
		},
		{
			RegistryID: "minecraft:worldgen/biome",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:plains", Value: plainsBiome()},
			},
		},
		{
			RegistryID: "minecraft:damage_type",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:generic", Value: genericDamageType()},
			},
		},
		{
			RegistryID: "minecraft:chat_type",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:chat", Value: vanillaChatType()},
			},
		},
		{
			RegistryID: "minecraft:painting_variant",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:kebab", Value: kebabPainting()},
			},
		},
		{
			RegistryID: "minecraft:wolf_variant",
			Entries: []clientbound.RegistryEntry{
				{Key: "minecraft:pale", Value: paleWolfVariant()},
			},
		},
	}
}

func overworldDimensionType() nbt.Compound {
	return nbt.Compound{
		"has_skylight":                    nbt.Byte(1),
		"has_ceiling":                     nbt.Byte(0),
		"ultrawarm":                       nbt.Byte(0),
		"natural":                         nbt.Byte(1),
		"coordinate_scale":                nbt.Double(1.0),
		"bed_works":                       nbt.Byte(1),
		"respawn_anchor_works":            nbt.Byte(0),
		"min_y":                           nbt.Int(-64),
		"height":                          nbt.Int(384),
		"logical_height":                  nbt.Int(384),
		"infiniburn":                      nbt.String("#minecraft:infiniburn_overworld"),
		"effects":                         nbt.String("minecraft:overworld"),
		"ambient_light":                   nbt.Float(0.0),
		"piglin_safe":                     nbt.Byte(0),
		"has_raids":                       nbt.Byte(1),
		"monster_spawn_block_light_limit": nbt.Int(0),
		"monster_spawn_light_level": nbt.Compound{
			"type":          nbt.String("minecraft:uniform"),
			"min_inclusive": nbt.Int(0),
			"max_inclusive": nbt.Int(7),
		},
	}
}

func plainsBiome() nbt.Compound {
	return nbt.Compound{
		"has_precipitation": nbt.Byte(1),
		"temperature":       nbt.Float(0.8),
		"downfall":          nbt.Float(0.4),
		"effects": nbt.Compound{
			"fog_color":       nbt.Int(12638463),
			"water_color":     nbt.Int(4159204),
			"water_fog_color": nbt.Int(329011),
			"sky_color":       nbt.Int(7907327),
			"mood_sound": nbt.Compound{
				"sound":               nbt.String("minecraft:ambient.cave"),
				"tick_delay":          nbt.Int(6000),
				"block_search_extent": nbt.Int(8),
				"offset":              nbt.Double(2.0),
			},
		},
	}
}

func genericDamageType() nbt.Compound {
	return nbt.Compound{
		"message_id": nbt.String("generic"),
		"scaling":    nbt.String("when_caused_by_living_non_player"),
		"exhaustion": nbt.Float(0),
	}
}

func vanillaChatType() nbt.Compound {
	return nbt.Compound{
		"chat": nbt.Compound{
			"translation_key": nbt.String("chat.type.text"),
			"parameters": nbt.List{
				ElementType: nbt.TagString,
				Items:       []nbt.Tag{nbt.String("sender"), nbt.String("content")},
			},
		},
		"narration": nbt.Compound{
			"translation_key": nbt.String("chat.type.text.narrate"),
			"parameters": nbt.List{
				ElementType: nbt.TagString,
				Items:       []nbt.Tag{nbt.String("sender"), nbt.String("content")},
			},
		},
	}
}

func kebabPainting() nbt.Compound {
	return nbt.Compound{
		"asset_id": nbt.String("minecraft:kebab"),
		"width":    nbt.Int(1),
		"height":   nbt.Int(1),
	}
}

func paleWolfVariant() nbt.Compound {
	return nbt.Compound{
		"wild_texture":  nbt.String("minecraft:entity/wolf/wolf"),
		"tame_texture":  nbt.String("minecraft:entity/wolf/wolf_tame"),
		"angry_texture": nbt.String("minecraft:entity/wolf/wolf_angry"),
		"biomes":        nbt.String("minecraft:taiga"),
	}
}
