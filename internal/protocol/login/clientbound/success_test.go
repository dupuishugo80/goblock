package clientbound_test

import (
	"bytes"
	"testing"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/login/clientbound"
)

func TestSuccessRoundTripWithSignedProperty(t *testing.T) {
	signature := "signature-blob"
	original := clientbound.Success{
		UUID: codec.UUID{
			0xDE, 0xAD, 0xBE, 0xEF, 0xCA, 0xFE, 0xBA, 0xBE,
			0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0,
		},
		Username: "Notch",
		Properties: []clientbound.Property{
			{Name: "textures", Value: "base64-payload", Signature: &signature},
		},
		StrictErrorHandling: true,
	}

	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded clientbound.Success
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if !bytes.Equal(decoded.UUID[:], original.UUID[:]) {
		t.Errorf("uuid: got %x, want %x", decoded.UUID, original.UUID)
	}
	if decoded.Username != original.Username {
		t.Errorf("username: got %q, want %q", decoded.Username, original.Username)
	}
	if decoded.StrictErrorHandling != original.StrictErrorHandling {
		t.Errorf("strict: got %v, want %v", decoded.StrictErrorHandling, original.StrictErrorHandling)
	}
	if len(decoded.Properties) != 1 {
		t.Fatalf("properties count: got %d", len(decoded.Properties))
	}
	property := decoded.Properties[0]
	if property.Name != "textures" || property.Value != "base64-payload" {
		t.Errorf("property fields: %+v", property)
	}
	if property.Signature == nil || *property.Signature != signature {
		t.Errorf("signature: got %v", property.Signature)
	}
}

func TestSuccessRoundTripWithoutSignature(t *testing.T) {
	original := clientbound.Success{
		UUID:     codec.UUID{0x01},
		Username: "Steve",
		Properties: []clientbound.Property{
			{Name: "textures", Value: "x"},
			{Name: "cape", Value: "y"},
		},
	}

	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded clientbound.Success
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if len(decoded.Properties) != 2 {
		t.Fatalf("properties count: got %d", len(decoded.Properties))
	}
	for index, property := range decoded.Properties {
		if property.Signature != nil {
			t.Errorf("property %d signature unexpectedly set: %q", index, *property.Signature)
		}
	}
}

func TestSuccessRoundTripEmptyProperties(t *testing.T) {
	original := clientbound.Success{
		UUID:                codec.UUID{0xFF, 0xEE},
		Username:            "Alex",
		Properties:          nil,
		StrictErrorHandling: false,
	}

	writer := codec.NewWriter()
	original.Encode(writer)

	var decoded clientbound.Success
	if err := decoded.Decode(codec.NewReader(writer.Bytes())); err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if len(decoded.Properties) != 0 {
		t.Errorf("expected zero properties, got %d", len(decoded.Properties))
	}
}

func TestSuccessPacketID(t *testing.T) {
	if id := (&clientbound.Success{}).PacketID(); id != 0x02 {
		t.Errorf("PacketID: got 0x%x, want 0x02", id)
	}
}
