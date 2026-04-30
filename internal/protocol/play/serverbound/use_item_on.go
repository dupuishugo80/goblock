package serverbound

import "github.com/dupuishugo80/goblock/internal/protocol/codec"

const (
	FaceBottom = int32(0)
	FaceTop    = int32(1)
	FaceNorth  = int32(2)
	FaceSouth  = int32(3)
	FaceWest   = int32(4)
	FaceEast   = int32(5)
)

// UseItemOn is sent when the player right-clicks a block to place a
// block or interact. Hand-written because the codegen skips the
// Position bitfield.
type UseItemOn struct {
	Hand        int32
	Location    codec.Position
	Face        int32
	CursorX     float32
	CursorY     float32
	CursorZ     float32
	InsideBlock bool
	Sequence    int32
}

func (*UseItemOn) PacketID() int32 { return 0x38 }

func (packet *UseItemOn) Encode(writer *codec.Writer) {
	writer.VarInt(packet.Hand)
	writer.Position(packet.Location)
	writer.VarInt(packet.Face)
	writer.Float32(packet.CursorX)
	writer.Float32(packet.CursorY)
	writer.Float32(packet.CursorZ)
	writer.Bool(packet.InsideBlock)
	writer.VarInt(packet.Sequence)
}

func (packet *UseItemOn) Decode(reader *codec.Reader) error {
	var err error
	if packet.Hand, err = reader.VarInt(); err != nil {
		return err
	}
	location, err := reader.Position()
	if err != nil {
		return err
	}
	packet.Location = location
	if packet.Face, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.CursorX, err = reader.Float32(); err != nil {
		return err
	}
	if packet.CursorY, err = reader.Float32(); err != nil {
		return err
	}
	if packet.CursorZ, err = reader.Float32(); err != nil {
		return err
	}
	if packet.InsideBlock, err = reader.Bool(); err != nil {
		return err
	}
	if packet.Sequence, err = reader.VarInt(); err != nil {
		return err
	}
	return nil
}
