package nbt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

var (
	ErrShortBuffer    = errors.New("nbt: short buffer")
	ErrUnknownTag     = errors.New("nbt: unknown tag id")
	ErrNegativeLength = errors.New("nbt: negative length prefix")
	ErrUnexpectedEnd  = errors.New("nbt: unexpected TAG_End at root")
)

// Decode parses a network-format NBT tag (1.20.2+): the first byte is
// the tag type, followed by its payload directly without a name. The
// returned int is the number of bytes consumed.
func Decode(source []byte) (Tag, int, error) {
	state := decoder{buf: source}
	tagType, err := state.readUint8()
	if err != nil {
		return nil, 0, err
	}
	if TagID(tagType) == TagEnd {
		return nil, 0, ErrUnexpectedEnd
	}
	tag, err := state.readPayload(TagID(tagType))
	if err != nil {
		return nil, 0, err
	}
	return tag, state.offset, nil
}

// DecodeNamed parses an Anvil-format NBT tag: tag type, uint16-prefixed
// name, then payload. Returns the tag, the root name (usually "") and
// the number of bytes consumed.
func DecodeNamed(source []byte) (Tag, string, int, error) {
	state := decoder{buf: source}
	tagType, err := state.readUint8()
	if err != nil {
		return nil, "", 0, err
	}
	if TagID(tagType) == TagEnd {
		return nil, "", 0, ErrUnexpectedEnd
	}
	rootName, err := state.readString()
	if err != nil {
		return nil, "", 0, err
	}
	tag, err := state.readPayload(TagID(tagType))
	if err != nil {
		return nil, "", 0, err
	}
	return tag, rootName, state.offset, nil
}

type decoder struct {
	buf    []byte
	offset int
}

func (d *decoder) remaining() int {
	return len(d.buf) - d.offset
}

func (d *decoder) readPayload(id TagID) (Tag, error) {
	switch id {
	case TagByte:
		raw, err := d.readInt8()
		if err != nil {
			return nil, err
		}
		return Byte(raw), nil
	case TagShort:
		raw, err := d.readInt16()
		if err != nil {
			return nil, err
		}
		return Short(raw), nil
	case TagInt:
		raw, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		return Int(raw), nil
	case TagLong:
		raw, err := d.readInt64()
		if err != nil {
			return nil, err
		}
		return Long(raw), nil
	case TagFloat:
		raw, err := d.readFloat32()
		if err != nil {
			return nil, err
		}
		return Float(raw), nil
	case TagDouble:
		raw, err := d.readFloat64()
		if err != nil {
			return nil, err
		}
		return Double(raw), nil
	case TagByteArray:
		return d.readByteArray()
	case TagString:
		raw, err := d.readString()
		if err != nil {
			return nil, err
		}
		return String(raw), nil
	case TagList:
		return d.readList()
	case TagCompound:
		return d.readCompound()
	case TagIntArray:
		return d.readIntArray()
	case TagLongArray:
		return d.readLongArray()
	case TagEnd:
		return nil, ErrUnexpectedEnd
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnknownTag, id)
	}
}

func (d *decoder) readUint8() (uint8, error) {
	if d.remaining() < 1 {
		return 0, ErrShortBuffer
	}
	value := d.buf[d.offset]
	d.offset++
	return value, nil
}

func (d *decoder) readInt8() (int8, error) {
	raw, err := d.readUint8()
	return int8(raw), err
}

func (d *decoder) readUint16() (uint16, error) {
	if d.remaining() < 2 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint16(d.buf[d.offset:])
	d.offset += 2
	return value, nil
}

func (d *decoder) readInt16() (int16, error) {
	raw, err := d.readUint16()
	return int16(raw), err
}

func (d *decoder) readUint32() (uint32, error) {
	if d.remaining() < 4 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint32(d.buf[d.offset:])
	d.offset += 4
	return value, nil
}

func (d *decoder) readInt32() (int32, error) {
	raw, err := d.readUint32()
	return int32(raw), err
}

func (d *decoder) readUint64() (uint64, error) {
	if d.remaining() < 8 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint64(d.buf[d.offset:])
	d.offset += 8
	return value, nil
}

func (d *decoder) readInt64() (int64, error) {
	raw, err := d.readUint64()
	return int64(raw), err
}

func (d *decoder) readFloat32() (float32, error) {
	bits, err := d.readUint32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(bits), nil
}

func (d *decoder) readFloat64() (float64, error) {
	bits, err := d.readUint64()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(bits), nil
}

// readString reads a uint16-length prefixed sequence of bytes. NBT's
// spec mandates Java's Modified UTF-8, but vanilla payloads are
// effectively ASCII or BMP UTF-8 in practice — full MUTF-8 conversion
// (NUL escape, surrogate pairs for supplementary planes) is deferred
// until a real payload demands it.
func (d *decoder) readString() (string, error) {
	length, err := d.readUint16()
	if err != nil {
		return "", err
	}
	if d.remaining() < int(length) {
		return "", ErrShortBuffer
	}
	raw := d.buf[d.offset : d.offset+int(length)]
	d.offset += int(length)
	return string(raw), nil
}

func (d *decoder) readByteArray() (ByteArray, error) {
	length, err := d.readInt32()
	if err != nil {
		return nil, err
	}
	if length < 0 {
		return nil, ErrNegativeLength
	}
	if d.remaining() < int(length) {
		return nil, ErrShortBuffer
	}
	out := make(ByteArray, length)
	copy(out, d.buf[d.offset:d.offset+int(length)])
	d.offset += int(length)
	return out, nil
}

func (d *decoder) readIntArray() (IntArray, error) {
	length, err := d.readInt32()
	if err != nil {
		return nil, err
	}
	if length < 0 {
		return nil, ErrNegativeLength
	}
	if d.remaining() < int(length)*4 {
		return nil, ErrShortBuffer
	}
	out := make(IntArray, length)
	for i := range int(length) {
		out[i] = int32(binary.BigEndian.Uint32(d.buf[d.offset:]))
		d.offset += 4
	}
	return out, nil
}

func (d *decoder) readLongArray() (LongArray, error) {
	length, err := d.readInt32()
	if err != nil {
		return nil, err
	}
	if length < 0 {
		return nil, ErrNegativeLength
	}
	if d.remaining() < int(length)*8 {
		return nil, ErrShortBuffer
	}
	out := make(LongArray, length)
	for i := range int(length) {
		out[i] = int64(binary.BigEndian.Uint64(d.buf[d.offset:]))
		d.offset += 8
	}
	return out, nil
}

func (d *decoder) readList() (List, error) {
	elementType, err := d.readUint8()
	if err != nil {
		return List{}, err
	}
	length, err := d.readInt32()
	if err != nil {
		return List{}, err
	}
	if length < 0 {
		return List{}, ErrNegativeLength
	}
	// Mojang's spec: an empty list still carries its element type byte;
	// when length is zero the type is conventionally TagEnd.
	if length == 0 {
		return List{ElementType: TagID(elementType), Items: nil}, nil
	}
	items := make([]Tag, length)
	for i := range int(length) {
		item, err := d.readPayload(TagID(elementType))
		if err != nil {
			return List{}, err
		}
		items[i] = item
	}
	return List{ElementType: TagID(elementType), Items: items}, nil
}

func (d *decoder) readCompound() (Compound, error) {
	result := Compound{}
	for {
		tagType, err := d.readUint8()
		if err != nil {
			return nil, err
		}
		if TagID(tagType) == TagEnd {
			return result, nil
		}
		name, err := d.readString()
		if err != nil {
			return nil, err
		}
		payload, err := d.readPayload(TagID(tagType))
		if err != nil {
			return nil, err
		}
		result[name] = payload
	}
}
