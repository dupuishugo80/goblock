package serverbound

import (
	"reflect"
	"testing"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

func TestKnownPacksRoundTrip(t *testing.T) {
	original := SelectKnownPacks{
		Packs: []KnownPack{
			{Namespace: "minecraft", ID: "core", Version: "1.21"},
			{Namespace: "goblock", ID: "extras", Version: "0.1"},
		},
	}
	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded SelectKnownPacks
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(original.Packs, decoded.Packs) {
		t.Errorf("round-trip differ:\nwant %#v\ngot  %#v", original.Packs, decoded.Packs)
	}
}

func TestKnownPacksEmpty(t *testing.T) {
	original := SelectKnownPacks{Packs: nil}
	writer := codec.NewWriter()
	original.Encode(writer)
	if len(writer.Bytes()) != 1 || writer.Bytes()[0] != 0 {
		t.Errorf("empty SelectKnownPacks should encode to single zero byte, got %v", writer.Bytes())
	}
}

func TestKnownPacksPacketID(t *testing.T) {
	got := (&SelectKnownPacks{}).PacketID()
	if got != 0x07 {
		t.Errorf("SelectKnownPacks: want 0x07 got 0x%02X", got)
	}
}
