// Package nbt implements Mojang's Named Binary Tag binary format used
// for both on-disk Anvil data and the in-protocol payloads that 1.20.2+
// introduced (anonymous root compound).
package nbt

// TagID is the wire-format type identifier of an NBT tag.
type TagID byte

const (
	TagEnd TagID = iota
	TagByte
	TagShort
	TagInt
	TagLong
	TagFloat
	TagDouble
	TagByteArray
	TagString
	TagList
	TagCompound
	TagIntArray
	TagLongArray
)

func (id TagID) String() string {
	switch id {
	case TagEnd:
		return "End"
	case TagByte:
		return "Byte"
	case TagShort:
		return "Short"
	case TagInt:
		return "Int"
	case TagLong:
		return "Long"
	case TagFloat:
		return "Float"
	case TagDouble:
		return "Double"
	case TagByteArray:
		return "ByteArray"
	case TagString:
		return "String"
	case TagList:
		return "List"
	case TagCompound:
		return "Compound"
	case TagIntArray:
		return "IntArray"
	case TagLongArray:
		return "LongArray"
	}
	return "Unknown"
}

// Tag is the marker for any NBT value. Concrete types are Byte, Short,
// Int, Long, Float, Double, ByteArray, String, List, Compound,
// IntArray and LongArray.
type Tag any

type (
	Byte   int8
	Short  int16
	Int    int32
	Long   int64
	Float  float32
	Double float64

	ByteArray []byte
	String    string
	IntArray  []int32
	LongArray []int64
)

// List is a homogeneous NBT list. ElementType is preserved even when
// Items is empty because the wire format always carries the type byte.
type List struct {
	ElementType TagID
	Items       []Tag
}

// Compound is an unordered map of named NBT tags. Encoders that need a
// deterministic byte sequence must sort keys themselves before writing.
type Compound map[string]Tag
