package codec

// Position is a 1.14+ packed block coordinate. The wire format encodes
// X and Z as signed 26-bit and Y as signed 12-bit, all packed into a
// single big-endian uint64 (X in the high bits, then Z, then Y).
type Position struct {
	X, Y, Z int32
}

func unpackPosition(packed uint64) Position {
	return Position{
		X: int32(int64(packed) >> 38),
		Y: int32(int64(packed) << 52 >> 52),
		Z: int32(int64(packed) << 26 >> 38),
	}
}

func packPosition(blockPos Position) uint64 {
	return (uint64(blockPos.X)&0x3FFFFFF)<<38 |
		(uint64(blockPos.Z)&0x3FFFFFF)<<12 |
		(uint64(blockPos.Y) & 0xFFF)
}

func (r *Reader) Position() (Position, error) {
	packed, err := r.Uint64()
	if err != nil {
		return Position{}, err
	}
	return unpackPosition(packed), nil
}

func (w *Writer) Position(blockPos Position) {
	w.Uint64(packPosition(blockPos))
}

// UUID is the 128-bit identifier the protocol carries as two
// big-endian int64s (which is byte-equivalent to a raw 16-byte big-
// endian value).
type UUID [16]byte

func (r *Reader) UUID() (UUID, error) {
	var raw UUID
	if r.Remaining() < 16 {
		return raw, ErrShortBuffer
	}
	copy(raw[:], r.buf[r.offset:r.offset+16])
	r.offset += 16
	return raw, nil
}

func (w *Writer) UUID(value UUID) {
	w.buf = append(w.buf, value[:]...)
}

// Angle is the single-byte rotation type used by entity packets.
// One unit equals 1/256 of a full turn.
type Angle uint8

func (r *Reader) Angle() (Angle, error) {
	raw, err := r.Uint8()
	return Angle(raw), err
}

func (w *Writer) Angle(value Angle) {
	w.buf = append(w.buf, byte(value))
}

// ByteArray reads a VarInt-prefixed byte slice up to maxBytes long.
// The returned slice aliases the Reader's storage (zero-copy); callers
// must copy if they intend to keep it past the next read.
func (r *Reader) ByteArray(maxBytes int) ([]byte, error) {
	length, err := r.VarInt()
	if err != nil {
		return nil, err
	}
	if length < 0 {
		return nil, ErrNegativeLength
	}
	if int(length) > maxBytes {
		return nil, ErrTooLarge
	}
	if r.Remaining() < int(length) {
		return nil, ErrShortBuffer
	}
	slice := r.buf[r.offset : r.offset+int(length)]
	r.offset += int(length)
	return slice, nil
}

func (w *Writer) ByteArray(value []byte) {
	w.VarInt(int32(len(value)))
	w.buf = append(w.buf, value...)
}
