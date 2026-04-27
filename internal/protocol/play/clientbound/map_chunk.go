package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// ChunkBlockEntity is one entry in MapChunk.BlockEntities. The X/Z
// pair is encoded on the wire as a single byte (4-bit each, packed
// X<<4 | Z) followed by the section-relative Y as i16, type id and
// optional NBT.
type ChunkBlockEntity struct {
	XInChunk uint8
	ZInChunk uint8
	Y        int16
	TypeID   int32
	Data     nbt.Tag
}

// MapChunk ships a single chunk's column to the client. ChunkData is
// the pre-encoded section payload (block + biome paletted containers
// for every section, in min_y → max_y order). Heightmaps is the
// anonymousNbt compound carrying motion-blocking / world-surface
// heightmaps. The four light masks and arrays follow Mojang's
// "non-default sky light bits → array of 2048-byte sections" layout.
//
// Hand-written: codegen skips this packet because of the heightmaps
// (anonymousNbt) and blockEntities (array of nested container) fields.
// TODO: replace by codegen output once anonymousNbt and arrays of
// nested container are supported.
type MapChunk struct {
	X, Z                int32
	Heightmaps          nbt.Tag
	ChunkData           []byte
	BlockEntities       []ChunkBlockEntity
	SkyLightMask        []int64
	BlockLightMask      []int64
	EmptySkyLightMask   []int64
	EmptyBlockLightMask []int64
	SkyLight            [][]byte
	BlockLight          [][]byte
}

func (*MapChunk) PacketID() int32 { return 0x27 }

func (packet *MapChunk) Encode(writer *codec.Writer) {
	writer.Int32(packet.X)
	writer.Int32(packet.Z)

	encodedHeightmaps, err := nbt.Encode(packet.Heightmaps)
	if err != nil {
		panic(fmt.Sprintf("MapChunk: encode heightmaps NBT: %v", err))
	}
	writer.AppendBytes(encodedHeightmaps)

	writer.VarInt(int32(len(packet.ChunkData)))
	writer.AppendBytes(packet.ChunkData)

	writer.VarInt(int32(len(packet.BlockEntities)))
	for _, entity := range packet.BlockEntities {
		writer.Uint8(((entity.XInChunk & 0x0F) << 4) | (entity.ZInChunk & 0x0F))
		writer.Int16(entity.Y)
		writer.VarInt(entity.TypeID)
		if entity.Data == nil {
			writer.Uint8(uint8(nbt.TagEnd))
			continue
		}
		encoded, err := nbt.Encode(entity.Data)
		if err != nil {
			panic(fmt.Sprintf("MapChunk: encode block entity NBT: %v", err))
		}
		writer.AppendBytes(encoded)
	}

	writeI64Array(writer, packet.SkyLightMask)
	writeI64Array(writer, packet.BlockLightMask)
	writeI64Array(writer, packet.EmptySkyLightMask)
	writeI64Array(writer, packet.EmptyBlockLightMask)
	writeByteArrayArray(writer, packet.SkyLight)
	writeByteArrayArray(writer, packet.BlockLight)
}

// Decode is provided so round-trip tests work. It does not handle the
// blockEntities NBT payload (anonOptionalNbt — TAG_End sentinel for
// "no data") in the general case; tests must construct empty
// BlockEntities lists.
func (packet *MapChunk) Decode(reader *codec.Reader) error {
	var err error
	if packet.X, err = reader.Int32(); err != nil {
		return err
	}
	if packet.Z, err = reader.Int32(); err != nil {
		return err
	}
	heightmaps, consumed, err := nbt.Decode(reader.Bytes())
	if err != nil {
		return fmt.Errorf("MapChunk: decode heightmaps: %w", err)
	}
	packet.Heightmaps = heightmaps
	if err := reader.Skip(consumed); err != nil {
		return err
	}
	chunkLen, err := reader.VarInt()
	if err != nil {
		return err
	}
	if chunkLen < 0 {
		return fmt.Errorf("MapChunk: negative chunk data length")
	}
	if reader.Remaining() < int(chunkLen) {
		return fmt.Errorf("MapChunk: chunk data short")
	}
	packet.ChunkData = append([]byte(nil), reader.Bytes()[:chunkLen]...)
	if err := reader.Skip(int(chunkLen)); err != nil {
		return err
	}

	blockEntityCount, err := reader.VarInt()
	if err != nil {
		return err
	}
	if blockEntityCount < 0 {
		return fmt.Errorf("MapChunk: negative block entity count")
	}
	packet.BlockEntities = make([]ChunkBlockEntity, blockEntityCount)
	for index := range packet.BlockEntities {
		entity := &packet.BlockEntities[index]
		packed, err := reader.Uint8()
		if err != nil {
			return err
		}
		entity.XInChunk = (packed >> 4) & 0x0F
		entity.ZInChunk = packed & 0x0F
		if entity.Y, err = reader.Int16(); err != nil {
			return err
		}
		if entity.TypeID, err = reader.VarInt(); err != nil {
			return err
		}
		tagType, err := reader.Uint8()
		if err != nil {
			return err
		}
		if nbt.TagID(tagType) == nbt.TagEnd {
			continue
		}
		return fmt.Errorf("MapChunk: decoder does not support non-empty block entity NBT")
	}

	if packet.SkyLightMask, err = readI64Array(reader); err != nil {
		return err
	}
	if packet.BlockLightMask, err = readI64Array(reader); err != nil {
		return err
	}
	if packet.EmptySkyLightMask, err = readI64Array(reader); err != nil {
		return err
	}
	if packet.EmptyBlockLightMask, err = readI64Array(reader); err != nil {
		return err
	}
	if packet.SkyLight, err = readByteArrayArray(reader); err != nil {
		return err
	}
	if packet.BlockLight, err = readByteArrayArray(reader); err != nil {
		return err
	}
	return nil
}

func writeI64Array(writer *codec.Writer, values []int64) {
	writer.VarInt(int32(len(values)))
	for _, value := range values {
		writer.Int64(value)
	}
}

func readI64Array(reader *codec.Reader) ([]int64, error) {
	count, err := reader.VarInt()
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, fmt.Errorf("negative i64 array count: %d", count)
	}
	out := make([]int64, count)
	for index := range out {
		if out[index], err = reader.Int64(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func writeByteArrayArray(writer *codec.Writer, arrays [][]byte) {
	writer.VarInt(int32(len(arrays)))
	for _, array := range arrays {
		writer.VarInt(int32(len(array)))
		writer.AppendBytes(array)
	}
}

func readByteArrayArray(reader *codec.Reader) ([][]byte, error) {
	count, err := reader.VarInt()
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, fmt.Errorf("negative byte array count: %d", count)
	}
	out := make([][]byte, count)
	for index := range out {
		size, err := reader.VarInt()
		if err != nil {
			return nil, err
		}
		if size < 0 {
			return nil, fmt.Errorf("negative byte array size: %d", size)
		}
		if reader.Remaining() < int(size) {
			return nil, fmt.Errorf("short byte array")
		}
		out[index] = append([]byte(nil), reader.Bytes()[:size]...)
		if err := reader.Skip(int(size)); err != nil {
			return nil, err
		}
	}
	return out, nil
}
