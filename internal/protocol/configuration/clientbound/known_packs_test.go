package clientbound

import (
	"reflect"
	"testing"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

func TestSelectKnownPacksRoundTrip(t *testing.T) {
	original := SelectKnownPacks{
		Packs: []KnownPack{
			{Namespace: "minecraft", ID: "core", Version: "1.21"},
		},
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded SelectKnownPacks
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original.Packs, decoded.Packs) {
		t.Errorf("round-trip differ: want %#v got %#v", original.Packs, decoded.Packs)
	}
}

func TestSelectKnownPacksPacketID(t *testing.T) {
	got := (&SelectKnownPacks{}).PacketID()
	if got != 0x0E {
		t.Errorf("SelectKnownPacks: want 0x0E got 0x%02X", got)
	}
}
