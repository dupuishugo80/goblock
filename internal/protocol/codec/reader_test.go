package codec

import (
	"errors"
	"testing"
)

func TestReader_VarInt(t *testing.T) {
	cases := []struct {
		name     string
		encoded  []byte
		expected int32
	}{
		{"zero", []byte{0x00}, 0},
		{"one", []byte{0x01}, 1},
		{"two", []byte{0x02}, 2},
		{"127", []byte{0x7F}, 127},
		{"128", []byte{0x80, 0x01}, 128},
		{"255", []byte{0xFF, 0x01}, 255},
		{"25565", []byte{0xDD, 0xC7, 0x01}, 25565},
		{"2097151", []byte{0xFF, 0xFF, 0x7F}, 2097151},
		{"max int32", []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x07}, 2147483647},
		{"-1", []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F}, -1},
		{"min int32", []byte{0x80, 0x80, 0x80, 0x80, 0x08}, -2147483648},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			reader := NewReader(testCase.encoded)
			got, err := reader.VarInt()
			if err != nil {
				t.Fatalf("VarInt: %v", err)
			}
			if got != testCase.expected {
				t.Errorf("VarInt = %d, want %d", got, testCase.expected)
			}
			if reader.Remaining() != 0 {
				t.Errorf("Remaining = %d, want 0", reader.Remaining())
			}
		})
	}
}

func TestReader_VarInt_TooLong(t *testing.T) {
	overflow := []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x01}
	_, err := NewReader(overflow).VarInt()
	if !errors.Is(err, ErrVarIntTooLong) {
		t.Errorf("err = %v, want ErrVarIntTooLong", err)
	}
}

func TestReader_VarInt_ShortBuffer(t *testing.T) {
	truncated := []byte{0x80, 0x80}
	_, err := NewReader(truncated).VarInt()
	if !errors.Is(err, ErrShortBuffer) {
		t.Errorf("err = %v, want ErrShortBuffer", err)
	}
}

func TestReader_VarLong(t *testing.T) {
	cases := []struct {
		name     string
		encoded  []byte
		expected int64
	}{
		{"zero", []byte{0x00}, 0},
		{"one", []byte{0x01}, 1},
		{"127", []byte{0x7F}, 127},
		{"128", []byte{0x80, 0x01}, 128},
		{"max int64", []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F}, 9223372036854775807},
		{"-1", []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01}, -1},
		{"min int64", []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01}, -9223372036854775808},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := NewReader(testCase.encoded).VarLong()
			if err != nil {
				t.Fatalf("VarLong: %v", err)
			}
			if got != testCase.expected {
				t.Errorf("VarLong = %d, want %d", got, testCase.expected)
			}
		})
	}
}

func TestReader_String(t *testing.T) {
	encoded := append([]byte{0x05}, []byte("hello")...)
	got, err := NewReader(encoded).String(32)
	if err != nil {
		t.Fatalf("String: %v", err)
	}
	if got != "hello" {
		t.Errorf("String = %q, want %q", got, "hello")
	}
}

func TestReader_String_TooLong(t *testing.T) {
	encoded := append([]byte{0x05}, []byte("hello")...)
	_, err := NewReader(encoded).String(2)
	if !errors.Is(err, ErrStringTooLong) {
		t.Errorf("err = %v, want ErrStringTooLong", err)
	}
}

func TestReader_String_InvalidUTF8(t *testing.T) {
	encoded := []byte{0x02, 0xFF, 0xFE}
	_, err := NewReader(encoded).String(32)
	if !errors.Is(err, ErrInvalidUTF8) {
		t.Errorf("err = %v, want ErrInvalidUTF8", err)
	}
}

func TestReader_Primitives(t *testing.T) {
	encoded := []byte{
		0x01,       // bool true
		0xFF,       // int8 -1
		0x7F,       // uint8 127
		0x12, 0x34, // int16 0x1234
		0xAB, 0xCD, // uint16
		0x00, 0x00, 0x00, 0x2A, // int32 42
		0xFF, 0xFF, 0xFF, 0xFF, // uint32 0xFFFFFFFF
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, // int64 7
	}
	reader := NewReader(encoded)

	gotBool, err := reader.Bool()
	if err != nil || !gotBool {
		t.Fatalf("Bool: got %v err %v", gotBool, err)
	}
	gotInt8, err := reader.Int8()
	if err != nil || gotInt8 != -1 {
		t.Fatalf("Int8: got %d err %v", gotInt8, err)
	}
	gotUint8, err := reader.Uint8()
	if err != nil || gotUint8 != 127 {
		t.Fatalf("Uint8: got %d err %v", gotUint8, err)
	}
	gotInt16, err := reader.Int16()
	if err != nil || gotInt16 != 0x1234 {
		t.Fatalf("Int16: got %d err %v", gotInt16, err)
	}
	gotUint16, err := reader.Uint16()
	if err != nil || gotUint16 != 0xABCD {
		t.Fatalf("Uint16: got %d err %v", gotUint16, err)
	}
	gotInt32, err := reader.Int32()
	if err != nil || gotInt32 != 42 {
		t.Fatalf("Int32: got %d err %v", gotInt32, err)
	}
	gotUint32, err := reader.Uint32()
	if err != nil || gotUint32 != 0xFFFFFFFF {
		t.Fatalf("Uint32: got %d err %v", gotUint32, err)
	}
	gotInt64, err := reader.Int64()
	if err != nil || gotInt64 != 7 {
		t.Fatalf("Int64: got %d err %v", gotInt64, err)
	}
	if reader.Remaining() != 0 {
		t.Errorf("Remaining = %d, want 0", reader.Remaining())
	}
}

func TestReader_Position_AllOnes(t *testing.T) {
	encoded := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	got, err := NewReader(encoded).Position()
	if err != nil {
		t.Fatalf("Position: %v", err)
	}
	expected := Position{X: -1, Y: -1, Z: -1}
	if got != expected {
		t.Errorf("Position = %+v, want %+v", got, expected)
	}
}

func TestReader_Position_Origin(t *testing.T) {
	encoded := []byte{0, 0, 0, 0, 0, 0, 0, 0}
	got, err := NewReader(encoded).Position()
	if err != nil {
		t.Fatalf("Position: %v", err)
	}
	if got != (Position{}) {
		t.Errorf("Position = %+v, want zero", got)
	}
}

func TestReader_ByteArray_AliasesBuffer(t *testing.T) {
	source := []byte{0x03, 0xAA, 0xBB, 0xCC, 0xDD}
	reader := NewReader(source)
	got, err := reader.ByteArray(64)
	if err != nil {
		t.Fatalf("ByteArray: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	source[1] = 0x99
	if got[0] != 0x99 {
		t.Errorf("ByteArray returned slice does not alias source: got %#x", got[0])
	}
}

func TestReader_ByteArray_TooLarge(t *testing.T) {
	encoded := []byte{0x10, 0x00, 0x00}
	_, err := NewReader(encoded).ByteArray(8)
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("err = %v, want ErrTooLarge", err)
	}
}
