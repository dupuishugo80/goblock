package nbt

import (
	"reflect"
	"testing"
)

func TestEncode_RoundTrip(t *testing.T) {
	cases := []struct {
		name string
		tag  Tag
	}{
		{"Byte", Byte(42)},
		{"ByteNeg", Byte(-1)},
		{"Short", Short(-1234)},
		{"Int", Int(1 << 30)},
		{"Long", Long(-1 << 40)},
		{"Float", Float(3.14)},
		{"Double", Double(2.718281828459045)},
		{"String", String("hello world")},
		{"StringEmpty", String("")},
		{"ByteArray", ByteArray{0x01, 0x02, 0x03}},
		{"IntArray", IntArray{-1, 0, 1, 1 << 30}},
		{"LongArray", LongArray{-1, 0, 9223372036854775807}},
		{"ListOfInt", List{ElementType: TagInt, Items: []Tag{Int(1), Int(2), Int(3)}}},
		{"ListEmpty", List{ElementType: TagEnd, Items: nil}},
		{"CompoundFlat", Compound{"a": Byte(1), "b": String("x"), "c": Int(7)}},
		{"CompoundNested", Compound{
			"outer": Compound{
				"inner": List{ElementType: TagLong, Items: []Tag{Long(1), Long(2)}},
			},
			"leaf": String("end"),
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			encoded, err := Encode(testCase.tag)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, _, err := Decode(encoded)
			if err != nil {
				t.Fatalf("Decode: %v\nencoded=%#x", err, encoded)
			}
			if !reflect.DeepEqual(decoded, testCase.tag) {
				t.Errorf("round-trip mismatch:\n  in:  %#v\n  out: %#v\n  bytes=%#x", testCase.tag, decoded, encoded)
			}
		})
	}
}

func TestEncodeNamed_RoundTrip(t *testing.T) {
	encoded, err := EncodeNamed("Level", Compound{"x": Int(42)})
	if err != nil {
		t.Fatalf("EncodeNamed: %v", err)
	}
	tag, name, _, err := DecodeNamed(encoded)
	if err != nil {
		t.Fatalf("DecodeNamed: %v", err)
	}
	if name != "Level" {
		t.Errorf("name = %q, want %q", name, "Level")
	}
	if !reflect.DeepEqual(tag, Compound{"x": Int(42)}) {
		t.Errorf("tag = %#v", tag)
	}
}

func TestEncode_CompoundKeysSorted(t *testing.T) {
	encoded, err := Encode(Compound{"zeta": Byte(1), "alpha": Byte(2), "mu": Byte(3)})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	expected := []byte{
		0x0A,
		0x01, 0x00, 0x05, 'a', 'l', 'p', 'h', 'a', 0x02,
		0x01, 0x00, 0x02, 'm', 'u', 0x03,
		0x01, 0x00, 0x04, 'z', 'e', 't', 'a', 0x01,
		0x00,
	}
	if !reflect.DeepEqual(encoded, expected) {
		t.Errorf("encoded = %#x\n want   %#x", encoded, expected)
	}
}

func TestEncode_UnsupportedType(t *testing.T) {
	type custom struct{ x int }
	_, err := Encode(custom{x: 1})
	if err == nil {
		t.Error("expected error for unsupported tag type")
	}
}
