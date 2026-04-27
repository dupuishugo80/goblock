package clientbound

import (
	"reflect"
	"testing"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

func TestDisconnectRoundTrip(t *testing.T) {
	original := Disconnect{Reason: nbt.Compound{"text": nbt.String("Goodbye!")}}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded Disconnect
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original.Reason, decoded.Reason) {
		t.Errorf("round-trip differ:\nwant %#v\ngot  %#v", original.Reason, decoded.Reason)
	}
}

func TestRegistryDataRoundTrip(t *testing.T) {
	original := RegistryData{
		RegistryID: "minecraft:dimension_type",
		Entries: []RegistryEntry{
			{Key: "minecraft:overworld", Value: nbt.Compound{
				"min_y":         nbt.Int(-64),
				"height":        nbt.Int(384),
				"ambient_light": nbt.Float(0),
			}},
			{Key: "minecraft:overworld_caves", Value: nil},
		},
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded RegistryData
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.RegistryID != original.RegistryID {
		t.Errorf("registry id: want %q got %q", original.RegistryID, decoded.RegistryID)
	}
	if len(decoded.Entries) != len(original.Entries) {
		t.Fatalf("entry count: want %d got %d", len(original.Entries), len(decoded.Entries))
	}
	for index, entry := range decoded.Entries {
		if entry.Key != original.Entries[index].Key {
			t.Errorf("entry[%d].Key: want %q got %q", index, original.Entries[index].Key, entry.Key)
		}
		if !reflect.DeepEqual(entry.Value, original.Entries[index].Value) {
			t.Errorf("entry[%d].Value: want %#v got %#v", index, original.Entries[index].Value, entry.Value)
		}
	}
}

func TestRegistryDataEmptyEntries(t *testing.T) {
	original := RegistryData{RegistryID: "minecraft:wolf_variant", Entries: nil}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded RegistryData
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.RegistryID != "minecraft:wolf_variant" {
		t.Errorf("registry id: %q", decoded.RegistryID)
	}
	if len(decoded.Entries) != 0 {
		t.Errorf("entries: want empty got %d", len(decoded.Entries))
	}
}

func TestTagsRoundTrip(t *testing.T) {
	original := Tags{
		Registries: []TagRegistry{
			{
				RegistryID: "minecraft:block",
				Tags: []TagEntry{
					{Name: "minecraft:planks", Entries: []int32{1, 2, 3, 4, 5, 6}},
					{Name: "minecraft:wool", Entries: []int32{}},
				},
			},
			{
				RegistryID: "minecraft:fluid",
				Tags:       []TagEntry{{Name: "minecraft:water", Entries: []int32{0, 1}}},
			},
		},
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded Tags
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original.Registries, decoded.Registries) {
		t.Errorf("round-trip differ:\nwant %#v\ngot  %#v", original.Registries, decoded.Registries)
	}
}

func TestTagsEmpty(t *testing.T) {
	original := Tags{Registries: nil}
	writer := codec.NewWriter()
	original.Encode(writer)
	if len(writer.Bytes()) != 1 || writer.Bytes()[0] != 0 {
		t.Errorf("empty Tags should encode to single zero byte (count=0), got %v", writer.Bytes())
	}

	var decoded Tags
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(decoded.Registries) != 0 {
		t.Errorf("registries: want empty got %d", len(decoded.Registries))
	}
}

func TestPacketIDs(t *testing.T) {
	cases := []struct {
		name string
		id   int32
		got  int32
	}{
		{"Disconnect", 0x02, (&Disconnect{}).PacketID()},
		{"RegistryData", 0x07, (&RegistryData{}).PacketID()},
		{"Tags", 0x0D, (&Tags{}).PacketID()},
	}
	for _, testCase := range cases {
		if testCase.got != testCase.id {
			t.Errorf("%s: want 0x%02X got 0x%02X", testCase.name, testCase.id, testCase.got)
		}
	}
}
