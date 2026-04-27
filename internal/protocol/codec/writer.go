package codec

import (
	"encoding/binary"
	"math"
)

const defaultWriterCapacity = 256

// Writer appends wire-format primitives to a growing []byte buffer.
// Writes never fail (an in-memory append cannot error), so the methods
// have no error return — only the read side validates input shape.
type Writer struct {
	buf []byte
}

func NewWriter() *Writer {
	return &Writer{buf: make([]byte, 0, defaultWriterCapacity)}
}

func NewWriterSize(initialCapacity int) *Writer {
	return &Writer{buf: make([]byte, 0, initialCapacity)}
}

// Bytes returns the underlying slice (zero-copy). The slice is valid
// until the next mutating call on the Writer.
func (w *Writer) Bytes() []byte {
	return w.buf
}

func (w *Writer) Len() int {
	return len(w.buf)
}

// Reset truncates the buffer to length zero, keeping its capacity for
// reuse.
func (w *Writer) Reset() {
	w.buf = w.buf[:0]
}

func (w *Writer) VarInt(value int32) {
	unsignedValue := uint32(value)
	for {
		if unsignedValue&^uint32(0x7F) == 0 {
			w.buf = append(w.buf, byte(unsignedValue))
			return
		}
		w.buf = append(w.buf, byte((unsignedValue&0x7F)|0x80))
		unsignedValue >>= 7
	}
}

func (w *Writer) VarLong(value int64) {
	unsignedValue := uint64(value)
	for {
		if unsignedValue&^uint64(0x7F) == 0 {
			w.buf = append(w.buf, byte(unsignedValue))
			return
		}
		w.buf = append(w.buf, byte((unsignedValue&0x7F)|0x80))
		unsignedValue >>= 7
	}
}

func (w *Writer) Bool(value bool) {
	if value {
		w.buf = append(w.buf, 1)
	} else {
		w.buf = append(w.buf, 0)
	}
}

func (w *Writer) Int8(value int8)   { w.buf = append(w.buf, byte(value)) }
func (w *Writer) Uint8(value uint8) { w.buf = append(w.buf, value) }

func (w *Writer) Int16(value int16) {
	var encoded [2]byte
	binary.BigEndian.PutUint16(encoded[:], uint16(value))
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Uint16(value uint16) {
	var encoded [2]byte
	binary.BigEndian.PutUint16(encoded[:], value)
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Int32(value int32) {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], uint32(value))
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Uint32(value uint32) {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Int64(value int64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Uint64(value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	w.buf = append(w.buf, encoded[:]...)
}

func (w *Writer) Float32(value float32) { w.Uint32(math.Float32bits(value)) }
func (w *Writer) Float64(value float64) { w.Uint64(math.Float64bits(value)) }

func (w *Writer) String(value string) {
	w.VarInt(int32(len(value)))
	w.buf = append(w.buf, value...)
}

// AppendBytes writes raw bytes with no length prefix. Use for the
// "rest of buffer" idiom when the protocol implies length from the
// surrounding frame.
func (w *Writer) AppendBytes(value []byte) {
	w.buf = append(w.buf, value...)
}
