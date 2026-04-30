package world

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/dupuishugo80/goblock/internal/nbt"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	"github.com/dupuishugo80/goblock/internal/server/registries"
	"github.com/dupuishugo80/goblock/internal/world/anvil"
	"github.com/dupuishugo80/goblock/internal/world/chunk"
	"github.com/dupuishugo80/goblock/internal/world/level"
)

// World provides access to a vanilla Minecraft world saved in the
// Anvil format. Region files and parsed chunks are cached for the
// lifetime of the World. Block mutations are kept in memory only.
type World struct {
	worldDir string
	Level    *level.Level

	regionsMu     sync.Mutex
	openedRegions map[regionKey]*anvil.RegionFile

	chunksMu     sync.Mutex
	cachedChunks map[chunkKey]*chunk.Chunk
}

type regionKey struct {
	x, z int32
}

type chunkKey struct {
	x, z int32
}

// Open loads a world from the given directory. It reads level.dat and
// prepares the region file cache.
func Open(worldDir string) (*World, error) {
	regionDir := filepath.Join(worldDir, "region")
	if _, err := os.Stat(regionDir); err != nil {
		return nil, fmt.Errorf("world: region directory missing: %w", err)
	}

	levelInfo, err := level.ReadLevel(worldDir)
	if err != nil {
		return nil, fmt.Errorf("world: %w", err)
	}

	slog.Info("world loaded",
		"name", levelInfo.LevelName,
		"spawn", fmt.Sprintf("[%d, %d, %d]", levelInfo.SpawnX, levelInfo.SpawnY, levelInfo.SpawnZ),
	)

	return &World{
		worldDir:      worldDir,
		Level:         levelInfo,
		openedRegions: make(map[regionKey]*anvil.RegionFile),
		cachedChunks:  make(map[chunkKey]*chunk.Chunk),
	}, nil
}

// GetChunk loads and parses the chunk at the given chunk coordinates.
// Parsed chunks are cached so subsequent calls return the same object.
// Returns nil without error if the chunk is not present in the region
// file.
func (overworld *World) GetChunk(chunkX, chunkZ int32) (*chunk.Chunk, error) {
	key := chunkKey{chunkX, chunkZ}

	overworld.chunksMu.Lock()
	if cached, ok := overworld.cachedChunks[key]; ok {
		overworld.chunksMu.Unlock()
		return cached, nil
	}
	overworld.chunksMu.Unlock()

	region, err := overworld.getRegion(chunkX>>5, chunkZ>>5)
	if err != nil {
		return nil, err
	}
	if region == nil {
		return nil, nil
	}

	rawNBT, err := region.ReadChunkRaw(chunkX, chunkZ)
	if err != nil {
		if errors.Is(err, anvil.ErrChunkNotPresent) {
			return nil, nil
		}
		return nil, fmt.Errorf("world: read chunk [%d, %d]: %w", chunkX, chunkZ, err)
	}

	parsed, err := anvil.ParseChunk(rawNBT, registries.BiomeIDFromName)
	if err != nil {
		return nil, fmt.Errorf("world: parse chunk [%d, %d]: %w", chunkX, chunkZ, err)
	}

	overworld.chunksMu.Lock()
	overworld.cachedChunks[key] = parsed
	overworld.chunksMu.Unlock()

	return parsed, nil
}

// SetBlock changes the block at the given world coordinates. The chunk
// is loaded and cached if not already present. The isAir predicate is
// used to maintain the section's non-air block count.
func (overworld *World) SetBlock(blockX, blockY, blockZ int, stateID int32, isAir func(int32) bool) error {
	chunkX := int32(blockX) >> 4
	chunkZ := int32(blockZ) >> 4
	loadedChunk, err := overworld.GetChunk(chunkX, chunkZ)
	if err != nil {
		return fmt.Errorf("world: SetBlock load chunk: %w", err)
	}
	if loadedChunk == nil {
		return fmt.Errorf("world: SetBlock chunk [%d, %d] not present", chunkX, chunkZ)
	}

	overworld.chunksMu.Lock()
	loadedChunk.SetBlock(blockX, blockY, blockZ, stateID, isAir)
	overworld.chunksMu.Unlock()

	return nil
}

// GetBlock returns the block state ID at the given world coordinates.
func (overworld *World) GetBlock(blockX, blockY, blockZ int) (int32, error) {
	chunkX := int32(blockX) >> 4
	chunkZ := int32(blockZ) >> 4
	loadedChunk, err := overworld.GetChunk(chunkX, chunkZ)
	if err != nil {
		return 0, fmt.Errorf("world: GetBlock load chunk: %w", err)
	}
	if loadedChunk == nil {
		return 0, nil
	}

	overworld.chunksMu.Lock()
	stateID := loadedChunk.GetBlock(blockX, blockY, blockZ)
	overworld.chunksMu.Unlock()

	return stateID, nil
}

// SurfaceY returns the Y coordinate where a player should stand at the
// given block coordinates, derived from MOTION_BLOCKING heightmap. Falls
// back to level.dat SpawnY + 1 if the chunk cannot be loaded.
func (overworld *World) SurfaceY(blockX, blockZ int32) int32 {
	chunkX := blockX >> 4
	chunkZ := blockZ >> 4
	loadedChunk, err := overworld.GetChunk(chunkX, chunkZ)
	if err != nil || loadedChunk == nil {
		return overworld.Level.SpawnY + 1
	}
	localX := int(blockX) & 0x0F
	localZ := int(blockZ) & 0x0F
	heightOffset := loadedChunk.MotionBlockingHeight(localX, localZ)
	return int32(chunk.OverworldMinY) + int32(heightOffset)
}

// Close releases all open region files.
func (overworld *World) Close() {
	overworld.regionsMu.Lock()
	defer overworld.regionsMu.Unlock()
	for _, region := range overworld.openedRegions {
		region.Close()
	}
	overworld.openedRegions = nil
}

// ChunkToPacket converts a parsed Chunk into a protocol MapChunk
// packet ready for sending to the client.
func ChunkToPacket(loadedChunk *chunk.Chunk) playclient.MapChunk {
	chunkData := chunk.EncodeChunkData(loadedChunk.Sections)
	skyMask, blockMask, emptySkyMask, emptyBlockMask, skyLight, blockLight := chunk.BuildLightMasks(loadedChunk.Sections)

	blockEntities := make([]playclient.ChunkBlockEntity, len(loadedChunk.BlockEntities))
	for i, be := range loadedChunk.BlockEntities {
		blockEntities[i] = playclient.ChunkBlockEntity{
			XInChunk: be.XInChunk,
			ZInChunk: be.ZInChunk,
			Y:        be.Y,
			TypeID:   be.TypeID,
			Data:     be.Data,
		}
	}

	heightmaps := loadedChunk.Heightmaps
	if heightmaps == nil {
		heightmaps = nbt.Compound{
			"MOTION_BLOCKING": nbt.LongArray(make([]int64, 37)),
			"WORLD_SURFACE":   nbt.LongArray(make([]int64, 37)),
		}
	}

	return playclient.MapChunk{
		X:                   loadedChunk.X,
		Z:                   loadedChunk.Z,
		Heightmaps:          heightmaps,
		ChunkData:           chunkData,
		BlockEntities:       blockEntities,
		SkyLightMask:        skyMask,
		BlockLightMask:      blockMask,
		EmptySkyLightMask:   emptySkyMask,
		EmptyBlockLightMask: emptyBlockMask,
		SkyLight:            skyLight,
		BlockLight:          blockLight,
	}
}

func (overworld *World) getRegion(regionX, regionZ int32) (*anvil.RegionFile, error) {
	key := regionKey{regionX, regionZ}

	overworld.regionsMu.Lock()
	defer overworld.regionsMu.Unlock()

	if region, cached := overworld.openedRegions[key]; cached {
		return region, nil
	}

	regionPath := filepath.Join(overworld.worldDir, "region", fmt.Sprintf("r.%d.%d.mca", regionX, regionZ))
	if _, err := os.Stat(regionPath); os.IsNotExist(err) {
		return nil, nil
	}

	region, err := anvil.OpenRegionFile(regionPath)
	if err != nil {
		return nil, err
	}
	overworld.openedRegions[key] = region
	return region, nil
}
