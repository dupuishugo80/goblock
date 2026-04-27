package nbt

import (
	"reflect"
	"testing"
)

type marshalSimple struct {
	Name  string `nbt:"name"`
	Age   int32  `nbt:"age"`
	Alive bool   `nbt:"alive"`
}

func TestMarshalUnmarshal_SimpleStruct(t *testing.T) {
	original := marshalSimple{Name: "Steve", Age: 18, Alive: true}
	encoded, err := Marshal(original)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var roundTripped marshalSimple
	if err := Unmarshal(encoded, &roundTripped); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if roundTripped != original {
		t.Errorf("got %+v, want %+v", roundTripped, original)
	}
}

type marshalNested struct {
	Outer string        `nbt:"outer"`
	Inner marshalSimple `nbt:"inner"`
	Items []int32       `nbt:"items"`
	Tags  []string      `nbt:"tags"`
}

func TestMarshalUnmarshal_Nested(t *testing.T) {
	original := marshalNested{
		Outer: "wrapper",
		Inner: marshalSimple{Name: "inner", Age: 1, Alive: false},
		Items: []int32{1, 2, 3},
		Tags:  []string{"a", "b"},
	}
	encoded, err := Marshal(original)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var roundTripped marshalNested
	if err := Unmarshal(encoded, &roundTripped); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !reflect.DeepEqual(roundTripped, original) {
		t.Errorf("got %+v\nwant %+v", roundTripped, original)
	}
}

func TestMarshal_OmitEmpty(t *testing.T) {
	type withOmit struct {
		Required string `nbt:"required"`
		Optional string `nbt:"optional,omitempty"`
	}
	encoded, err := Marshal(withOmit{Required: "x"})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	decoded, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	compound, ok := decoded.(Compound)
	if !ok {
		t.Fatalf("decoded type = %T", decoded)
	}
	if _, present := compound["optional"]; present {
		t.Errorf("optional field should be omitted, got %v", compound)
	}
	if compound["required"] != String("x") {
		t.Errorf("required = %v", compound["required"])
	}
}

func TestUnmarshal_MissingFieldsLeaveZero(t *testing.T) {
	encoded, err := Encode(Compound{"name": String("Steve")})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var got marshalSimple
	if err := Unmarshal(encoded, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.Name != "Steve" {
		t.Errorf("Name = %q", got.Name)
	}
	if got.Age != 0 || got.Alive {
		t.Errorf("missing fields should be zero, got %+v", got)
	}
}

func TestMarshalUnmarshal_Map(t *testing.T) {
	original := map[string]any{
		"x":    Int(42),
		"name": String("hello"),
	}
	encoded, err := Marshal(original)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	roundTripped := map[string]Tag{}
	if err := Unmarshal(encoded, &roundTripped); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if roundTripped["x"] != Int(42) {
		t.Errorf("x = %v", roundTripped["x"])
	}
	if roundTripped["name"] != String("hello") {
		t.Errorf("name = %v", roundTripped["name"])
	}
}

func TestMarshal_BoolToByte(t *testing.T) {
	encoded, err := Marshal(struct {
		Active bool `nbt:"active"`
	}{Active: true})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	decoded, _, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	compound := decoded.(Compound)
	if compound["active"] != Byte(1) {
		t.Errorf("active = %v, want Byte(1)", compound["active"])
	}
}
