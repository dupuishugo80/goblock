package block

import (
	"sort"
	"strings"
	"sync"
)

// StateFromProperties returns the global state ID for a block name
// with the given property values. Returns (0, false) if unknown.
func StateFromProperties(blockName string, properties map[string]string) (int32, bool) {
	key := canonicalKey(blockName, properties)
	stateID, found := stateByKey[key]
	return stateID, found
}

// DefaultState returns the default state ID for a block name.
func DefaultState(blockName string) (int32, bool) {
	stateID, found := defaultStateByName[blockName]
	return stateID, found
}

var (
	airStateSet     map[int32]bool
	airStateSetOnce sync.Once

	blockNameFromState     map[int32]string
	blockNameFromStateOnce sync.Once
)

// IsAir returns true if stateID is minecraft:air, cave_air, or void_air.
func IsAir(stateID int32) bool {
	airStateSetOnce.Do(func() {
		airStateSet = make(map[int32]bool, 3)
		for _, name := range []string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
			if id, found := DefaultState(name); found {
				airStateSet[id] = true
			}
		}
	})
	return airStateSet[stateID]
}

// BlockNameFromState returns the block name (e.g. "minecraft:stone")
// for a global block state ID. The reverse map is built lazily from
// the generated stateByKey table.
func BlockNameFromState(stateID int32) (string, bool) {
	blockNameFromStateOnce.Do(func() {
		blockNameFromState = make(map[int32]string, len(stateByKey))
		for key, sid := range stateByKey {
			name, _, _ := strings.Cut(key, "|")
			blockNameFromState[sid] = name
		}
	})
	name, ok := blockNameFromState[stateID]
	return name, ok
}

func canonicalKey(blockName string, properties map[string]string) string {
	if len(properties) == 0 {
		return blockName
	}
	propNames := make([]string, 0, len(properties))
	for name := range properties {
		propNames = append(propNames, name)
	}
	sort.Strings(propNames)

	var sb strings.Builder
	sb.WriteString(blockName)
	sb.WriteByte('|')
	for i, name := range propNames {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(name)
		sb.WriteByte('=')
		sb.WriteString(properties[name])
	}
	return sb.String()
}
