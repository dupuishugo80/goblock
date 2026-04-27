package nbt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
)

var (
	ErrUnsupportedTag = errors.New("nbt: unsupported tag type")
	ErrStringTooLong  = errors.New("nbt: string exceeds uint16 length limit")
)

// Encode serializes a Tag in network format (1.20.2+): tag type byte
// followed directly by the typed payload, no root name.
func Encode(tag Tag) ([]byte, error) {
	state := encoder{}
	if err := state.writeTag(tag); err != nil {
		return nil, err
	}
	return state.buf, nil
}

// EncodeNamed serializes a Tag in Anvil format: tag type byte, then a
// uint16-prefixed root name, then the payload.
func EncodeNamed(name string, tag Tag) ([]byte, error) {
	state := encoder{}
	tagID := tagIDFor(tag)
	if tagID == TagEnd {
		return nil, fmt.Errorf("%w: %T", ErrUnsupportedTag, tag)
	}
	state.writeUint8(uint8(tagID))
	if err := state.writeString(name); err != nil {
		return nil, err
	}
	if err := state.writePayload(tag); err != nil {
		return nil, err
	}
	return state.buf, nil
}

type encoder struct {
	buf []byte
}

func (e *encoder) writeTag(tag Tag) error {
	tagID := tagIDFor(tag)
	if tagID == TagEnd {
		return fmt.Errorf("%w: %T", ErrUnsupportedTag, tag)
	}
	e.writeUint8(uint8(tagID))
	return e.writePayload(tag)
}

func tagIDFor(tag Tag) TagID {
	switch tag.(type) {
	case Byte:
		return TagByte
	case Short:
		return TagShort
	case Int:
		return TagInt
	case Long:
		return TagLong
	case Float:
		return TagFloat
	case Double:
		return TagDouble
	case ByteArray:
		return TagByteArray
	case String:
		return TagString
	case List:
		return TagList
	case Compound:
		return TagCompound
	case IntArray:
		return TagIntArray
	case LongArray:
		return TagLongArray
	}
	return TagEnd
}

func (e *encoder) writePayload(tag Tag) error {
	switch payload := tag.(type) {
	case Byte:
		e.writeInt8(int8(payload))
	case Short:
		e.writeInt16(int16(payload))
	case Int:
		e.writeInt32(int32(payload))
	case Long:
		e.writeInt64(int64(payload))
	case Float:
		e.writeFloat32(float32(payload))
	case Double:
		e.writeFloat64(float64(payload))
	case ByteArray:
		e.writeInt32(int32(len(payload)))
		e.buf = append(e.buf, payload...)
	case String:
		return e.writeString(string(payload))
	case List:
		return e.writeList(payload)
	case Compound:
		return e.writeCompound(payload)
	case IntArray:
		e.writeInt32(int32(len(payload)))
		for _, value := range payload {
			e.writeInt32(value)
		}
	case LongArray:
		e.writeInt32(int32(len(payload)))
		for _, value := range payload {
			e.writeInt64(value)
		}
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedTag, tag)
	}
	return nil
}

func (e *encoder) writeUint8(value uint8) { e.buf = append(e.buf, value) }
func (e *encoder) writeInt8(value int8)   { e.buf = append(e.buf, byte(value)) }

func (e *encoder) writeUint16(value uint16) {
	var encoded [2]byte
	binary.BigEndian.PutUint16(encoded[:], value)
	e.buf = append(e.buf, encoded[:]...)
}
func (e *encoder) writeInt16(value int16) { e.writeUint16(uint16(value)) }

func (e *encoder) writeUint32(value uint32) {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	e.buf = append(e.buf, encoded[:]...)
}
func (e *encoder) writeInt32(value int32) { e.writeUint32(uint32(value)) }

func (e *encoder) writeUint64(value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	e.buf = append(e.buf, encoded[:]...)
}
func (e *encoder) writeInt64(value int64) { e.writeUint64(uint64(value)) }

func (e *encoder) writeFloat32(value float32) { e.writeUint32(math.Float32bits(value)) }
func (e *encoder) writeFloat64(value float64) { e.writeUint64(math.Float64bits(value)) }

func (e *encoder) writeString(value string) error {
	if len(value) > math.MaxUint16 {
		return ErrStringTooLong
	}
	e.writeUint16(uint16(len(value)))
	e.buf = append(e.buf, value...)
	return nil
}

func (e *encoder) writeList(nbtList List) error {
	e.writeUint8(uint8(nbtList.ElementType))
	e.writeInt32(int32(len(nbtList.Items)))
	for _, item := range nbtList.Items {
		if err := e.writePayload(item); err != nil {
			return err
		}
	}
	return nil
}

func (e *encoder) writeCompound(entries Compound) error {
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entry := entries[key]
		tagID := tagIDFor(entry)
		if tagID == TagEnd {
			return fmt.Errorf("%w: compound entry %q is %T", ErrUnsupportedTag, key, entry)
		}
		e.writeUint8(uint8(tagID))
		if err := e.writeString(key); err != nil {
			return err
		}
		if err := e.writePayload(entry); err != nil {
			return err
		}
	}
	e.writeUint8(uint8(TagEnd))
	return nil
}
