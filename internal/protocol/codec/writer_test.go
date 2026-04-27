package codec

import (
	"bytes"
	"math"
	"testing"
)

func TestWriter_VarInt(t *testing.T) {
	cases := []struct {
		name    string
		value   int32
		encoded []byte
	}{
		{"zero", 0, []byte{0x00}},
		{"one", 1, []byte{0x01}},
		{"127", 127, []byte{0x7F}},
		{"128", 128, []byte{0x80, 0x01}},
		{"255", 255, []byte{0xFF, 0x01}},
		{"25565", 25565, []byte{0xDD, 0xC7, 0x01}},
		{"2097151", 2097151, []byte{0xFF, 0xFF, 0x7F}},
		{"max int32", 2147483647, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x07}},
		{"-1", -1, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F}},
		{"min int32", -2147483648, []byte{0x80, 0x80, 0x80, 0x80, 0x08}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			writer := NewWriter()
			writer.VarInt(testCase.value)
			if !bytes.Equal(writer.Bytes(), testCase.encoded) {
				t.Errorf("VarInt(%d) = %#x, want %#x", testCase.value, writer.Bytes(), testCase.encoded)
			}
		})
	}
}

func TestWriter_VarLong(t *testing.T) {
	cases := []struct {
		name    string
		value   int64
		encoded []byte
	}{
		{"zero", 0, []byte{0x00}},
		{"127", 127, []byte{0x7F}},
		{"max int64", 9223372036854775807, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F}},
		{"-1", -1, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01}},
		{"min int64", -9223372036854775808, []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			writer := NewWriter()
			writer.VarLong(testCase.value)
			if !bytes.Equal(writer.Bytes(), testCase.encoded) {
				t.Errorf("VarLong(%d) = %#x, want %#x", testCase.value, writer.Bytes(), testCase.encoded)
			}
		})
	}
}

func TestWriter_String(t *testing.T) {
	writer := NewWriter()
	writer.String("hello")
	expected := append([]byte{0x05}, []byte("hello")...)
	if !bytes.Equal(writer.Bytes(), expected) {
		t.Errorf("String = %#x, want %#x", writer.Bytes(), expected)
	}
}

func TestWriter_PrimitivesRoundTrip(t *testing.T) {
	writer := NewWriter()
	writer.Bool(true)
	writer.Int8(-42)
	writer.Uint8(200)
	writer.Int16(-12345)
	writer.Uint16(54321)
	writer.Int32(-1_000_000)
	writer.Uint32(4_000_000_000)
	writer.Int64(-9_000_000_000)
	writer.Uint64(18_000_000_000_000_000_000)
	writer.Float32(math.Pi)
	writer.Float64(math.E)

	reader := NewReader(writer.Bytes())
	gotBool, err := reader.Bool()
	if err != nil || gotBool != true {
		t.Fatalf("Bool round-trip: %v %v", gotBool, err)
	}
	gotInt8, err := reader.Int8()
	if err != nil || gotInt8 != -42 {
		t.Fatalf("Int8 round-trip: %v %v", gotInt8, err)
	}
	gotUint8, err := reader.Uint8()
	if err != nil || gotUint8 != 200 {
		t.Fatalf("Uint8 round-trip: %v %v", gotUint8, err)
	}
	gotInt16, err := reader.Int16()
	if err != nil || gotInt16 != -12345 {
		t.Fatalf("Int16 round-trip: %v %v", gotInt16, err)
	}
	gotUint16, err := reader.Uint16()
	if err != nil || gotUint16 != 54321 {
		t.Fatalf("Uint16 round-trip: %v %v", gotUint16, err)
	}
	gotInt32, err := reader.Int32()
	if err != nil || gotInt32 != -1_000_000 {
		t.Fatalf("Int32 round-trip: %v %v", gotInt32, err)
	}
	gotUint32, err := reader.Uint32()
	if err != nil || gotUint32 != 4_000_000_000 {
		t.Fatalf("Uint32 round-trip: %v %v", gotUint32, err)
	}
	gotInt64, err := reader.Int64()
	if err != nil || gotInt64 != -9_000_000_000 {
		t.Fatalf("Int64 round-trip: %v %v", gotInt64, err)
	}
	gotUint64, err := reader.Uint64()
	if err != nil || gotUint64 != 18_000_000_000_000_000_000 {
		t.Fatalf("Uint64 round-trip: %v %v", gotUint64, err)
	}
	gotFloat32, err := reader.Float32()
	if err != nil || gotFloat32 != math.Pi {
		t.Fatalf("Float32 round-trip: %v %v", gotFloat32, err)
	}
	gotFloat64, err := reader.Float64()
	if err != nil || gotFloat64 != math.E {
		t.Fatalf("Float64 round-trip: %v %v", gotFloat64, err)
	}
}

func TestPosition_RoundTrip(t *testing.T) {
	cases := []struct {
		name string
		pos  Position
	}{
		{"origin", Position{}},
		{"all_ones", Position{X: -1, Y: -1, Z: -1}},
		{"asymmetric", Position{X: 1, Y: 2, Z: 3}},
		{"max_x", Position{X: (1 << 25) - 1, Y: 0, Z: 0}},
		{"min_x", Position{X: -(1 << 25), Y: 0, Z: 0}},
		{"max_y", Position{X: 0, Y: (1 << 11) - 1, Z: 0}},
		{"min_y", Position{X: 0, Y: -(1 << 11), Z: 0}},
		{"min_z", Position{X: 0, Y: 0, Z: -(1 << 25)}},
		{"realistic_overworld", Position{X: 18357644, Y: 64, Z: -20882616}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			writer := NewWriter()
			writer.Position(testCase.pos)
			got, err := NewReader(writer.Bytes()).Position()
			if err != nil {
				t.Fatalf("Position decode: %v", err)
			}
			if got != testCase.pos {
				t.Errorf("Position round-trip: got %+v, want %+v", got, testCase.pos)
			}
		})
	}
}

func TestUUID_RoundTrip(t *testing.T) {
	original := UUID{0x01, 0x23, 0x45, 0x67, 0x89, 0xAB, 0xCD, 0xEF, 0xFE, 0xDC, 0xBA, 0x98, 0x76, 0x54, 0x32, 0x10}
	writer := NewWriter()
	writer.UUID(original)
	got, err := NewReader(writer.Bytes()).UUID()
	if err != nil {
		t.Fatalf("UUID: %v", err)
	}
	if got != original {
		t.Errorf("UUID round-trip: got %#x, want %#x", got, original)
	}
}

func TestVarInt_RoundTrip(t *testing.T) {
	values := []int32{0, 1, -1, 127, -128, 1 << 14, -(1 << 14), math.MaxInt32, math.MinInt32}
	for _, value := range values {
		writer := NewWriter()
		writer.VarInt(value)
		reader := NewReader(writer.Bytes())
		got, err := reader.VarInt()
		if err != nil {
			t.Fatalf("VarInt(%d) decode: %v", value, err)
		}
		if got != value {
			t.Errorf("VarInt round-trip: got %d, want %d", got, value)
		}
	}
}
