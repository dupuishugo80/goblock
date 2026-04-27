package registries

import (
	"testing"

	"github.com/dupuishugo80/goblock/internal/nbt"
)

func TestBuildKeysOnlyHasAllRegistries(t *testing.T) {
	registries := BuildKeysOnly()
	want := []string{
		"minecraft:dimension_type",
		"minecraft:worldgen/biome",
		"minecraft:damage_type",
		"minecraft:chat_type",
		"minecraft:painting_variant",
		"minecraft:wolf_variant",
		"minecraft:trim_pattern",
		"minecraft:trim_material",
		"minecraft:banner_pattern",
		"minecraft:enchantment",
		"minecraft:jukebox_song",
	}
	got := map[string]bool{}
	for _, registry := range registries {
		got[registry.RegistryID] = true
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("missing registry: %s", id)
		}
	}
}

func TestBuildKeysOnlyEntriesHaveNilValues(t *testing.T) {
	for _, registry := range BuildKeysOnly() {
		if len(registry.Entries) == 0 {
			t.Errorf("registry %s has zero entries", registry.RegistryID)
			continue
		}
		for _, entry := range registry.Entries {
			if entry.Value != nil {
				t.Errorf("registry %s entry %s: want nil Value (keys-only mode)", registry.RegistryID, entry.Key)
			}
		}
	}
}

func TestBuildKeysOnlyDimensionTypeHasFourEntries(t *testing.T) {
	for _, registry := range BuildKeysOnly() {
		if registry.RegistryID == "minecraft:dimension_type" {
			if len(registry.Entries) != 4 {
				t.Errorf("dimension_type: got %d entries, want 4", len(registry.Entries))
			}
			if registry.Entries[0].Key != "minecraft:overworld" {
				t.Errorf("dimension_type[0]: got %q, want minecraft:overworld", registry.Entries[0].Key)
			}
			return
		}
	}
	t.Fatal("dimension_type registry not found")
}

func TestBuildWithDataHasRequiredRegistries(t *testing.T) {
	registries := BuildWithData()
	want := []string{
		"minecraft:dimension_type",
		"minecraft:worldgen/biome",
		"minecraft:damage_type",
		"minecraft:chat_type",
		"minecraft:painting_variant",
		"minecraft:wolf_variant",
	}
	got := map[string]bool{}
	for _, registry := range registries {
		got[registry.RegistryID] = true
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("missing registry: %s", id)
		}
	}
}

func TestBuildWithDataEntriesEncodeAsNBT(t *testing.T) {
	for _, registry := range BuildWithData() {
		for _, entry := range registry.Entries {
			if entry.Value == nil {
				continue
			}
			if _, err := nbt.Encode(entry.Value); err != nil {
				t.Errorf("registry %s entry %s: encode failed: %v", registry.RegistryID, entry.Key, err)
			}
		}
	}
}

func TestOverworldDimensionTypeHasKeyFields(t *testing.T) {
	tag := overworldDimensionType()
	required := []string{
		"has_skylight", "has_ceiling", "ultrawarm", "natural",
		"coordinate_scale", "bed_works", "respawn_anchor_works",
		"min_y", "height", "logical_height", "infiniburn", "effects",
		"ambient_light", "piglin_safe", "has_raids",
		"monster_spawn_block_light_limit", "monster_spawn_light_level",
	}
	for _, key := range required {
		if _, ok := tag[key]; !ok {
			t.Errorf("overworld dimension_type missing %q", key)
		}
	}
}

func TestMonsterSpawnLightLevelFlatStructure(t *testing.T) {
	tag := overworldDimensionType()
	spawnLight, ok := tag["monster_spawn_light_level"]
	if !ok {
		t.Fatal("missing monster_spawn_light_level")
	}
	compound, ok := spawnLight.(nbt.Compound)
	if !ok {
		t.Fatalf("want Compound, got %T", spawnLight)
	}
	if _, ok := compound["value"]; ok {
		t.Error("monster_spawn_light_level has nested 'value' compound — fields must be flat alongside 'type'")
	}
	for _, key := range []string{"type", "min_inclusive", "max_inclusive"} {
		if _, ok := compound[key]; !ok {
			t.Errorf("monster_spawn_light_level missing %q", key)
		}
	}
}

func TestPlainsBiomeEffectsIsCompound(t *testing.T) {
	tag := plainsBiome()
	effects, ok := tag["effects"]
	if !ok {
		t.Fatal("plains biome missing effects")
	}
	compound, ok := effects.(nbt.Compound)
	if !ok {
		t.Fatalf("plains.effects: want Compound, got %T", effects)
	}
	for _, key := range []string{"fog_color", "water_color", "water_fog_color", "sky_color"} {
		if _, ok := compound[key]; !ok {
			t.Errorf("plains.effects missing %q", key)
		}
	}
}
