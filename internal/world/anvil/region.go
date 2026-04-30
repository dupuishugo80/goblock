package anvil

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	sectorSize      = 4096
	headerSize      = 2 * sectorSize
	chunksPerRegion = 32 * 32
)

var (
	ErrChunkNotPresent = errors.New("anvil: chunk not present in region")
	ErrInvalidHeader   = errors.New("anvil: invalid region header")
)

// RegionFile reads chunk data from a single .mca region file using
// the Anvil format. Each region covers a 32×32 grid of chunks.
type RegionFile struct {
	file   *os.File
	header [chunksPerRegion]uint32
}

// OpenRegion opens the .mca file for the given region coordinates.
// The worldDir is the path to the world folder (containing /region/).
func OpenRegion(worldDir string, regionX, regionZ int32) (*RegionFile, error) {
	filename := fmt.Sprintf("r.%d.%d.mca", regionX, regionZ)
	regionPath := filepath.Join(worldDir, "region", filename)
	return OpenRegionFile(regionPath)
}

// OpenRegionFile opens a .mca file directly by path.
func OpenRegionFile(path string) (*RegionFile, error) {
	regionFile, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("anvil: open %s: %w", path, err)
	}
	region := &RegionFile{file: regionFile}
	if err := region.readHeader(); err != nil {
		regionFile.Close()
		return nil, err
	}
	return region, nil
}

func (region *RegionFile) Close() error {
	return region.file.Close()
}

// ReadChunkRaw reads the raw (decompressed) NBT bytes for the chunk
// at the given chunk coordinates within this region. Chunk coordinates
// are absolute (not region-relative).
func (region *RegionFile) ReadChunkRaw(chunkX, chunkZ int32) ([]byte, error) {
	localX := ((chunkX % 32) + 32) % 32
	localZ := ((chunkZ % 32) + 32) % 32
	index := localX + localZ*32

	entry := region.header[index]
	if entry == 0 {
		return nil, ErrChunkNotPresent
	}

	sectorOffset := int64(entry>>8) * sectorSize
	sectorCount := int64(entry & 0xFF)
	if sectorOffset < headerSize {
		return nil, fmt.Errorf("%w: offset %d below header", ErrInvalidHeader, sectorOffset)
	}

	chunkHeader := make([]byte, 5)
	if _, err := region.file.ReadAt(chunkHeader, sectorOffset); err != nil {
		return nil, fmt.Errorf("anvil: read chunk header at offset %d: %w", sectorOffset, err)
	}

	dataLength := int64(binary.BigEndian.Uint32(chunkHeader[0:4])) - 1
	compressionType := chunkHeader[4]

	if dataLength <= 0 || dataLength > sectorCount*sectorSize {
		return nil, fmt.Errorf("anvil: invalid data length %d (sectors=%d)", dataLength, sectorCount)
	}

	compressed := make([]byte, dataLength)
	if _, err := region.file.ReadAt(compressed, sectorOffset+5); err != nil {
		return nil, fmt.Errorf("anvil: read chunk data: %w", err)
	}

	return decompress(compressed, compressionType)
}

func (region *RegionFile) readHeader() error {
	headerBytes := make([]byte, sectorSize)
	if _, err := region.file.ReadAt(headerBytes, 0); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidHeader, err)
	}
	for i := range chunksPerRegion {
		region.header[i] = binary.BigEndian.Uint32(headerBytes[i*4 : i*4+4])
	}
	return nil
}

func decompress(data []byte, compressionType byte) ([]byte, error) {
	reader := bytes.NewReader(data)
	var decompressor io.ReadCloser
	var err error

	switch compressionType {
	case 1:
		decompressor, err = gzip.NewReader(reader)
	case 2:
		decompressor, err = zlib.NewReader(reader)
	case 3:
		return data, nil
	default:
		return nil, fmt.Errorf("anvil: unknown compression type %d", compressionType)
	}
	if err != nil {
		return nil, fmt.Errorf("anvil: init decompressor (type %d): %w", compressionType, err)
	}
	defer decompressor.Close()

	decompressed, err := io.ReadAll(decompressor)
	if err != nil {
		return nil, fmt.Errorf("anvil: decompress: %w", err)
	}
	return decompressed, nil
}
