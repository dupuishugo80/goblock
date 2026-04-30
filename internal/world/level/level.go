package level

import (
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dupuishugo80/goblock/internal/nbt"
)

// Level holds the metadata extracted from level.dat that the server
// needs for the initial spawn sequence.
type Level struct {
	SpawnX    int32
	SpawnY    int32
	SpawnZ    int32
	LevelName string
	Hardcore  bool
	GameType  int32
}

// ReadLevel reads level.dat from the given world directory.
func ReadLevel(worldDir string) (*Level, error) {
	levelPath := filepath.Join(worldDir, "level.dat")
	file, err := os.Open(levelPath)
	if err != nil {
		return nil, fmt.Errorf("level: open %s: %w", levelPath, err)
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("level: gzip %s: %w", levelPath, err)
	}
	defer gzipReader.Close()

	rawBytes := make([]byte, 0, 8192)
	buf := make([]byte, 4096)
	for {
		bytesRead, readErr := gzipReader.Read(buf)
		rawBytes = append(rawBytes, buf[:bytesRead]...)
		if readErr != nil {
			break
		}
	}

	rootTag, _, _, err := nbt.DecodeNamed(rawBytes)
	if err != nil {
		return nil, fmt.Errorf("level: decode NBT: %w", err)
	}
	root, ok := rootTag.(nbt.Compound)
	if !ok {
		return nil, fmt.Errorf("level: root is %T, expected Compound", rootTag)
	}

	data, ok := root["Data"]
	if !ok {
		return nil, fmt.Errorf("level: missing Data compound")
	}
	dataCompound, ok := data.(nbt.Compound)
	if !ok {
		return nil, fmt.Errorf("level: Data is %T, expected Compound", data)
	}

	levelInfo := &Level{}
	levelInfo.SpawnX = intOrDefault(dataCompound, "SpawnX", 0)
	levelInfo.SpawnY = intOrDefault(dataCompound, "SpawnY", 64)
	levelInfo.SpawnZ = intOrDefault(dataCompound, "SpawnZ", 0)
	levelInfo.GameType = intOrDefault(dataCompound, "GameType", 0)

	if nameTag, ok := dataCompound["LevelName"]; ok {
		if nameString, ok := nameTag.(nbt.String); ok {
			levelInfo.LevelName = string(nameString)
		}
	}
	if hardcoreTag, ok := dataCompound["hardcore"]; ok {
		if hardcoreByte, ok := hardcoreTag.(nbt.Byte); ok {
			levelInfo.Hardcore = hardcoreByte != 0
		}
	}

	return levelInfo, nil
}

func intOrDefault(compound nbt.Compound, key string, fallback int32) int32 {
	tag, ok := compound[key]
	if !ok {
		return fallback
	}
	switch value := tag.(type) {
	case nbt.Int:
		return int32(value)
	case nbt.Byte:
		return int32(value)
	case nbt.Short:
		return int32(value)
	case nbt.Long:
		return int32(value)
	default:
		return fallback
	}
}
