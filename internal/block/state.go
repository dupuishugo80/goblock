package block

import (
	"sort"
	"strings"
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
