package codec

import (
	"encoding/binary"
	"math"
	"unicode/utf8"
)

// Reader decodes wire-format primitives from a backing []byte slice.
// All read methods advance an internal offset; Bytes returns the
// remaining unread slice without copying.
type Reader struct {
	buf    []byte
	offset int
}

func NewReader(source []byte) *Reader {
	return &Reader{buf: source}
}

// Remaining returns the number of bytes left to read.
func (r *Reader) Remaining() int {
	return len(r.buf) - r.offset
}

// Bytes returns the unread portion of the buffer (zero-copy). The
// returned slice aliases the Reader's storage and is valid until the
// next read call mutates the offset.
func (r *Reader) Bytes() []byte {
	return r.buf[r.offset:]
}

// Skip advances the read offset by n bytes. Returns ErrShortBuffer if
// fewer than n bytes are available. Used after consuming data via a
// foreign decoder (e.g. nbt.Decode on r.Bytes()) to keep the reader
// position consistent for subsequent typed reads.
func (r *Reader) Skip(n int) error {
	if n < 0 || r.Remaining() < n {
		return ErrShortBuffer
	}
	r.offset += n
	return nil
}

// VarInt decodes a Minecraft VarInt (max 5 bytes, LEB128 with
// continuation bit).
func (r *Reader) VarInt() (int32, error) {
	var accumulator uint32
	var bitPosition uint
	for range 5 {
		if r.offset >= len(r.buf) {
			return 0, ErrShortBuffer
		}
		currentByte := r.buf[r.offset]
		r.offset++
		accumulator |= uint32(currentByte&0x7F) << bitPosition
		if currentByte&0x80 == 0 {
			return int32(accumulator), nil
		}
		bitPosition += 7
	}
	return 0, ErrVarIntTooLong
}

// VarLong decodes a Minecraft VarLong (max 10 bytes).
func (r *Reader) VarLong() (int64, error) {
	var accumulator uint64
	var bitPosition uint
	for range 10 {
		if r.offset >= len(r.buf) {
			return 0, ErrShortBuffer
		}
		currentByte := r.buf[r.offset]
		r.offset++
		accumulator |= uint64(currentByte&0x7F) << bitPosition
		if currentByte&0x80 == 0 {
			return int64(accumulator), nil
		}
		bitPosition += 7
	}
	return 0, ErrVarLongTooLong
}

func (r *Reader) Bool() (bool, error) {
	if r.Remaining() < 1 {
		return false, ErrShortBuffer
	}
	value := r.buf[r.offset] != 0
	r.offset++
	return value, nil
}

func (r *Reader) Int8() (int8, error) {
	if r.Remaining() < 1 {
		return 0, ErrShortBuffer
	}
	value := int8(r.buf[r.offset])
	r.offset++
	return value, nil
}

func (r *Reader) Uint8() (uint8, error) {
	if r.Remaining() < 1 {
		return 0, ErrShortBuffer
	}
	value := r.buf[r.offset]
	r.offset++
	return value, nil
}

func (r *Reader) Int16() (int16, error) {
	if r.Remaining() < 2 {
		return 0, ErrShortBuffer
	}
	value := int16(binary.BigEndian.Uint16(r.buf[r.offset:]))
	r.offset += 2
	return value, nil
}

func (r *Reader) Uint16() (uint16, error) {
	if r.Remaining() < 2 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint16(r.buf[r.offset:])
	r.offset += 2
	return value, nil
}

func (r *Reader) Int32() (int32, error) {
	if r.Remaining() < 4 {
		return 0, ErrShortBuffer
	}
	value := int32(binary.BigEndian.Uint32(r.buf[r.offset:]))
	r.offset += 4
	return value, nil
}

func (r *Reader) Uint32() (uint32, error) {
	if r.Remaining() < 4 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint32(r.buf[r.offset:])
	r.offset += 4
	return value, nil
}

func (r *Reader) Int64() (int64, error) {
	if r.Remaining() < 8 {
		return 0, ErrShortBuffer
	}
	value := int64(binary.BigEndian.Uint64(r.buf[r.offset:]))
	r.offset += 8
	return value, nil
}

func (r *Reader) Uint64() (uint64, error) {
	if r.Remaining() < 8 {
		return 0, ErrShortBuffer
	}
	value := binary.BigEndian.Uint64(r.buf[r.offset:])
	r.offset += 8
	return value, nil
}

func (r *Reader) Float32() (float32, error) {
	bits, err := r.Uint32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(bits), nil
}

func (r *Reader) Float64() (float64, error) {
	bits, err := r.Uint64()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(bits), nil
}

// String decodes a VarInt-prefixed UTF-8 string. maxRunes caps the
// number of Unicode code points (matches Mojang's per-string limit).
// The byte budget is bounded at 4*maxRunes which is the worst-case
// UTF-8 expansion.
func (r *Reader) String(maxRunes int) (string, error) {
	byteLength, err := r.VarInt()
	if err != nil {
		return "", err
	}
	if byteLength < 0 {
		return "", ErrNegativeLength
	}
	if int(byteLength) > 4*maxRunes {
		return "", ErrStringTooLong
	}
	if r.Remaining() < int(byteLength) {
		return "", ErrShortBuffer
	}
	rawBytes := r.buf[r.offset : r.offset+int(byteLength)]
	r.offset += int(byteLength)
	if !utf8.Valid(rawBytes) {
		return "", ErrInvalidUTF8
	}
	decoded := string(rawBytes)
	if utf8.RuneCountInString(decoded) > maxRunes {
		return "", ErrStringTooLong
	}
	return decoded, nil
}
