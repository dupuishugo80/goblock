package nbt

import (
	"errors"
	"reflect"
	"testing"
)

func TestDecode_Byte(t *testing.T) {
	encoded := []byte{byte(TagByte), 0x2A}
	got, consumed, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != Byte(42) {
		t.Errorf("value = %v, want Byte(42)", got)
	}
	if consumed != len(encoded) {
		t.Errorf("consumed = %d, want %d", consumed, len(encoded))
	}
}

func TestDecode_Short(t *testing.T) {
	encoded := []byte{byte(TagShort), 0x7F, 0xFF}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != Short(32767) {
		t.Errorf("value = %v, want Short(32767)", got)
	}
}

func TestDecode_Int(t *testing.T) {
	encoded := []byte{byte(TagInt), 0x7F, 0xFF, 0xFF, 0xFF}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != Int(2147483647) {
		t.Errorf("value = %v, want Int(MaxInt32)", got)
	}
}

func TestDecode_Long(t *testing.T) {
	encoded := []byte{byte(TagLong), 0x7F, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != Long(9223372036854775807) {
		t.Errorf("value = %v, want Long(MaxInt64)", got)
	}
}

func TestDecode_Float(t *testing.T) {
	encoded := []byte{byte(TagFloat), 0x40, 0x49, 0x0F, 0xDB}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	gotFloat, ok := got.(Float)
	if !ok {
		t.Fatalf("type = %T, want Float", got)
	}
	if gotFloat <= 3.14159 || gotFloat >= 3.14160 {
		t.Errorf("value = %v, want approximately Pi", gotFloat)
	}
}

func TestDecode_Double(t *testing.T) {
	encoded := []byte{byte(TagDouble), 0x40, 0x09, 0x21, 0xFB, 0x54, 0x44, 0x2D, 0x18}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	gotDouble, ok := got.(Double)
	if !ok {
		t.Fatalf("type = %T, want Double", got)
	}
	if gotDouble <= 3.141592 || gotDouble >= 3.141593 {
		t.Errorf("value = %v, want approximately Pi", gotDouble)
	}
}

func TestDecode_String(t *testing.T) {
	encoded := []byte{byte(TagString), 0x00, 0x05, 'h', 'e', 'l', 'l', 'o'}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != String("hello") {
		t.Errorf("value = %q, want %q", got, "hello")
	}
}

func TestDecode_StringEmpty(t *testing.T) {
	encoded := []byte{byte(TagString), 0x00, 0x00}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != String("") {
		t.Errorf("value = %q, want empty", got)
	}
}

func TestDecode_ByteArray(t *testing.T) {
	encoded := []byte{byte(TagByteArray), 0x00, 0x00, 0x00, 0x03, 0xAA, 0xBB, 0xCC}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := ByteArray{0xAA, 0xBB, 0xCC}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %v, want %v", got, want)
	}
}

func TestDecode_IntArray(t *testing.T) {
	encoded := []byte{
		byte(TagIntArray),
		0x00, 0x00, 0x00, 0x02,
		0x00, 0x00, 0x00, 0x01,
		0xFF, 0xFF, 0xFF, 0xFE,
	}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := IntArray{1, -2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %v, want %v", got, want)
	}
}

func TestDecode_LongArray(t *testing.T) {
	encoded := []byte{
		byte(TagLongArray),
		0x00, 0x00, 0x00, 0x02,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07,
		0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF,
	}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := LongArray{7, -1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %v, want %v", got, want)
	}
}

func TestDecode_ListOfInt(t *testing.T) {
	encoded := []byte{
		byte(TagList),
		byte(TagInt),
		0x00, 0x00, 0x00, 0x03,
		0x00, 0x00, 0x00, 0x01,
		0x00, 0x00, 0x00, 0x02,
		0x00, 0x00, 0x00, 0x03,
	}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := List{ElementType: TagInt, Items: []Tag{Int(1), Int(2), Int(3)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %v, want %v", got, want)
	}
}

func TestDecode_ListEmpty(t *testing.T) {
	encoded := []byte{byte(TagList), byte(TagEnd), 0x00, 0x00, 0x00, 0x00}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	gotList, ok := got.(List)
	if !ok {
		t.Fatalf("type = %T, want List", got)
	}
	if gotList.ElementType != TagEnd || len(gotList.Items) != 0 {
		t.Errorf("value = %+v, want empty list with TagEnd type", gotList)
	}
}

func TestDecode_CompoundFlat(t *testing.T) {
	encoded := []byte{
		byte(TagCompound),
		byte(TagByte), 0x00, 0x04, 'N', 'a', 'm', 'e', 0x2A,
		byte(TagEnd),
	}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := Compound{"Name": Byte(42)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %v, want %v", got, want)
	}
}

func TestDecode_CompoundNested(t *testing.T) {
	encoded := []byte{
		byte(TagCompound),
		byte(TagShort), 0x00, 0x09, 's', 'h', 'o', 'r', 't', 'T', 'e', 's', 't', 0x7F, 0xFF,
		byte(TagString), 0x00, 0x0A, 's', 't', 'r', 'i', 'n', 'g', 'T', 'e', 's', 't', 0x00, 0x05, 'H', 'E', 'L', 'L', 'O',
		byte(TagCompound), 0x00, 0x06, 'n', 'e', 's', 't', 'e', 'd',
		byte(TagInt), 0x00, 0x05, 'i', 'n', 'n', 'e', 'r', 0x00, 0x00, 0x00, 0x07,
		byte(TagEnd),
		byte(TagList), 0x00, 0x08, 'l', 'i', 's', 't', 'T', 'e', 's', 't',
		byte(TagLong),
		0x00, 0x00, 0x00, 0x02,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x0B,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x0C,
		byte(TagEnd),
	}
	got, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := Compound{
		"shortTest":  Short(32767),
		"stringTest": String("HELLO"),
		"nested":     Compound{"inner": Int(7)},
		"listTest":   List{ElementType: TagLong, Items: []Tag{Long(11), Long(12)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value = %#v\nwant   %#v", got, want)
	}
}

func TestDecodeNamed_AnvilRoot(t *testing.T) {
	encoded := []byte{
		byte(TagCompound),
		0x00, 0x05, 'L', 'e', 'v', 'e', 'l',
		byte(TagEnd),
	}
	tag, name, _, err := DecodeNamed(encoded)
	if err != nil {
		t.Fatalf("DecodeNamed: %v", err)
	}
	if name != "Level" {
		t.Errorf("name = %q, want %q", name, "Level")
	}
	if !reflect.DeepEqual(tag, Compound{}) {
		t.Errorf("tag = %v, want empty Compound", tag)
	}
}

func TestDecode_TruncatedShort(t *testing.T) {
	encoded := []byte{byte(TagShort), 0x7F}
	_, _, err := Decode(encoded)
	if !errors.Is(err, ErrShortBuffer) {
		t.Errorf("err = %v, want ErrShortBuffer", err)
	}
}

func TestDecode_UnexpectedEndAtRoot(t *testing.T) {
	encoded := []byte{byte(TagEnd)}
	_, _, err := Decode(encoded)
	if !errors.Is(err, ErrUnexpectedEnd) {
		t.Errorf("err = %v, want ErrUnexpectedEnd", err)
	}
}

func TestDecode_UnknownTag(t *testing.T) {
	encoded := []byte{0xFF, 0x00}
	_, _, err := Decode(encoded)
	if !errors.Is(err, ErrUnknownTag) {
		t.Errorf("err = %v, want ErrUnknownTag", err)
	}
}

func TestDecode_NegativeLengthByteArray(t *testing.T) {
	encoded := []byte{byte(TagByteArray), 0xFF, 0xFF, 0xFF, 0xFF}
	_, _, err := Decode(encoded)
	if !errors.Is(err, ErrNegativeLength) {
		t.Errorf("err = %v, want ErrNegativeLength", err)
	}
}
