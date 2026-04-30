package registries

import "sync"

var (
	biomeByName    map[string]int32
	biomeSetupOnce sync.Once
)

func ensureBiomeLookup() {
	biomeSetupOnce.Do(func() {
		biomeByName = make(map[string]int32, len(biomeKeys))
		for index, key := range biomeKeys {
			biomeByName[key] = int32(index)
		}
	})
}

// BiomeIDFromName returns the protocol ID for a biome name and true
// if found. The ID matches the entry index in the registry data sent
// during configuration.
func BiomeIDFromName(name string) (int32, bool) {
	ensureBiomeLookup()
	biomeID, found := biomeByName[name]
	return biomeID, found
}
