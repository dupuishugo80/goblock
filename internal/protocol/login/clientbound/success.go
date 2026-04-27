package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// Property is a single profile property carried in Success.
// Signature is nil when Mojang did not sign the property.
type Property struct {
	Name      string
	Value     string
	Signature *string
}

// Success acknowledges a successful login. The client transitions to
// the configuration state once it has acknowledged this packet via
// LoginAcknowledged.
//
// Hand-written: the codegen skips this packet because the properties
// field is an array of nested container, which the DSL emitter does
// not yet support. See packets_gen.go's "Success skipped" comment.
//
// TODO: replace by codegen output once tools/codegen/packets supports
// arrays of nested containers.
type Success struct {
	UUID                codec.UUID
	Username            string
	Properties          []Property
	StrictErrorHandling bool
}

func (*Success) PacketID() int32 { return 0x02 }

func (packet *Success) Encode(writer *codec.Writer) {
	writer.UUID(packet.UUID)
	writer.String(packet.Username)
	writer.VarInt(int32(len(packet.Properties)))
	for _, property := range packet.Properties {
		writer.String(property.Name)
		writer.String(property.Value)
		if property.Signature != nil {
			writer.Bool(true)
			writer.String(*property.Signature)
		} else {
			writer.Bool(false)
		}
	}
	writer.Bool(packet.StrictErrorHandling)
}

func (packet *Success) Decode(reader *codec.Reader) error {
	var err error
	if packet.UUID, err = reader.UUID(); err != nil {
		return err
	}
	if packet.Username, err = reader.String(32767); err != nil {
		return err
	}
	propertyCount, err := reader.VarInt()
	if err != nil {
		return err
	}
	if propertyCount < 0 {
		return fmt.Errorf("login Success: property count negative: %d", propertyCount)
	}
	packet.Properties = make([]Property, propertyCount)
	for index := range packet.Properties {
		property := &packet.Properties[index]
		if property.Name, err = reader.String(32767); err != nil {
			return err
		}
		if property.Value, err = reader.String(32767); err != nil {
			return err
		}
		var present bool
		if present, err = reader.Bool(); err != nil {
			return err
		}
		if present {
			var signature string
			if signature, err = reader.String(32767); err != nil {
				return err
			}
			property.Signature = &signature
		}
	}
	if packet.StrictErrorHandling, err = reader.Bool(); err != nil {
		return err
	}
	return nil
}
