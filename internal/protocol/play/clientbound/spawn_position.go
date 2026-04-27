package clientbound

import "github.com/dupuishugo80/goblock/internal/protocol/codec"

// SetDefaultSpawnPosition tells the client where its compass should
// point and where the bed-respawn fallback lives. The location is the
// 1.14+ packed Position (26-bit X / 12-bit Y / 26-bit Z) and the
// angle is in radians.
//
// Hand-written: codegen skips this packet because the location field
// is a bitfield-typed Position the codegen does not yet emit. TODO:
// replace by codegen output once bitfield Position support lands.
type SetDefaultSpawnPosition struct {
	Location codec.Position
	Angle    float32
}

func (*SetDefaultSpawnPosition) PacketID() int32 { return 0x56 }

func (packet *SetDefaultSpawnPosition) Encode(writer *codec.Writer) {
	writer.Position(packet.Location)
	writer.Float32(packet.Angle)
}

func (packet *SetDefaultSpawnPosition) Decode(reader *codec.Reader) error {
	location, err := reader.Position()
	if err != nil {
		return err
	}
	packet.Location = location
	if packet.Angle, err = reader.Float32(); err != nil {
		return err
	}
	return nil
}
